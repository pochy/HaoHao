package service

import (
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
