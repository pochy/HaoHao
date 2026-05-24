package service

import (
	"testing"
	"time"

	"example.com/haohao/backend/internal/auth"
)

func TestEvaluateStepUp(t *testing.T) {
	now := time.Date(2026, 5, 24, 12, 0, 0, 0, time.UTC)
	policy := StepUpPolicy{
		MaxAge:      10 * time.Minute,
		RequiredAMR: []string{"mfa", "webauthn"},
	}

	tests := []struct {
		name     string
		strength auth.AuthStrength
		want     string
	}{
		{
			name: "missing auth strength",
			want: "missing_auth_strength",
		},
		{
			name: "missing auth time",
			strength: auth.AuthStrength{
				Provider: "zitadel",
				AMR:      []string{"mfa"},
			},
			want: "missing_auth_time",
		},
		{
			name: "stale auth time",
			strength: auth.AuthStrength{
				Provider: "zitadel",
				AMR:      []string{"mfa"},
				AuthTime: now.Add(-11 * time.Minute),
			},
			want: "stale_auth_time",
		},
		{
			name: "missing mfa amr",
			strength: auth.AuthStrength{
				Provider: "zitadel",
				AMR:      []string{"pwd"},
				AuthTime: now.Add(-time.Minute),
			},
			want: "missing_mfa_amr",
		},
		{
			name: "fresh mfa passes",
			strength: auth.AuthStrength{
				Provider: "zitadel",
				AMR:      []string{"pwd", "mfa"},
				AuthTime: now.Add(-time.Minute),
			},
		},
		{
			name: "local bypass passes with local bypass amr",
			strength: auth.AuthStrength{
				Provider: "local_bypass",
				AMR:      []string{"local_bypass"},
				AuthTime: now.Add(-time.Minute),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := EvaluateStepUp(CurrentSession{AuthStrength: tt.strength}, policy, now)
			if got.Reason != tt.want {
				t.Fatalf("Reason = %q, want %q", got.Reason, tt.want)
			}
		})
	}
}

func TestEvaluateStepUpRequiredACR(t *testing.T) {
	now := time.Date(2026, 5, 24, 12, 0, 0, 0, time.UTC)
	policy := StepUpPolicy{
		MaxAge:      10 * time.Minute,
		RequiredAMR: []string{"mfa"},
		RequiredACR: []string{"urn:haohao:mfa"},
	}

	got := EvaluateStepUp(CurrentSession{AuthStrength: auth.AuthStrength{
		Provider: "zitadel",
		ACR:      "urn:haohao:mfa",
		AMR:      []string{"pwd"},
		AuthTime: now.Add(-time.Minute),
	}}, policy, now)
	if got.Reason != "" {
		t.Fatalf("Reason = %q, want pass", got.Reason)
	}
}
