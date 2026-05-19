package service

import (
	"context"
	"testing"
)

type dataPipelineLLMExtractFakeGenerator struct {
	text string
}

func (g dataPipelineLLMExtractFakeGenerator) Generate(context.Context, DriveOCRPolicy, GenerationRequest) (GenerationResult, error) {
	return GenerationResult{Text: g.text}, nil
}

func TestDataPipelineLLMFieldScoreUsesGroundingAndValidation(t *testing.T) {
	source := "Invoice INV-1001 status paid total 123.45"

	score, warnings := dataPipelineLLMFieldScore(dataPipelineLLMFieldSpec{Name: "invoice_id", Type: "string", Required: true}, "INV-1001", "Invoice INV-1001", source)
	if score != 1 {
		t.Fatalf("grounded field score = %v, want 1", score)
	}
	if len(warnings) != 0 {
		t.Fatalf("grounded field warnings = %#v, want none", warnings)
	}

	score, warnings = dataPipelineLLMFieldScore(dataPipelineLLMFieldSpec{Name: "invoice_id", Type: "string", Required: true}, "INV-1001", "", source)
	if score != 0.3 {
		t.Fatalf("missing evidence score = %v, want 0.3", score)
	}
	if !dataPipelineContainsString(warnings, "evidence_not_grounded:invoice_id") {
		t.Fatalf("missing evidence warnings = %#v", warnings)
	}

	score, warnings = dataPipelineLLMFieldScore(dataPipelineLLMFieldSpec{Name: "status", Type: "string", EnumValues: []string{"open", "closed"}}, "paid", "status paid", source)
	if score != 0.4 {
		t.Fatalf("enum validation score = %v, want 0.4", score)
	}
	if !dataPipelineContainsString(warnings, "validation_failed:status") {
		t.Fatalf("enum validation warnings = %#v", warnings)
	}
}

func TestDataPipelineApplyLLMExtractResultIgnoresModelConfidence(t *testing.T) {
	row := map[string]any{}
	specs := []dataPipelineLLMFieldSpec{
		{Name: "invoice_id", Type: "string", Required: true},
	}
	result := dataPipelineLLMExtractResponse{
		Fields: []dataPipelineLLMExtractField{
			{
				Name:       "invoice_id",
				Value:      "INV-1001",
				Evidence:   "",
				Reason:     "model claimed it saw the invoice number",
				Confidence: 0.99,
			},
		},
	}

	score, status, reason, fieldsJSON, warnings := dataPipelineApplyLLMExtractResult(row, "", "Invoice INV-1001", specs, result, 0.8, nil)
	if score != 0.3 {
		t.Fatalf("row score = %v, want deterministic evidence cap 0.3", score)
	}
	if status != "needs_review" || reason != "below_threshold" {
		t.Fatalf("status/reason = %q/%q, want needs_review/below_threshold", status, reason)
	}
	if row["invoice_id_confidence"] != "0.3000" {
		t.Fatalf("stored field confidence = %#v, want 0.3000", row["invoice_id_confidence"])
	}
	if fieldsJSON[0]["confidence"] != "0.3000" {
		t.Fatalf("fields json confidence = %#v, want 0.3000", fieldsJSON[0]["confidence"])
	}
	if !dataPipelineContainsString(warnings, "evidence_not_grounded:invoice_id") {
		t.Fatalf("warnings = %#v", warnings)
	}
}

func TestDataPipelineLLMFieldSpecsValidatesNames(t *testing.T) {
	_, err := dataPipelineLLMFieldSpecs(map[string]any{
		"fields": []any{
			map[string]any{"name": "bad field"},
		},
	})
	if err == nil {
		t.Fatal("dataPipelineLLMFieldSpecs() error = nil, want invalid identifier error")
	}
}

func TestDataPipelineRunLLMExtractAcceptsBareFieldArray(t *testing.T) {
	result, warnings, err := dataPipelineRunLLMExtract(
		t.Context(),
		dataPipelineLLMExtractFakeGenerator{text: `[{"name":"invoice_number","value":"INV-100","evidence":"Invoice ID: INV-100","reason":"matched label","confidence":0.99}]`},
		DriveOCRPolicy{StructuredExtractor: "lmstudio", LMStudioModel: "qwen/qwen3-4b"},
		"llm_extract_fields_v1",
		"Invoice ID: INV-100",
		nil,
		nil,
		[]dataPipelineLLMFieldSpec{{Name: "invoice_number", Type: "string", Required: true}},
	)
	if err != nil {
		t.Fatalf("dataPipelineRunLLMExtract() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
	if len(result.Fields) != 1 || result.Fields[0].Name != "invoice_number" {
		t.Fatalf("result fields = %#v", result.Fields)
	}
}

func TestDataPipelineParseLLMExtractResponseAcceptsExplainedArray(t *testing.T) {
	raw := `Okay, here is the extraction:
[
  {"name":"issue_type","value":"damaged_item","evidence":"cracked water tank","reason":"damaged delivery","confidence":0.91}
]`
	result, warnings, err := dataPipelineParseLLMExtractResponse(raw)
	if err != nil {
		t.Fatalf("dataPipelineParseLLMExtractResponse() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
	if len(result.Fields) != 1 || result.Fields[0].Name != "issue_type" {
		t.Fatalf("result fields = %#v", result.Fields)
	}
}

func TestDataPipelineParseLLMExtractResponseAcceptsFencedEnvelopeAfterThinking(t *testing.T) {
	raw := `<think>I should return JSON only.</think>
` + "```json" + `
{"fields":[{"name":"invoice_number","value":"INV-100","evidence":"Invoice ID: INV-100","reason":"matched label","confidence":0.99}]}
` + "```"
	result, warnings, err := dataPipelineParseLLMExtractResponse(raw)
	if err != nil {
		t.Fatalf("dataPipelineParseLLMExtractResponse() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
	if len(result.Fields) != 1 || result.Fields[0].Name != "invoice_number" {
		t.Fatalf("result fields = %#v", result.Fields)
	}
}

func TestDataPipelineParseLLMExtractResponseIgnoresAdvisoryConfidenceType(t *testing.T) {
	raw := `[{"name":"counterparty","value":"Northwind Analytics LLC","evidence":"Counterparty: Northwind Analytics LLC","reason":"matched label","confidence":"high"}]`
	result, warnings, err := dataPipelineParseLLMExtractResponse(raw)
	if err != nil {
		t.Fatalf("dataPipelineParseLLMExtractResponse() error = %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
	if len(result.Fields) != 1 || result.Fields[0].Name != "counterparty" {
		t.Fatalf("result fields = %#v", result.Fields)
	}
}
