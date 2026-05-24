package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"example.com/haohao/backend/internal/auth"
)

type OIDCLoginResult struct {
	SessionID string
	CSRFToken string
	ReturnTo  string
}

type OIDCLoginService struct {
	providerName    string
	oidcClient      *auth.OIDCClient
	loginState      *auth.LoginStateStore
	identity        *IdentityService
	authzService    *AuthzService
	sessionService  *SessionService
	stepUpACRValues string
}

func NewOIDCLoginService(providerName string, oidcClient *auth.OIDCClient, loginState *auth.LoginStateStore, identity *IdentityService, authzService *AuthzService, sessionService *SessionService) *OIDCLoginService {
	return &OIDCLoginService{
		providerName:   providerName,
		oidcClient:     oidcClient,
		loginState:     loginState,
		identity:       identity,
		authzService:   authzService,
		sessionService: sessionService,
	}
}

func (s *OIDCLoginService) StartLogin(ctx context.Context, returnTo, loginHint string) (string, error) {
	return s.startLogin(ctx, returnTo, loginHint, "", 0, false)
}

func (s *OIDCLoginService) StartStepUp(ctx context.Context, returnTo, sessionID string) (string, error) {
	if s == nil || s.sessionService == nil {
		return "", ErrAuthModeUnsupported
	}
	current, err := s.sessionService.CurrentSession(ctx, sessionID)
	if err != nil {
		return "", err
	}
	return s.startLogin(ctx, returnTo, current.User.Email, sessionID, current.User.ID, true)
}

func (s *OIDCLoginService) SetStepUpACRValues(value string) {
	if s != nil {
		s.stepUpACRValues = strings.TrimSpace(value)
	}
}

func (s *OIDCLoginService) startLogin(ctx context.Context, returnTo, loginHint, sessionID string, userID int64, stepUp bool) (string, error) {
	if s == nil || s.oidcClient == nil || s.loginState == nil {
		return "", ErrAuthModeUnsupported
	}

	mode := "login"
	if stepUp {
		mode = "step_up"
	}
	state, record, err := s.loginState.CreateWithMode(ctx, sanitizeReturnTo(returnTo), mode, sessionID, userID)
	if err != nil {
		return "", fmt.Errorf("create oidc login state: %w", err)
	}

	return s.oidcClient.AuthorizeURL(state, record.Nonce, record.CodeVerifier, auth.AuthorizeOptions{
		LoginHint: sanitizeLoginHint(loginHint),
		StepUp:    stepUp,
		ACRValues: s.stepUpACRValues,
	}), nil
}

func (s *OIDCLoginService) FinishLogin(ctx context.Context, code, state string, auditRequest AuditRequest) (OIDCLoginResult, error) {
	if s == nil || s.oidcClient == nil || s.loginState == nil || s.identity == nil || s.sessionService == nil {
		return OIDCLoginResult{}, ErrAuthModeUnsupported
	}

	loginState, err := s.loginState.Consume(ctx, state)
	if err != nil {
		return OIDCLoginResult{}, fmt.Errorf("consume oidc login state: %w", err)
	}

	identity, err := s.oidcClient.ExchangeCode(ctx, code, loginState.CodeVerifier, loginState.Nonce)
	if err != nil {
		return OIDCLoginResult{}, fmt.Errorf("finish oidc code exchange: %w", err)
	}

	user, err := s.identity.ResolveOrCreateUser(ctx, ExternalIdentity{
		Provider:      s.providerName,
		Subject:       identity.Claims.Subject,
		Email:         identity.Claims.Email,
		EmailVerified: identity.Claims.EmailVerified,
		DisplayName:   identity.Claims.Name,
	})
	if err != nil {
		return OIDCLoginResult{}, fmt.Errorf("resolve local user for oidc identity: %w", err)
	}

	if loginState.Mode == "step_up" {
		if loginState.SessionID == "" || loginState.UserID <= 0 || loginState.UserID != user.ID {
			return OIDCLoginResult{}, ErrUnauthorized
		}
		csrfToken, err := s.sessionService.CompleteStepUp(ctx, loginState.SessionID, identity.RawIDToken, identity.AuthStrength, auditRequest)
		if err != nil {
			return OIDCLoginResult{}, fmt.Errorf("complete oidc step-up: %w", err)
		}
		return OIDCLoginResult{
			SessionID: loginState.SessionID,
			CSRFToken: csrfToken,
			ReturnTo:  sanitizeReturnTo(loginState.ReturnTo),
		}, nil
	}

	sessionID, csrfToken, err := s.sessionService.IssueSessionWithProviderHintAndAuthStrength(ctx, user.ID, identity.RawIDToken, identity.AuthStrength)
	if err != nil {
		return OIDCLoginResult{}, fmt.Errorf("issue local session for oidc login: %w", err)
	}
	if s.sessionService.audit != nil {
		if err := s.sessionService.audit.Record(ctx, AuditEventInput{
			AuditContext: UserAuditContext(user.ID, user.DefaultTenantID, auditRequest),
			Action:       "session.login",
			TargetType:   "session",
			TargetID:     "browser",
		}); err != nil {
			_ = s.sessionService.store.Delete(ctx, sessionID)
			return OIDCLoginResult{}, err
		}
	}

	return OIDCLoginResult{
		SessionID: sessionID,
		CSRFToken: csrfToken,
		ReturnTo:  sanitizeReturnTo(loginState.ReturnTo),
	}, nil
}

func sanitizeReturnTo(returnTo string) string {
	trimmed := strings.TrimSpace(returnTo)
	if trimmed == "" {
		return "/"
	}
	if !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") {
		return "/"
	}
	return trimmed
}

func sanitizeLoginHint(loginHint string) string {
	return strings.TrimSpace(loginHint)
}

func IsOIDCLoginFailure(err error) bool {
	return err != nil && (errors.Is(err, auth.ErrLoginStateNotFound) || errors.Is(err, ErrInvalidExternalIdentity))
}
