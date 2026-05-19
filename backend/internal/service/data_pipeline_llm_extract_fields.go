package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

type dataPipelineLLMGenerator interface {
	Generate(ctx context.Context, policy DriveOCRPolicy, input GenerationRequest) (GenerationResult, error)
}

type dataPipelineLocalLLMGenerator struct{}

func (dataPipelineLocalLLMGenerator) Generate(ctx context.Context, policy DriveOCRPolicy, input GenerationRequest) (GenerationResult, error) {
	switch policy.StructuredExtractor {
	case "ollama":
		input.Model = policy.OllamaModel
		return NewLocalGenerationProvider("ollama", policy.OllamaBaseURL).Generate(ctx, input)
	case "lmstudio":
		input.Model = policy.LMStudioModel
		return NewLocalGenerationProvider("lmstudio", policy.LMStudioBaseURL).Generate(ctx, input)
	default:
		return GenerationResult{}, fmt.Errorf("%w: unsupported llm_extract_fields runtime", ErrInvalidDataPipelineGraph)
	}
}

type dataPipelineLLMFieldSpec struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Type        string   `json:"type"`
	Required    bool     `json:"required"`
	Format      string   `json:"format,omitempty"`
	EnumValues  []string `json:"enumValues,omitempty"`
}

type dataPipelineLLMExtractResponse struct {
	Fields []dataPipelineLLMExtractField `json:"fields"`
}

type dataPipelineLLMExtractField struct {
	Name       string `json:"name"`
	Value      any    `json:"value"`
	Evidence   any    `json:"evidence"`
	Reason     any    `json:"reason"`
	Confidence any    `json:"confidence"`
}

func (s *DataPipelineService) materializeLLMExtractFields(ctx context.Context, conn driver.Conn, database, table string, node DataPipelineNode, upstream dataPipelineMaterializedRelation, tenantID int64) (dataPipelineMaterializedRelation, error) {
	if s == nil || s.tenantSettings == nil {
		return dataPipelineMaterializedRelation{}, fmt.Errorf("tenant settings service is not configured")
	}
	policy, err := s.tenantSettings.GetDrivePolicy(ctx, tenantID)
	if err != nil {
		return dataPipelineMaterializedRelation{}, err
	}
	if !policy.OCR.StructuredExtractionEnabled {
		return dataPipelineMaterializedRelation{}, fmt.Errorf("%w: llm_extract_fields requires drive OCR structured extraction", ErrInvalidDataPipelineGraph)
	}
	if policy.OCR.StructuredExtractor != "ollama" && policy.OCR.StructuredExtractor != "lmstudio" {
		return dataPipelineMaterializedRelation{}, fmt.Errorf("%w: llm_extract_fields supports ollama or lmstudio structured extractor", ErrInvalidDataPipelineGraph)
	}
	if policy.OCR.StructuredExtractor == "ollama" && strings.TrimSpace(policy.OCR.OllamaModel) == "" {
		return dataPipelineMaterializedRelation{}, fmt.Errorf("%w: llm_extract_fields requires drive OCR ollamaModel", ErrInvalidDataPipelineGraph)
	}
	if policy.OCR.StructuredExtractor == "lmstudio" && strings.TrimSpace(policy.OCR.LMStudioModel) == "" {
		return dataPipelineMaterializedRelation{}, fmt.Errorf("%w: llm_extract_fields requires drive OCR lmStudioModel", ErrInvalidDataPipelineGraph)
	}

	fields, err := dataPipelineLLMFieldSpecs(node.Data.Config)
	if err != nil {
		return dataPipelineMaterializedRelation{}, err
	}
	if len(fields) == 0 {
		return dataPipelineMaterializedRelation{}, fmt.Errorf("%w: llm_extract_fields requires fields", ErrInvalidDataPipelineGraph)
	}
	textCol := firstNonEmpty(dataPipelineString(node.Data.Config, "textColumn"), "text")
	if err := dataPipelineRequireColumn(upstream.Columns, textCol); err != nil {
		return dataPipelineMaterializedRelation{}, err
	}
	contextColumns := dataPipelineStringSlice(node.Data.Config, "contextColumns")
	for _, column := range contextColumns {
		if err := dataPipelineRequireColumn(upstream.Columns, column); err != nil {
			return dataPipelineMaterializedRelation{}, err
		}
	}

	maxRows := dataPipelineInt(node.Data.Config, "maxRows", 1000)
	if maxRows <= 0 || maxRows > 100000 {
		maxRows = 1000
	}
	rows, err := readHybridRows(ctx, conn, upstream, int32(maxRows))
	if err != nil {
		return dataPipelineMaterializedRelation{}, err
	}
	prefix := dataPipelineString(node.Data.Config, "outputPrefix")
	threshold := dataPipelineFloat(node.Data.Config, "confidenceThreshold", 0.8)
	if threshold < 0 || threshold > 1 {
		threshold = 0.8
	}
	maxInputChars := dataPipelineInt(node.Data.Config, "maxInputChars", 6000)
	if maxInputChars <= 0 || maxInputChars > 30000 {
		maxInputChars = 6000
	}
	promptVersion := firstNonEmpty(dataPipelineString(node.Data.Config, "promptVersion"), "llm_extract_fields_v1")
	generator := s.llmGenerator
	if generator == nil {
		generator = dataPipelineLocalLLMGenerator{}
	}

	columns := dataPipelineLLMExtractColumns(prefix, fields, upstream.Columns)
	out := make([]map[string]any, 0, len(rows))
	completedRows := 0
	needsReviewRows := 0
	failedRows := 0
	confidenceTotal := 0.0
	confidenceCount := 0
	providerErrors := 0
	warningCounts := map[string]int{}
	start := time.Now()
	for _, row := range rows {
		next := cloneRow(row)
		text := fmt.Sprint(row[textCol])
		truncated := false
		if len([]rune(text)) > maxInputChars {
			text = truncateRunes(text, maxInputChars)
			truncated = true
		}
		result, rowWarnings, rowErr := dataPipelineRunLLMExtract(ctx, generator, policy.OCR, promptVersion, text, contextColumns, row, fields)
		if truncated {
			rowWarnings = append(rowWarnings, "input_truncated")
		}
		if rowErr != nil {
			providerErrors++
			failedRows++
			dataPipelineSetLLMExtractFailure(next, prefix, fields, "failed", rowErr.Error(), rowWarnings)
			out = append(out, next)
			for _, warning := range rowWarnings {
				warningCounts[warning]++
			}
			continue
		}
		rowScore, status, reason, fieldsJSON, rowWarnings := dataPipelineApplyLLMExtractResult(next, prefix, text, fields, result, threshold, rowWarnings)
		if status == "passed" {
			completedRows++
		} else {
			needsReviewRows++
		}
		next[prefix+"llm_status"] = status
		next[prefix+"llm_confidence"] = fmt.Sprintf("%.4f", rowScore)
		next[prefix+"llm_reason"] = reason
		next[prefix+"fields_json"] = jsonString(fieldsJSON)
		next[prefix+"llm_warnings_json"] = jsonString(rowWarnings)
		confidenceTotal += rowScore
		confidenceCount++
		out = append(out, next)
		for _, warning := range rowWarnings {
			warningCounts[warning]++
		}
	}
	if err := createHybridStringTable(ctx, conn, database, table, columns, out); err != nil {
		return dataPipelineMaterializedRelation{}, err
	}
	avgConfidence := 0.0
	if confidenceCount > 0 {
		avgConfidence = confidenceTotal / float64(confidenceCount)
	}
	model := policy.OCR.OllamaModel
	if policy.OCR.StructuredExtractor == "lmstudio" {
		model = policy.OCR.LMStudioModel
	}
	metadata := map[string]any{
		"llmExtractFields": map[string]any{
			"model_policy":      policy.OCR.StructuredExtractor,
			"model":             model,
			"prompt_version":    promptVersion,
			"input_rows":        len(rows),
			"completed_rows":    completedRows,
			"needs_review_rows": needsReviewRows,
			"failed_rows":       failedRows,
			"avg_confidence":    avgConfidence,
			"provider_errors":   providerErrors,
			"warnings":          warningCounts,
			"latency_ms":        time.Since(start).Milliseconds(),
			"text_column":       textCol,
			"field_count":       len(fields),
		},
	}
	if needsReviewRows+failedRows > 0 {
		metadata["warningCount"] = needsReviewRows + failedRows
	}
	if failedRows > 0 {
		metadata["failedRows"] = failedRows
	}
	return dataPipelineMaterializedRelation{Database: database, Table: table, Columns: columns, Metadata: metadata}, nil
}

func dataPipelineLLMFieldSpecs(config map[string]any) ([]dataPipelineLLMFieldSpec, error) {
	raw := dataPipelineConfigArray(config, "fields")
	fields := make([]dataPipelineLLMFieldSpec, 0, len(raw))
	for _, field := range raw {
		name := dataPipelineString(field, "name")
		if err := dataPipelineValidateIdentifier(name); err != nil {
			return nil, err
		}
		spec := dataPipelineLLMFieldSpec{
			Name:        name,
			Description: dataPipelineString(field, "description"),
			Type:        firstNonEmpty(strings.ToLower(dataPipelineString(field, "type")), "string"),
			Required:    dataPipelineBool(field, "required", false),
			Format:      dataPipelineString(field, "format"),
			EnumValues:  dataPipelineStringSlice(field, "enumValues"),
		}
		fields = append(fields, spec)
	}
	return fields, nil
}

func dataPipelineLLMExtractColumns(prefix string, fields []dataPipelineLLMFieldSpec, upstream []string) []string {
	columns := append([]string{}, upstream...)
	for _, field := range fields {
		columns = append(columns, prefix+field.Name, prefix+field.Name+"_confidence", prefix+field.Name+"_evidence_json")
	}
	return uniqueStringList(append(columns, prefix+"fields_json", prefix+"llm_status", prefix+"llm_confidence", prefix+"llm_reason", prefix+"llm_warnings_json"))
}

func dataPipelineRunLLMExtract(ctx context.Context, generator dataPipelineLLMGenerator, policy DriveOCRPolicy, promptVersion, text string, contextColumns []string, row map[string]any, fields []dataPipelineLLMFieldSpec) (dataPipelineLLMExtractResponse, []string, error) {
	contextPayload := map[string]any{}
	userPayload := map[string]any{
		"text":    text,
		"fields":  fields,
		"context": contextPayload,
	}
	for _, column := range contextColumns {
		contextPayload[column] = row[column]
	}
	userJSON, _ := json.Marshal(userPayload)
	result, err := generator.Generate(ctx, policy, GenerationRequest{
		System:      dataPipelineLLMExtractSystemPrompt(promptVersion),
		User:        string(userJSON),
		MaxTokens:   1200,
		Temperature: 0,
	})
	if err != nil {
		return dataPipelineLLMExtractResponse{}, nil, err
	}
	return dataPipelineParseLLMExtractResponse(result.Text)
}

func dataPipelineParseLLMExtractResponse(raw string) (dataPipelineLLMExtractResponse, []string, error) {
	var firstErr error
	for _, payload := range dataPipelineLLMExtractJSONCandidates(raw) {
		var response dataPipelineLLMExtractResponse
		if err := json.Unmarshal([]byte(payload), &response); err == nil {
			if response.Fields != nil {
				return response, nil, nil
			}
		} else if firstErr == nil {
			firstErr = err
		}
		var fields []dataPipelineLLMExtractField
		if err := json.Unmarshal([]byte(payload), &fields); err == nil {
			return dataPipelineLLMExtractResponse{Fields: fields}, nil, nil
		}
	}
	if firstErr == nil {
		firstErr = fmt.Errorf("no JSON object or array found")
	}
	return dataPipelineLLMExtractResponse{}, []string{"response_parse_failed"}, fmt.Errorf("parse llm_extract_fields response: %w", firstErr)
}

func dataPipelineLLMExtractJSONCandidates(raw string) []string {
	seen := map[string]struct{}{}
	candidates := []string{}
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		candidates = append(candidates, value)
	}
	add(extractOllamaJSONPayload(raw))
	value := strings.TrimSpace(raw)
	for index, char := range value {
		if char != '{' && char != '[' {
			continue
		}
		if candidate, ok := dataPipelineBalancedJSONCandidate(value[index:]); ok {
			add(candidate)
		}
	}
	return candidates
}

func dataPipelineBalancedJSONCandidate(value string) (string, bool) {
	stack := make([]rune, 0, 4)
	inString := false
	escaped := false
	for index, char := range value {
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if char == '\\' {
				escaped = true
				continue
			}
			if char == '"' {
				inString = false
			}
			continue
		}
		switch char {
		case '"':
			inString = true
		case '{', '[':
			stack = append(stack, char)
		case '}':
			if len(stack) == 0 || stack[len(stack)-1] != '{' {
				return "", false
			}
			stack = stack[:len(stack)-1]
		case ']':
			if len(stack) == 0 || stack[len(stack)-1] != '[' {
				return "", false
			}
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			return value[:index+1], true
		}
	}
	return "", false
}

func dataPipelineLLMExtractSystemPrompt(promptVersion string) string {
	return "You are extracting field candidates for HaoHao Data Pipeline. Return only JSON with a fields array. Each item must have name, value, evidence, reason, confidence. Confidence is advisory only; the application will verify it. Prompt version: " + promptVersion
}

func dataPipelineApplyLLMExtractResult(row map[string]any, prefix, sourceText string, specs []dataPipelineLLMFieldSpec, result dataPipelineLLMExtractResponse, threshold float64, warnings []string) (float64, string, string, []map[string]any, []string) {
	byName := map[string]dataPipelineLLMExtractField{}
	for _, field := range result.Fields {
		byName[field.Name] = field
	}
	scores := make([]float64, 0, len(specs))
	requiredScores := make([]float64, 0, len(specs))
	fieldsJSON := make([]map[string]any, 0, len(specs))
	for _, spec := range specs {
		extracted := byName[spec.Name]
		value := strings.TrimSpace(fmt.Sprint(extracted.Value))
		if extracted.Value == nil {
			value = ""
		}
		evidence := dataPipelineLLMText(extracted.Evidence)
		reason := dataPipelineLLMText(extracted.Reason)
		score, fieldWarnings := dataPipelineLLMFieldScore(spec, value, evidence, sourceText)
		warnings = append(warnings, fieldWarnings...)
		row[prefix+spec.Name] = value
		row[prefix+spec.Name+"_confidence"] = fmt.Sprintf("%.4f", score)
		row[prefix+spec.Name+"_evidence_json"] = jsonString(map[string]any{"text": evidence, "reason": reason})
		fieldsJSON = append(fieldsJSON, map[string]any{
			"name":       spec.Name,
			"value":      value,
			"confidence": fmt.Sprintf("%.4f", score),
			"evidence":   evidence,
			"reason":     reason,
		})
		if spec.Required {
			requiredScores = append(requiredScores, score)
		}
		if value != "" {
			scores = append(scores, score)
		}
	}
	rowScore := 1.0
	if len(requiredScores) > 0 {
		rowScore = minFloat64(requiredScores)
	} else if len(scores) > 0 {
		rowScore = averageFloat64(scores)
	}
	if rowScore >= threshold {
		return rowScore, "passed", "passed", fieldsJSON, warnings
	}
	return rowScore, "needs_review", "below_threshold", fieldsJSON, warnings
}

func dataPipelineSetLLMExtractFailure(row map[string]any, prefix string, fields []dataPipelineLLMFieldSpec, status, reason string, warnings []string) {
	for _, field := range fields {
		row[prefix+field.Name] = ""
		row[prefix+field.Name+"_confidence"] = "0.0000"
		row[prefix+field.Name+"_evidence_json"] = "{}"
	}
	row[prefix+"fields_json"] = "[]"
	row[prefix+"llm_status"] = status
	row[prefix+"llm_confidence"] = "0.0000"
	row[prefix+"llm_reason"] = reason
	row[prefix+"llm_warnings_json"] = jsonString(warnings)
}

func dataPipelineLLMText(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return strings.TrimSpace(text)
	}
	encoded, err := json.Marshal(value)
	if err == nil {
		return strings.TrimSpace(string(encoded))
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func dataPipelineLLMFieldScore(spec dataPipelineLLMFieldSpec, value, evidence, sourceText string) (float64, []string) {
	warnings := []string{}
	if value == "" {
		if spec.Required {
			return 0, []string{"required_missing:" + spec.Name}
		}
		return 1, nil
	}
	score := 1.0
	sourceLower := strings.ToLower(sourceText)
	evidenceLower := strings.ToLower(strings.TrimSpace(evidence))
	valueLower := strings.ToLower(value)
	if evidenceLower == "" || !strings.Contains(sourceLower, evidenceLower) {
		score = math.Min(score, 0.3)
		warnings = append(warnings, "evidence_not_grounded:"+spec.Name)
	}
	if !strings.Contains(sourceLower, valueLower) && !strings.Contains(evidenceLower, valueLower) {
		score = math.Min(score, 0.5)
		warnings = append(warnings, "value_not_grounded:"+spec.Name)
	}
	if !dataPipelineLLMValueValid(spec, value) {
		score = math.Min(score, 0.4)
		warnings = append(warnings, "validation_failed:"+spec.Name)
	}
	return clampConfidence(score), warnings
}

func dataPipelineLLMValueValid(spec dataPipelineLLMFieldSpec, value string) bool {
	if len(spec.EnumValues) > 0 {
		found := false
		for _, allowed := range spec.EnumValues {
			if strings.EqualFold(value, allowed) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	switch spec.Type {
	case "number", "float", "decimal", "integer", "int":
		_, err := strconv.ParseFloat(strings.ReplaceAll(value, ",", ""), 64)
		return err == nil
	case "boolean", "bool":
		switch strings.ToLower(value) {
		case "true", "false", "yes", "no", "1", "0":
			return true
		default:
			return false
		}
	case "date":
		for _, layout := range []string{"2006-01-02", "2006/01/02", "2006.01.02", "2006年1月2日", time.RFC3339} {
			if _, err := time.Parse(layout, value); err == nil {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func minFloat64(values []float64) float64 {
	min := values[0]
	for _, value := range values[1:] {
		if value < min {
			min = value
		}
	}
	return min
}

func averageFloat64(values []float64) float64 {
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}
