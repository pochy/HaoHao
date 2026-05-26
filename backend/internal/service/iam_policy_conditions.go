package service

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"time"
)

const maxIAMPolicyConditionListItems = 32

type IAMPolicyConditions struct {
	ExpiresAt               *time.Time `json:"expiresAt,omitempty" format:"date-time"`
	RequiresStepUp          bool       `json:"requiresStepUp,omitempty"`
	AllowedClientIPCIDRs    []string   `json:"allowedClientIpCidrs,omitempty"`
	ResourceClassifications []string   `json:"resourceClassifications,omitempty"`
	ResourceTags            []string   `json:"resourceTags,omitempty"`
	AllowedTriggerKinds     []string   `json:"allowedTriggerKinds,omitempty"`
}

type IAMConditionEvaluationContext struct {
	Now                time.Time
	ClientIP           string
	StepUpSatisfied    bool
	TriggerKind        string
	ResourceAttributes IAMResourceAttributes
}

type IAMResourceAttributes struct {
	Classifications []string
	Tags            []string
}

type IAMConditionDecision struct {
	Condition string
	Decision  string
	Reason    string
}

type iamConditionContextKey string

const iamConditionStepUpContextKey iamConditionContextKey = "iam_condition_step_up_satisfied"

func ContextWithIAMConditionStepUp(ctx context.Context, satisfied bool) context.Context {
	return context.WithValue(ctx, iamConditionStepUpContextKey, satisfied)
}

func iamConditionStepUpFromContext(ctx context.Context) bool {
	satisfied, _ := ctx.Value(iamConditionStepUpContextKey).(bool)
	return satisfied
}

func normalizeIAMPolicyConditions(expiresAt *time.Time, conditions *IAMPolicyConditions) (IAMPolicyConditions, error) {
	var normalized IAMPolicyConditions
	if conditions != nil {
		normalized = *conditions
	}
	if expiresAt != nil && normalized.ExpiresAt != nil && !expiresAt.Equal(*normalized.ExpiresAt) {
		return IAMPolicyConditions{}, ErrIAMGroupInvalidInput
	}
	if normalized.ExpiresAt == nil {
		normalized.ExpiresAt = expiresAt
	}

	var err error
	normalized.AllowedClientIPCIDRs, err = normalizeIAMPolicyCIDRs(normalized.AllowedClientIPCIDRs)
	if err != nil {
		return IAMPolicyConditions{}, err
	}
	normalized.ResourceClassifications, err = normalizeIAMPolicyStringList(normalized.ResourceClassifications)
	if err != nil {
		return IAMPolicyConditions{}, err
	}
	normalized.ResourceTags, err = normalizeIAMPolicyStringList(normalized.ResourceTags)
	if err != nil {
		return IAMPolicyConditions{}, err
	}
	normalized.AllowedTriggerKinds, err = normalizeIAMPolicyTriggerKinds(normalized.AllowedTriggerKinds)
	if err != nil {
		return IAMPolicyConditions{}, err
	}
	return normalized, nil
}

func iamPolicyConditionsExpiresAt(expiresAt *time.Time, conditions IAMPolicyConditions) *time.Time {
	if conditions.ExpiresAt != nil {
		return conditions.ExpiresAt
	}
	return expiresAt
}

func iamPolicyConditionsJSON(conditions IAMPolicyConditions) []byte {
	data, err := json.Marshal(conditions)
	if err != nil || len(data) == 0 || string(data) == "null" {
		return []byte(`{}`)
	}
	return data
}

func iamPolicyConditionsFromDB(data []byte, expiresAt *time.Time) IAMPolicyConditions {
	var conditions IAMPolicyConditions
	if len(data) > 0 {
		_ = json.Unmarshal(data, &conditions)
	}
	if conditions.ExpiresAt == nil {
		conditions.ExpiresAt = expiresAt
	}
	return conditions
}

func iamPolicyConditionsPtr(conditions IAMPolicyConditions) *IAMPolicyConditions {
	return &conditions
}

func normalizeIAMPolicyCIDRs(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return nil, ErrIAMGroupInvalidInput
		}
		canonical := prefix.Masked().String()
		if _, ok := seen[canonical]; ok {
			continue
		}
		seen[canonical] = struct{}{}
		out = append(out, canonical)
	}
	if len(out) > maxIAMPolicyConditionListItems {
		return nil, ErrIAMGroupInvalidInput
	}
	return out, nil
}

func normalizeIAMPolicyStringList(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, value)
	}
	if len(out) > maxIAMPolicyConditionListItems {
		return nil, ErrIAMGroupInvalidInput
	}
	return out, nil
}

func normalizeIAMPolicyTriggerKinds(values []string) ([]string, error) {
	values, err := normalizeIAMPolicyStringList(values)
	if err != nil {
		return nil, err
	}
	for i, value := range values {
		value = strings.ToLower(value)
		if value != "manual" && value != "scheduled" {
			return nil, ErrIAMGroupInvalidInput
		}
		values[i] = value
	}
	return values, nil
}

func iamPolicyConditionsEmpty(conditions IAMPolicyConditions) bool {
	return conditions.ExpiresAt == nil &&
		!conditions.RequiresStepUp &&
		len(conditions.AllowedClientIPCIDRs) == 0 &&
		len(conditions.ResourceClassifications) == 0 &&
		len(conditions.ResourceTags) == 0 &&
		len(conditions.AllowedTriggerKinds) == 0
}

func evaluateIAMPolicyConditions(conditions IAMPolicyConditions, eval IAMConditionEvaluationContext) (bool, []IAMConditionDecision) {
	if eval.Now.IsZero() {
		eval.Now = time.Now().UTC()
	} else {
		eval.Now = eval.Now.UTC()
	}
	decisions := make([]IAMConditionDecision, 0, 6)
	allowed := true
	if conditions.ExpiresAt != nil {
		decision := IAMConditionDecision{Condition: "expiresAt", Decision: "allowed", Reason: "not_expired"}
		if !conditions.ExpiresAt.After(eval.Now) {
			decision.Decision = "denied"
			decision.Reason = "expired"
			allowed = false
		}
		decisions = append(decisions, decision)
	}
	if len(conditions.AllowedClientIPCIDRs) > 0 {
		decision := IAMConditionDecision{Condition: "allowedClientIpCidrs", Decision: "denied", Reason: "client_ip_missing"}
		if strings.TrimSpace(eval.ClientIP) != "" {
			decision.Reason = "client_ip_outside_allowed_cidrs"
			if addr, err := netip.ParseAddr(strings.TrimSpace(eval.ClientIP)); err == nil {
				for _, cidr := range conditions.AllowedClientIPCIDRs {
					prefix, err := netip.ParsePrefix(cidr)
					if err == nil && prefix.Contains(addr) {
						decision.Decision = "allowed"
						decision.Reason = "client_ip_allowed"
						break
					}
				}
			}
		}
		if decision.Decision != "allowed" {
			allowed = false
		}
		decisions = append(decisions, decision)
	}
	if conditions.RequiresStepUp {
		decision := IAMConditionDecision{Condition: "requiresStepUp", Decision: "allowed", Reason: "step_up_satisfied"}
		if !eval.StepUpSatisfied {
			decision.Decision = "denied"
			decision.Reason = "step_up_required"
			allowed = false
		}
		decisions = append(decisions, decision)
	}
	if len(conditions.ResourceClassifications) > 0 {
		decision := IAMConditionDecision{Condition: "resourceClassifications", Decision: "allowed", Reason: "classification_allowed"}
		if !iamPolicyListIntersects(conditions.ResourceClassifications, eval.ResourceAttributes.Classifications) {
			decision.Decision = "denied"
			decision.Reason = "classification_not_allowed"
			allowed = false
		}
		decisions = append(decisions, decision)
	}
	if len(conditions.ResourceTags) > 0 {
		decision := IAMConditionDecision{Condition: "resourceTags", Decision: "allowed", Reason: "tag_allowed"}
		if !iamPolicyListIntersects(conditions.ResourceTags, eval.ResourceAttributes.Tags) {
			decision.Decision = "denied"
			decision.Reason = "tag_not_allowed"
			allowed = false
		}
		decisions = append(decisions, decision)
	}
	if len(conditions.AllowedTriggerKinds) > 0 {
		decision := IAMConditionDecision{Condition: "allowedTriggerKinds", Decision: "allowed", Reason: "trigger_kind_allowed"}
		if !iamPolicyListContains(conditions.AllowedTriggerKinds, eval.TriggerKind) {
			decision.Decision = "denied"
			decision.Reason = "trigger_kind_not_allowed"
			allowed = false
		}
		decisions = append(decisions, decision)
	}
	return allowed, decisions
}

func iamPolicyListContains(values []string, value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return false
	}
	for _, candidate := range values {
		if strings.ToLower(strings.TrimSpace(candidate)) == value {
			return true
		}
	}
	return false
}

func iamPolicyListIntersects(allowed, actual []string) bool {
	for _, value := range actual {
		if iamPolicyListContains(allowed, value) {
			return true
		}
	}
	return false
}
