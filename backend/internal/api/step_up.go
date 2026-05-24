package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type stepUpErrorModel struct {
	*huma.ErrorModel
	Code             string         `json:"code"`
	Required         map[string]any `json:"required"`
	Current          map[string]any `json:"current"`
	Reason           string         `json:"reason"`
	AuthorizationURL string         `json:"authorizationUrl,omitempty"`
}

func containsSensitiveExportAction(actions []string) bool {
	for _, action := range actions {
		if strings.EqualFold(strings.TrimSpace(action), "can_export") {
			return true
		}
	}
	return false
}

func requireStepUp(ctx context.Context, deps Dependencies, current service.CurrentSession, operation string, tenantID *int64) error {
	evaluation := service.EvaluateStepUp(current, stepUpPolicy(deps), time.Now().UTC())
	if evaluation.Reason == "" {
		recordStepUpAudit(ctx, deps, current, operation, tenantID, "auth.step_up.passed", evaluation)
		return nil
	}
	recordStepUpAudit(ctx, deps, current, operation, tenantID, "auth.step_up.required", evaluation)
	return stepUpHTTPError(evaluation)
}

func stepUpPolicy(deps Dependencies) service.StepUpPolicy {
	return service.StepUpPolicy{
		MaxAge:      deps.StepUpMaxAge,
		RequiredAMR: deps.StepUpRequiredAMR,
		RequiredACR: deps.StepUpRequiredACR,
		AuthURL:     "/api/v1/auth/login?stepUp=true&returnTo=" + url.QueryEscape("/"),
	}
}

func stepUpHTTPError(evaluation service.StepUpEvaluation) error {
	current := map[string]any{
		"acr": evaluation.CurrentACR,
		"amr": evaluation.CurrentAMR,
	}
	if evaluation.AuthTime != nil {
		current["authTime"] = evaluation.AuthTime.Format(time.RFC3339)
		current["ageSeconds"] = int64(evaluation.Age.Seconds())
	}
	return &stepUpErrorModel{
		ErrorModel: &huma.ErrorModel{
			Title:  "Step-up authentication required",
			Status: http.StatusForbidden,
			Detail: evaluation.Reason,
		},
		Code: "step_up_required",
		Required: map[string]any{
			"amr": evaluation.RequiredAMR,
			"acr": evaluation.RequiredACR,
		},
		Current:          current,
		Reason:           evaluation.Reason,
		AuthorizationURL: evaluation.AuthURL,
	}
}

func recordStepUpAudit(ctx context.Context, deps Dependencies, current service.CurrentSession, operation string, tenantID *int64, action string, evaluation service.StepUpEvaluation) {
	if deps.AuditService == nil {
		return
	}
	metadata := map[string]any{
		"operation":   operation,
		"reason":      evaluation.Reason,
		"currentAcr":  evaluation.CurrentACR,
		"currentAmr":  evaluation.CurrentAMR,
		"requiredAcr": evaluation.RequiredACR,
		"requiredAmr": evaluation.RequiredAMR,
	}
	if evaluation.AuthTime != nil {
		metadata["authTime"] = evaluation.AuthTime.Format(time.RFC3339)
		metadata["ageSeconds"] = int64(evaluation.Age.Seconds())
	}
	deps.AuditService.RecordBestEffort(ctx, service.AuditEventInput{
		AuditContext: sessionAuditContext(ctx, current, tenantID),
		Action:       action,
		TargetType:   "operation",
		TargetID:     operation,
		Metadata:     metadata,
	})
}

func toStepUpAwareHTTPError(ctx context.Context, deps Dependencies, operation string, err error) error {
	var statusErr huma.StatusError
	if errors.As(err, &statusErr) {
		return err
	}
	if errors.Is(err, service.ErrStepUpRequired) {
		return stepUpHTTPError(service.StepUpEvaluation{Reason: "step_up_required"})
	}
	return toHTTPErrorWithLog(ctx, deps, operation, err)
}
