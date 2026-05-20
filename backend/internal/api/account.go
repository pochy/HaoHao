package api

import (
	"context"
	"errors"
	"net/http"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type AccountCapabilitiesBody struct {
	CanEditProfile    bool `json:"canEditProfile"`
	CanChangeEmail    bool `json:"canChangeEmail"`
	CanChangePassword bool `json:"canChangePassword"`
}

type AccountBody struct {
	User         UserResponse            `json:"user"`
	AuthMode     string                  `json:"authMode" example:"zitadel"`
	Provider     string                  `json:"provider" example:"zitadel"`
	ManagedBy    string                  `json:"managedBy" example:"zitadel"`
	Capabilities AccountCapabilitiesBody `json:"capabilities"`
}

type GetAccountInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
}

type GetAccountOutput struct {
	Body AccountBody
}

type PasswordResetRequestInput struct {
	Body struct {
		Email string `json:"email" format:"email" example:"demo@example.com"`
	}
}

type PasswordResetRequestOutput struct{}

type UpdateAccountProfileInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	Body          struct {
		DisplayName string `json:"displayName" minLength:"1" maxLength:"120" example:"Demo User"`
	}
}

type UpdateAccountProfileOutput struct {
	Body SessionBody
}

type ChangeAccountPasswordInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	Body          struct {
		CurrentPassword string `json:"currentPassword" minLength:"1"`
		NewPassword     string `json:"newPassword" minLength:"8"`
	}
}

type ChangeAccountPasswordOutput struct{}

type CompletePasswordResetInput struct {
	Body struct {
		Token       string `json:"token" minLength:"1"`
		NewPassword string `json:"newPassword" minLength:"8"`
	}
}

type CompletePasswordResetOutput struct{}

type StartAccountEmailChangeInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	Body          struct {
		NewEmail string `json:"newEmail" format:"email" example:"new-email@example.com"`
	}
}

type StartAccountEmailChangeOutput struct {
	Body struct {
		VerificationRequired bool `json:"verificationRequired"`
	}
}

type VerifyAccountEmailInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	Body          struct {
		VerificationCode string `json:"verificationCode" minLength:"1"`
	}
}

type VerifyAccountEmailOutput struct {
	Body SessionBody
}

func registerAccountRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{
		OperationID: "getAccount",
		Method:      http.MethodGet,
		Path:        "/api/v1/account",
		Summary:     "現在のアカウント設定を返す",
		Tags:        []string{DocTagAuthSession},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *GetAccountInput) (*GetAccountOutput, error) {
		if deps.AccountService == nil {
			return nil, huma.Error501NotImplemented("account settings are not configured")
		}
		account, err := deps.AccountService.CurrentAccount(ctx, input.SessionCookie.Value)
		if err != nil {
			return nil, toHTTPErrorWithLog(ctx, deps, "getAccount", err)
		}
		return &GetAccountOutput{Body: toAccountBody(account)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "requestAccountPasswordReset",
		Method:        http.MethodPost,
		Path:          "/api/v1/account/password-reset/request",
		Summary:       "パスワード再設定メールを要求する",
		Tags:          []string{DocTagAuthSession},
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *PasswordResetRequestInput) (*PasswordResetRequestOutput, error) {
		if deps.AccountService == nil {
			return nil, huma.Error501NotImplemented("account settings are not configured")
		}
		err := deps.AccountService.RequestPasswordReset(ctx, input.Body.Email, auditRequest(ctx))
		if err != nil && !errors.Is(err, service.ErrAuthModeUnsupported) {
			return nil, toAccountHTTPError(ctx, deps, "requestAccountPasswordReset", err)
		}
		return &PasswordResetRequestOutput{}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "completeAccountPasswordReset",
		Method:        http.MethodPost,
		Path:          "/api/v1/account/password-reset/complete",
		Summary:       "パスワード再設定 token で local password を更新する",
		Tags:          []string{DocTagAuthSession},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, input *CompletePasswordResetInput) (*CompletePasswordResetOutput, error) {
		if deps.AccountService == nil {
			return nil, huma.Error501NotImplemented("account settings are not configured")
		}
		if err := deps.AccountService.CompletePasswordReset(ctx, input.Body.Token, input.Body.NewPassword, auditRequest(ctx)); err != nil {
			return nil, toAccountHTTPError(ctx, deps, "completeAccountPasswordReset", err)
		}
		return &CompletePasswordResetOutput{}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "updateAccountProfile",
		Method:      http.MethodPatch,
		Path:        "/api/v1/account/profile",
		Summary:     "現在のユーザーの表示名を更新する",
		Tags:        []string{DocTagAuthSession},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *UpdateAccountProfileInput) (*UpdateAccountProfileOutput, error) {
		if deps.AccountService == nil {
			return nil, huma.Error501NotImplemented("account settings are not configured")
		}
		user, err := deps.AccountService.UpdateProfile(ctx, input.SessionCookie.Value, input.CSRFToken, input.Body.DisplayName, auditRequest(ctx))
		if err != nil {
			return nil, toAccountHTTPError(ctx, deps, "updateAccountProfile", err)
		}
		return &UpdateAccountProfileOutput{Body: SessionBody{User: toUserResponse(user)}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "changeAccountPassword",
		Method:        http.MethodPost,
		Path:          "/api/v1/account/password/change",
		Summary:       "現在のユーザーのパスワードを変更する",
		Tags:          []string{DocTagAuthSession},
		DefaultStatus: http.StatusNoContent,
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *ChangeAccountPasswordInput) (*ChangeAccountPasswordOutput, error) {
		if deps.AccountService == nil {
			return nil, huma.Error501NotImplemented("account settings are not configured")
		}
		if err := deps.AccountService.ChangePassword(ctx, input.SessionCookie.Value, input.CSRFToken, input.Body.CurrentPassword, input.Body.NewPassword, auditRequest(ctx)); err != nil {
			return nil, toAccountHTTPError(ctx, deps, "changeAccountPassword", err)
		}
		return &ChangeAccountPasswordOutput{}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "startAccountEmailChange",
		Method:      http.MethodPost,
		Path:        "/api/v1/account/email/change",
		Summary:     "現在のユーザーのメールアドレス変更を開始する",
		Tags:        []string{DocTagAuthSession},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *StartAccountEmailChangeInput) (*StartAccountEmailChangeOutput, error) {
		if deps.AccountService == nil {
			return nil, huma.Error501NotImplemented("account settings are not configured")
		}
		if err := deps.AccountService.StartEmailChange(ctx, input.SessionCookie.Value, input.CSRFToken, input.Body.NewEmail, auditRequest(ctx)); err != nil {
			return nil, toAccountHTTPError(ctx, deps, "startAccountEmailChange", err)
		}
		out := &StartAccountEmailChangeOutput{}
		out.Body.VerificationRequired = true
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "verifyAccountEmail",
		Method:      http.MethodPost,
		Path:        "/api/v1/account/email/verify",
		Summary:     "現在のユーザーのメールアドレス変更を検証する",
		Tags:        []string{DocTagAuthSession},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *VerifyAccountEmailInput) (*VerifyAccountEmailOutput, error) {
		if deps.AccountService == nil {
			return nil, huma.Error501NotImplemented("account settings are not configured")
		}
		user, err := deps.AccountService.VerifyEmailChange(ctx, input.SessionCookie.Value, input.CSRFToken, input.Body.VerificationCode, auditRequest(ctx))
		if err != nil {
			return nil, toAccountHTTPError(ctx, deps, "verifyAccountEmail", err)
		}
		return &VerifyAccountEmailOutput{Body: SessionBody{User: toUserResponse(user)}}, nil
	})
}

func toAccountBody(account service.AccountInfo) AccountBody {
	return AccountBody{
		User:      toUserResponse(account.User),
		AuthMode:  account.AuthMode,
		Provider:  account.Provider,
		ManagedBy: account.ManagedBy,
		Capabilities: AccountCapabilitiesBody{
			CanEditProfile:    account.CanEditProfile,
			CanChangeEmail:    account.CanChangeEmail,
			CanChangePassword: account.CanChangePassword,
		},
	}
}

func toAccountHTTPError(ctx context.Context, deps Dependencies, operation string, err error) error {
	var providerErr *service.IdentityProviderError
	switch {
	case errors.Is(err, service.ErrInvalidAccountInput):
		return huma.Error400BadRequest("invalid account input")
	case errors.Is(err, service.ErrAccountOperationDisabled):
		return huma.Error403Forbidden("account operation is managed by identity provider")
	case errors.Is(err, service.ErrAccountIdentityUnavailable):
		return huma.Error501NotImplemented("account identity management is not configured")
	case errors.Is(err, service.ErrPasswordResetTokenInvalid):
		return huma.Error400BadRequest("invalid or expired password reset token")
	case errors.Is(err, service.ErrIdentityProvisioningUnavailable):
		return huma.Error501NotImplemented("identity provisioning is not configured")
	case errors.As(err, &providerErr):
		detail := providerErr.Detail
		if detail == "" {
			detail = "identity provider rejected the request"
		}
		if providerErr.StatusCode >= 400 && providerErr.StatusCode < 500 {
			return huma.Error400BadRequest(detail)
		}
		return huma.Error503ServiceUnavailable(detail)
	case errors.Is(err, service.ErrInvalidCredentials):
		return huma.Error401Unauthorized("invalid credentials")
	default:
		return toHTTPErrorWithLog(ctx, deps, operation, err)
	}
}
