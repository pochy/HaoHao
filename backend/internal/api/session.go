package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"

	"example.com/haohao/backend/internal/auth"
	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type UserResponse struct {
	PublicID    string `json:"publicId" format:"uuid" example:"018f2f05-c6c9-7a49-b32d-04f4dd84ef4a"`
	Email       string `json:"email" format:"email" example:"demo@example.com"`
	DisplayName string `json:"displayName" example:"Demo User"`
}

type SessionBody struct {
	User          UserResponse       `json:"user"`
	SupportAccess *SupportAccessBody `json:"supportAccess,omitempty"`
}

type GetSessionInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
}

type GetSessionOutput struct {
	Body SessionBody
}

type LoginInput struct {
	Body struct {
		Email    string `json:"email" format:"email" example:"demo@example.com"`
		Password string `json:"password" minLength:"8" example:"changeme123"`
	}
}

type LoginOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      SessionBody
}

type GetCSRFInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
}

type GetCSRFOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

type RefreshSessionInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
}

type RefreshSessionOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

type LogoutInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
}

type LocalStepUpInput struct {
	SessionCookie http.Cookie `cookie:"SESSION_ID"`
	CSRFToken     string      `header:"X-CSRF-Token" required:"true"`
	Body          struct {
		Token string `json:"token"`
	}
}

type LocalStepUpOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

type LogoutBody struct {
	PostLogoutURL string `json:"postLogoutURL,omitempty" format:"uri" example:"http://localhost:8081/oidc/v1/end_session?id_token_hint=..."`
}

type LogoutOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      LogoutBody
}

func registerSessionRoutes(api huma.API, deps Dependencies) {
	huma.Register(api, huma.Operation{
		OperationID: "getSession",
		Method:      http.MethodGet,
		Path:        "/api/v1/session",
		Summary:     "現在のセッションを返す",
		Tags:        []string{DocTagAuthSession},
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *GetSessionInput) (*GetSessionOutput, error) {
		current, err := deps.SessionService.CurrentSession(ctx, input.SessionCookie.Value)
		if err != nil {
			return nil, toHTTPErrorWithLog(ctx, deps, "", err)
		}

		body := SessionBody{User: toUserResponse(current.User)}
		if current.SupportAccess != nil {
			access := toSupportAccessBody(*current.SupportAccess)
			body.SupportAccess = &access
		}
		return &GetSessionOutput{Body: body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "login",
		Method:      http.MethodPost,
		Path:        "/api/v1/login",
		Summary:     "ログインして Cookie セッションを払い出す",
		Tags:        []string{DocTagAuthSession},
	}, func(ctx context.Context, input *LoginInput) (*LoginOutput, error) {
		user, sessionID, csrfToken, err := deps.SessionService.Login(ctx, input.Body.Email, input.Body.Password, auditRequest(ctx))
		if err != nil {
			return nil, toHTTPErrorWithLog(ctx, deps, "", err)
		}

		return &LoginOutput{
			SetCookie: []http.Cookie{
				auth.NewSessionCookie(sessionID, deps.CookieSecure, deps.SessionTTL),
				auth.NewXSRFCookie(csrfToken, deps.CookieSecure, deps.SessionTTL),
			},
			Body: SessionBody{
				User: toUserResponse(user),
			},
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "getCSRF",
		Method:        http.MethodGet,
		Path:          "/api/v1/csrf",
		Summary:       "CSRF token を再発行する",
		Tags:          []string{DocTagAuthSession},
		DefaultStatus: http.StatusNoContent,
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *GetCSRFInput) (*GetCSRFOutput, error) {
		csrfToken, err := deps.SessionService.ReissueCSRF(ctx, input.SessionCookie.Value)
		if err != nil {
			return nil, toHTTPErrorWithLog(ctx, deps, "", err)
		}

		return &GetCSRFOutput{
			SetCookie: []http.Cookie{
				auth.NewXSRFCookie(csrfToken, deps.CookieSecure, deps.SessionTTL),
			},
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "refreshSession",
		Method:        http.MethodPost,
		Path:          "/api/v1/session/refresh",
		Summary:       "セッションを再発行する",
		Tags:          []string{DocTagAuthSession},
		DefaultStatus: http.StatusNoContent,
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *RefreshSessionInput) (*RefreshSessionOutput, error) {
		sessionID, csrfToken, err := deps.SessionService.RefreshSession(ctx, input.SessionCookie.Value, input.CSRFToken, auditRequest(ctx))
		if err != nil {
			return nil, toHTTPErrorWithLog(ctx, deps, "", err)
		}

		return &RefreshSessionOutput{
			SetCookie: []http.Cookie{
				auth.NewSessionCookie(sessionID, deps.CookieSecure, deps.SessionTTL),
				auth.NewXSRFCookie(csrfToken, deps.CookieSecure, deps.SessionTTL),
			},
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "logout",
		Method:        http.MethodPost,
		Path:          "/api/v1/logout",
		Summary:       "セッションを破棄する",
		Tags:          []string{DocTagAuthSession},
		DefaultStatus: http.StatusOK,
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *LogoutInput) (*LogoutOutput, error) {
		idTokenHint, err := deps.SessionService.Logout(ctx, input.SessionCookie.Value, input.CSRFToken, auditRequest(ctx))
		if err != nil && !errors.Is(err, service.ErrUnauthorized) {
			return nil, toHTTPErrorWithLog(ctx, deps, "", err)
		}

		return &LogoutOutput{
			SetCookie: []http.Cookie{
				auth.ExpiredSessionCookie(deps.CookieSecure),
				auth.ExpiredXSRFCookie(deps.CookieSecure),
			},
			Body: LogoutBody{
				PostLogoutURL: buildPostLogoutURL(deps, idTokenHint),
			},
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "localStepUp",
		Method:        http.MethodPost,
		Path:          "/api/v1/auth/local-step-up",
		Summary:       "local auth 用の step-up bypass を現在の session に記録する",
		Tags:          []string{DocTagAuthSession},
		DefaultStatus: http.StatusNoContent,
		Security: []map[string][]string{
			{"cookieAuth": {}},
		},
	}, func(ctx context.Context, input *LocalStepUpInput) (*LocalStepUpOutput, error) {
		if deps.AuthMode != "local" || deps.StepUpLocalBypassToken == "" {
			return nil, huma.Error404NotFound("local step-up is not configured")
		}
		if subtle.ConstantTimeCompare([]byte(input.Body.Token), []byte(deps.StepUpLocalBypassToken)) != 1 {
			return nil, huma.Error403Forbidden("invalid local step-up token")
		}
		csrfToken, err := deps.SessionService.CompleteLocalStepUp(ctx, input.SessionCookie.Value, input.CSRFToken, auditRequest(ctx))
		if err != nil {
			return nil, toHTTPErrorWithLog(ctx, deps, "local step-up", err)
		}
		return &LocalStepUpOutput{
			SetCookie: []http.Cookie{
				auth.NewXSRFCookie(csrfToken, deps.CookieSecure, deps.SessionTTL),
			},
		}, nil
	})
}

func toUserResponse(user service.User) UserResponse {
	return UserResponse{
		PublicID:    user.PublicID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
	}
}

func toHTTPError(err error) error {
	return toHTTPErrorWithLog(context.Background(), Dependencies{}, "", err)
}
