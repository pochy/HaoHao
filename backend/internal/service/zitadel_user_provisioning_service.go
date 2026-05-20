package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	ErrIdentityProvisioningUnavailable = errors.New("identity provisioning is unavailable")
	ErrIdentityProvisioningFailed      = errors.New("identity provisioning failed")
)

type IdentityProviderError struct {
	Provider   string
	Operation  string
	StatusCode int
	Detail     string
	Err        error
}

func (e *IdentityProviderError) Error() string {
	if e == nil {
		return ""
	}
	detail := strings.TrimSpace(e.Detail)
	if detail == "" {
		detail = "identity provider request failed"
	}
	if e.StatusCode > 0 {
		return fmt.Sprintf("%s %s returned %d: %s", e.Provider, e.Operation, e.StatusCode, detail)
	}
	return fmt.Sprintf("%s %s failed: %s", e.Provider, e.Operation, detail)
}

func (e *IdentityProviderError) Unwrap() error {
	if e == nil || e.Err == nil {
		return ErrIdentityProvisioningFailed
	}
	return e.Err
}

type TenantInvitationIdentityProvisioner interface {
	EnsureHumanUser(ctx context.Context, email string) (IdentityProvisioningResult, error)
	CreateHumanUserWithPassword(ctx context.Context, input IdentityRegistrationInput) (IdentityRegistrationResult, error)
}

type IdentityProvisioningResult struct {
	DeliveryMode          string
	UserID                string
	InviteCode            string
	LoginURL              string
	EmailVerificationCode string
}

type IdentityRegistrationInput struct {
	Email       string
	DisplayName string
	Password    string
}

type IdentityRegistrationResult struct {
	UserID            string
	Email             string
	DisplayName       string
	AlreadyExist      bool
	RecoveredExisting bool
}

type UnavailableIdentityProvisioner struct {
	reason string
}

func NewUnavailableIdentityProvisioner(reason string) UnavailableIdentityProvisioner {
	return UnavailableIdentityProvisioner{reason: strings.TrimSpace(reason)}
}

func (p UnavailableIdentityProvisioner) EnsureHumanUser(ctx context.Context, email string) (IdentityProvisioningResult, error) {
	if p.reason == "" {
		return IdentityProvisioningResult{}, ErrIdentityProvisioningUnavailable
	}
	return IdentityProvisioningResult{}, fmt.Errorf("%w: %s", ErrIdentityProvisioningUnavailable, p.reason)
}

func (p UnavailableIdentityProvisioner) CreateHumanUserWithPassword(ctx context.Context, input IdentityRegistrationInput) (IdentityRegistrationResult, error) {
	if p.reason == "" {
		return IdentityRegistrationResult{}, ErrIdentityProvisioningUnavailable
	}
	return IdentityRegistrationResult{}, fmt.Errorf("%w: %s", ErrIdentityProvisioningUnavailable, p.reason)
}

type ZitadelUserProvisioningConfig struct {
	Issuer          string
	ManagementToken string
	OrganizationID  string
	DefaultLanguage string
	DeliveryMode    string
	HTTPClient      *http.Client
}

type ZitadelUserProvisioningService struct {
	baseURL         string
	token           string
	organizationID  string
	defaultLanguage string
	deliveryMode    string
	client          *http.Client
}

type zitadelCreateUserResponse struct {
	ID        string `json:"id"`
	UserID    string `json:"userId"`
	EmailCode string `json:"emailCode"`
}

type zitadelOrgMeResponse struct {
	Org struct {
		ID string `json:"id"`
	} `json:"org"`
}

type zitadelListUsersResponse struct {
	Result []struct {
		UserID     string   `json:"userId"`
		Username   string   `json:"username"`
		LoginNames []string `json:"loginNames"`
		Human      *struct {
			Email struct {
				Email string `json:"email"`
			} `json:"email"`
			PasswordChanged string `json:"passwordChanged"`
		} `json:"human"`
	} `json:"result"`
}

type zitadelUserProfileResponse struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
	Human    *struct {
		Profile struct {
			DisplayName string `json:"displayName"`
		} `json:"profile"`
		Email struct {
			Email      string `json:"email"`
			IsVerified bool   `json:"isVerified"`
		} `json:"email"`
	} `json:"human"`
}

func NewZitadelUserProvisioningService(cfg ZitadelUserProvisioningConfig) *ZitadelUserProvisioningService {
	return &ZitadelUserProvisioningService{
		baseURL:         strings.TrimRight(strings.TrimSpace(cfg.Issuer), "/"),
		token:           strings.TrimSpace(cfg.ManagementToken),
		organizationID:  strings.TrimSpace(cfg.OrganizationID),
		defaultLanguage: defaultLanguage(cfg.DefaultLanguage),
		deliveryMode:    zitadelInviteDeliveryMode(cfg.DeliveryMode),
		client:          httpClientOrDefault(cfg.HTTPClient),
	}
}

func (s *ZitadelUserProvisioningService) EnsureHumanUser(ctx context.Context, email string) (IdentityProvisioningResult, error) {
	if s == nil || s.baseURL == "" || s.token == "" {
		return IdentityProvisioningResult{}, ErrIdentityProvisioningUnavailable
	}
	email = normalizeEmail(email)
	if email == "" {
		return IdentityProvisioningResult{}, fmt.Errorf("%w: email is required", ErrInvalidTenantInvitation)
	}

	organizationID, err := s.resolveOrganizationID(ctx)
	if err != nil {
		return IdentityProvisioningResult{}, err
	}

	body, err := json.Marshal(zitadelCreateHumanUserRequest(email, organizationID, s.defaultLanguage, s.deliveryMode))
	if err != nil {
		return IdentityProvisioningResult{}, fmt.Errorf("%w: encode request: %v", ErrIdentityProvisioningFailed, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v2/users/new", bytes.NewReader(body))
	if err != nil {
		return IdentityProvisioningResult{}, fmt.Errorf("%w: build request: %v", ErrIdentityProvisioningFailed, err)
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if organizationID != "" {
		req.Header.Set("x-zitadel-orgid", organizationID)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return IdentityProvisioningResult{}, fmt.Errorf("%w: call zitadel: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resp.Body.Close()

	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		var created zitadelCreateUserResponse
		_ = json.Unmarshal(responseBody, &created)
		if created.ID != "" {
			result, err := s.createInviteCode(ctx, created.ID, email, organizationID)
			result.UserID = created.ID
			result.EmailVerificationCode = created.EmailCode
			return result, err
		}
		return IdentityProvisioningResult{DeliveryMode: s.deliveryMode, EmailVerificationCode: created.EmailCode}, nil
	}
	if zitadelConflictMeansAlreadyExists(resp.StatusCode, responseBody) {
		existing, hasPassword, err := s.findHumanUser(ctx, email, organizationID)
		if err != nil {
			return IdentityProvisioningResult{}, err
		}
		if existing == "" || hasPassword {
			return IdentityProvisioningResult{DeliveryMode: s.deliveryMode, UserID: existing}, nil
		}
		return s.createInviteCode(ctx, existing, email, organizationID)
	}
	return IdentityProvisioningResult{}, fmt.Errorf("%w: zitadel returned %d: %s", ErrIdentityProvisioningFailed, resp.StatusCode, strings.TrimSpace(string(responseBody)))
}

func (s *ZitadelUserProvisioningService) CreateHumanUserWithPassword(ctx context.Context, input IdentityRegistrationInput) (IdentityRegistrationResult, error) {
	if s == nil || s.baseURL == "" || s.token == "" {
		return IdentityRegistrationResult{}, ErrIdentityProvisioningUnavailable
	}
	email := normalizeEmail(input.Email)
	password := strings.TrimSpace(input.Password)
	displayName := strings.TrimSpace(input.DisplayName)
	if email == "" || password == "" {
		return IdentityRegistrationResult{}, fmt.Errorf("%w: email and password are required", ErrInvalidTenantInvitation)
	}
	if displayName == "" {
		displayName = fallbackDisplayName(email, "")
	}

	organizationID, err := s.resolveOrganizationID(ctx)
	if err != nil {
		return IdentityRegistrationResult{}, err
	}

	body, err := json.Marshal(zitadelHumanUserPasswordRequest(email, displayName, password, s.defaultLanguage))
	if err != nil {
		return IdentityRegistrationResult{}, fmt.Errorf("%w: encode password registration request: %v", ErrIdentityProvisioningFailed, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v2/users/human", bytes.NewReader(body))
	if err != nil {
		return IdentityRegistrationResult{}, fmt.Errorf("%w: build password registration request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(req, organizationID)

	resp, err := s.client.Do(req)
	if err != nil {
		return IdentityRegistrationResult{}, fmt.Errorf("%w: call zitadel password registration: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resp.Body.Close()

	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		var created zitadelCreateUserResponse
		_ = json.Unmarshal(responseBody, &created)
		userID := created.UserID
		if userID == "" {
			userID = created.ID
		}
		if userID == "" {
			return IdentityRegistrationResult{}, fmt.Errorf("%w: zitadel password registration response did not include user id", ErrIdentityProvisioningFailed)
		}
		return IdentityRegistrationResult{
			UserID:      userID,
			Email:       email,
			DisplayName: displayName,
		}, nil
	}
	if zitadelConflictMeansAlreadyExists(resp.StatusCode, responseBody) {
		existing, hasPassword, err := s.findHumanUser(ctx, email, organizationID)
		if err != nil {
			return IdentityRegistrationResult{}, err
		}
		if existing == "" {
			return IdentityRegistrationResult{}, fmt.Errorf("%w: zitadel user already exists but could not be found", ErrIdentityProvisioningFailed)
		}
		if !hasPassword {
			if err := s.resetHumanPassword(ctx, existing, password, organizationID); err != nil {
				return IdentityRegistrationResult{}, err
			}
			return IdentityRegistrationResult{
				UserID:            existing,
				Email:             email,
				DisplayName:       displayName,
				RecoveredExisting: true,
			}, nil
		}
		return IdentityRegistrationResult{
			UserID:       existing,
			Email:        email,
			DisplayName:  displayName,
			AlreadyExist: true,
		}, nil
	}
	return IdentityRegistrationResult{}, fmt.Errorf("%w: zitadel password registration returned %d: %s", ErrIdentityProvisioningFailed, resp.StatusCode, strings.TrimSpace(string(responseBody)))
}

func (s *ZitadelUserProvisioningService) FindHumanUserByEmail(ctx context.Context, email string) (string, bool, error) {
	if s == nil || s.baseURL == "" || s.token == "" {
		return "", false, ErrIdentityProvisioningUnavailable
	}
	email = normalizeEmail(email)
	if email == "" {
		return "", false, fmt.Errorf("%w: email is required", ErrInvalidAccountInput)
	}
	organizationID, err := s.resolveOrganizationID(ctx)
	if err != nil {
		return "", false, err
	}
	return s.findHumanUser(ctx, email, organizationID)
}

func (s *ZitadelUserProvisioningService) RequestHumanPasswordReset(ctx context.Context, userID string) error {
	if s == nil || s.baseURL == "" || s.token == "" {
		return ErrIdentityProvisioningUnavailable
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return fmt.Errorf("%w: user id is required", ErrInvalidAccountInput)
	}
	organizationID, err := s.resolveOrganizationID(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v2/users/"+userID+"/password_reset", strings.NewReader(`{"sendLink":{}}`))
	if err != nil {
		return fmt.Errorf("%w: build password reset link request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(req, organizationID)
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: call zitadel password reset link: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return zitadelProviderHTTPError("password reset link", resp.StatusCode, body)
	}
	return nil
}

func (s *ZitadelUserProvisioningService) ResetHumanPassword(ctx context.Context, userID, newPassword string) error {
	if s == nil || s.baseURL == "" || s.token == "" {
		return ErrIdentityProvisioningUnavailable
	}
	userID = strings.TrimSpace(userID)
	newPassword = strings.TrimSpace(newPassword)
	if userID == "" || len([]rune(newPassword)) < 8 {
		return fmt.Errorf("%w: user id and password are required", ErrInvalidAccountInput)
	}
	organizationID, err := s.resolveOrganizationID(ctx)
	if err != nil {
		return err
	}
	return s.resetHumanPassword(ctx, userID, newPassword, organizationID)
}

func (s *ZitadelUserProvisioningService) ChangeHumanPassword(ctx context.Context, userID, currentPassword, newPassword string) error {
	if s == nil || s.baseURL == "" || s.token == "" {
		return ErrIdentityProvisioningUnavailable
	}
	userID = strings.TrimSpace(userID)
	currentPassword = strings.TrimSpace(currentPassword)
	newPassword = strings.TrimSpace(newPassword)
	if userID == "" || currentPassword == "" || newPassword == "" {
		return fmt.Errorf("%w: user id, current password, and new password are required", ErrInvalidAccountInput)
	}
	organizationID, err := s.resolveOrganizationID(ctx)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{
		"currentPassword": currentPassword,
		"newPassword": map[string]any{
			"password":       newPassword,
			"changeRequired": false,
		},
	})
	if err != nil {
		return fmt.Errorf("%w: encode password change request: %v", ErrIdentityProvisioningFailed, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v2/users/"+userID+"/password", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: build password change request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(req, organizationID)
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: call zitadel password change: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return ErrInvalidCredentials
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: zitadel password change returned %d: %s", ErrIdentityProvisioningFailed, resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	return nil
}

func (s *ZitadelUserProvisioningService) UpdateHumanProfile(ctx context.Context, userID, displayName string) error {
	if s == nil || s.baseURL == "" || s.token == "" {
		return ErrIdentityProvisioningUnavailable
	}
	userID = strings.TrimSpace(userID)
	displayName = strings.TrimSpace(displayName)
	if userID == "" || displayName == "" {
		return fmt.Errorf("%w: user id and display name are required", ErrInvalidAccountInput)
	}
	organizationID, err := s.resolveOrganizationID(ctx)
	if err != nil {
		return err
	}
	givenName, familyName := splitDisplayName(displayName)
	body, err := json.Marshal(map[string]any{
		"human": map[string]any{
			"profile": map[string]any{
				"givenName":   givenName,
				"familyName":  familyName,
				"displayName": displayName,
			},
		},
	})
	if err != nil {
		return fmt.Errorf("%w: encode profile update request: %v", ErrIdentityProvisioningFailed, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, s.baseURL+"/v2/users/"+userID, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: build profile update request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(req, organizationID)
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: call zitadel profile update: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: zitadel profile update returned %d: %s", ErrIdentityProvisioningFailed, resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	return nil
}

func (s *ZitadelUserProvisioningService) StartHumanEmailChange(ctx context.Context, userID, newEmail string) error {
	if s == nil || s.baseURL == "" || s.token == "" {
		return ErrIdentityProvisioningUnavailable
	}
	userID = strings.TrimSpace(userID)
	newEmail = normalizeEmail(newEmail)
	if userID == "" || newEmail == "" {
		return fmt.Errorf("%w: user id and email are required", ErrInvalidAccountInput)
	}
	organizationID, err := s.resolveOrganizationID(ctx)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{
		"email":    newEmail,
		"sendCode": map[string]any{},
	})
	if err != nil {
		return fmt.Errorf("%w: encode email change request: %v", ErrIdentityProvisioningFailed, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v2/users/"+userID+"/email", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: build email change request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(req, organizationID)
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: call zitadel email change: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: zitadel email change returned %d: %s", ErrIdentityProvisioningFailed, resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	return nil
}

func (s *ZitadelUserProvisioningService) VerifyHumanEmail(ctx context.Context, userID, code string) (ExternalIdentity, error) {
	if s == nil || s.baseURL == "" || s.token == "" {
		return ExternalIdentity{}, ErrIdentityProvisioningUnavailable
	}
	userID = strings.TrimSpace(userID)
	code = strings.TrimSpace(code)
	if userID == "" || code == "" {
		return ExternalIdentity{}, fmt.Errorf("%w: user id and verification code are required", ErrInvalidAccountInput)
	}
	organizationID, err := s.resolveOrganizationID(ctx)
	if err != nil {
		return ExternalIdentity{}, err
	}
	body, err := json.Marshal(map[string]any{"verificationCode": code})
	if err != nil {
		return ExternalIdentity{}, fmt.Errorf("%w: encode email verification request: %v", ErrIdentityProvisioningFailed, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v2/users/"+userID+"/email/verify", bytes.NewReader(body))
	if err != nil {
		return ExternalIdentity{}, fmt.Errorf("%w: build email verification request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(req, organizationID)
	resp, err := s.client.Do(req)
	if err != nil {
		return ExternalIdentity{}, fmt.Errorf("%w: call zitadel email verification: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ExternalIdentity{}, fmt.Errorf("%w: zitadel email verification returned %d: %s", ErrIdentityProvisioningFailed, resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	return s.GetHumanUser(ctx, userID)
}

func (s *ZitadelUserProvisioningService) GetHumanUser(ctx context.Context, userID string) (ExternalIdentity, error) {
	if s == nil || s.baseURL == "" || s.token == "" {
		return ExternalIdentity{}, ErrIdentityProvisioningUnavailable
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return ExternalIdentity{}, fmt.Errorf("%w: user id is required", ErrInvalidAccountInput)
	}
	organizationID, err := s.resolveOrganizationID(ctx)
	if err != nil {
		return ExternalIdentity{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/v2/users/"+userID, nil)
	if err != nil {
		return ExternalIdentity{}, fmt.Errorf("%w: build user get request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(req, organizationID)
	resp, err := s.client.Do(req)
	if err != nil {
		return ExternalIdentity{}, fmt.Errorf("%w: call zitadel user get: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ExternalIdentity{}, fmt.Errorf("%w: zitadel user get returned %d: %s", ErrIdentityProvisioningFailed, resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	var out zitadelUserProfileResponse
	if err := json.Unmarshal(responseBody, &out); err != nil {
		return ExternalIdentity{}, fmt.Errorf("%w: decode user get response: %v", ErrIdentityProvisioningFailed, err)
	}
	if out.Human == nil {
		return ExternalIdentity{}, fmt.Errorf("%w: zitadel user is not human", ErrIdentityProvisioningFailed)
	}
	return ExternalIdentity{
		Provider:      "zitadel",
		Subject:       userID,
		Email:         normalizeEmail(out.Human.Email.Email),
		EmailVerified: out.Human.Email.IsVerified,
		DisplayName:   strings.TrimSpace(out.Human.Profile.DisplayName),
	}, nil
}

func (s *ZitadelUserProvisioningService) resetHumanPassword(ctx context.Context, userID, password, organizationID string) error {
	resetReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v2/users/"+userID+"/password_reset", strings.NewReader(`{"returnCode":{}}`))
	if err != nil {
		return fmt.Errorf("%w: build password reset request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(resetReq, organizationID)
	resetResp, err := s.client.Do(resetReq)
	if err != nil {
		return fmt.Errorf("%w: call zitadel password reset: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resetResp.Body.Close()
	resetBody, _ := io.ReadAll(io.LimitReader(resetResp.Body, 8192))
	if resetResp.StatusCode < 200 || resetResp.StatusCode >= 300 {
		return zitadelProviderHTTPError("password reset", resetResp.StatusCode, resetBody)
	}
	var resetOut struct {
		VerificationCode string `json:"verificationCode"`
	}
	_ = json.Unmarshal(resetBody, &resetOut)
	if resetOut.VerificationCode == "" {
		return fmt.Errorf("%w: password reset response did not include verification code", ErrIdentityProvisioningFailed)
	}

	body, err := json.Marshal(map[string]any{
		"newPassword": map[string]any{
			"password":       password,
			"changeRequired": false,
		},
		"verificationCode": resetOut.VerificationCode,
	})
	if err != nil {
		return fmt.Errorf("%w: encode set password request: %v", ErrIdentityProvisioningFailed, err)
	}
	setReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v2/users/"+userID+"/password", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: build set password request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(setReq, organizationID)
	setResp, err := s.client.Do(setReq)
	if err != nil {
		return fmt.Errorf("%w: call zitadel set password: %v", ErrIdentityProvisioningFailed, err)
	}
	defer setResp.Body.Close()
	setBody, _ := io.ReadAll(io.LimitReader(setResp.Body, 8192))
	if setResp.StatusCode < 200 || setResp.StatusCode >= 300 {
		return zitadelProviderHTTPError("set password", setResp.StatusCode, setBody)
	}
	return nil
}

func zitadelProviderHTTPError(operation string, statusCode int, body []byte) error {
	return &IdentityProviderError{
		Provider:   "Zitadel",
		Operation:  strings.TrimSpace(operation),
		StatusCode: statusCode,
		Detail:     identityProviderErrorDetail(body),
		Err:        ErrIdentityProvisioningFailed,
	}
}

func identityProviderErrorDetail(body []byte) string {
	raw := strings.TrimSpace(string(body))
	if raw == "" {
		return "identity provider rejected the request"
	}
	var parsed any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return raw
	}
	messages := collectProviderMessages(parsed, nil)
	if len(messages) == 0 {
		return raw
	}
	return strings.Join(messages, "; ")
}

func collectProviderMessages(value any, messages []string) []string {
	switch typed := value.(type) {
	case map[string]any:
		for _, key := range []string{"message", "detail", "title", "reason", "error", "description"} {
			if raw, ok := typed[key].(string); ok {
				trimmed := strings.TrimSpace(raw)
				if trimmed != "" {
					messages = append(messages, trimmed)
				}
			}
		}
		for _, key := range []string{"details", "violations", "errors"} {
			if nested, ok := typed[key]; ok {
				messages = collectProviderMessages(nested, messages)
			}
		}
	case []any:
		for _, item := range typed {
			messages = collectProviderMessages(item, messages)
		}
	}
	return dedupeStrings(messages)
}

func dedupeStrings(values []string) []string {
	if len(values) < 2 {
		return values
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func zitadelCreateHumanUserRequest(email, organizationID, defaultLanguage, deliveryMode string) map[string]any {
	localPart := email
	if at := strings.IndexByte(email, '@'); at > 0 {
		localPart = email[:at]
	}
	request := map[string]any{
		"username":       email,
		"organizationId": organizationID,
		"human": map[string]any{
			"profile": map[string]any{
				"givenName":         localPart,
				"familyName":        "User",
				"displayName":       localPart,
				"preferredLanguage": defaultLanguage,
			},
			"email": zitadelCodeDeliveryRequest(email, deliveryMode),
		},
	}
	return request
}

func zitadelHumanUserPasswordRequest(email, displayName, password, defaultLanguage string) map[string]any {
	givenName, familyName := splitDisplayName(displayName)
	return map[string]any{
		"username": email,
		"profile": map[string]any{
			"givenName":         givenName,
			"familyName":        familyName,
			"displayName":       displayName,
			"preferredLanguage": defaultLanguage,
		},
		"email": map[string]any{
			"email":      email,
			"isVerified": true,
		},
		"password": map[string]any{
			"password":       password,
			"changeRequired": false,
		},
	}
}

func splitDisplayName(displayName string) (string, string) {
	fields := strings.Fields(strings.TrimSpace(displayName))
	if len(fields) == 0 {
		return "HaoHao", "User"
	}
	if len(fields) == 1 {
		return fields[0], "User"
	}
	return fields[0], strings.Join(fields[1:], " ")
}

func zitadelCodeDeliveryRequest(email, deliveryMode string) map[string]any {
	request := map[string]any{"email": email}
	if deliveryMode == "return_code" {
		request["returnCode"] = map[string]any{}
	} else {
		request["sendCode"] = map[string]any{}
	}
	return request
}

func (s *ZitadelUserProvisioningService) resolveOrganizationID(ctx context.Context) (string, error) {
	if s.organizationID != "" {
		return s.organizationID, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/management/v1/orgs/me", nil)
	if err != nil {
		return "", fmt.Errorf("%w: build organization request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(req, "")
	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: call zitadel organization: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("%w: zitadel organization returned %d: %s", ErrIdentityProvisioningFailed, resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	var out zitadelOrgMeResponse
	if err := json.Unmarshal(responseBody, &out); err != nil {
		return "", fmt.Errorf("%w: decode organization response: %v", ErrIdentityProvisioningFailed, err)
	}
	if out.Org.ID == "" {
		return "", fmt.Errorf("%w: organization id is empty", ErrIdentityProvisioningFailed)
	}
	return out.Org.ID, nil
}

func (s *ZitadelUserProvisioningService) createInviteCode(ctx context.Context, userID, loginName, organizationID string) (IdentityProvisioningResult, error) {
	body := `{"sendCode":{}}`
	if s.deliveryMode == "return_code" {
		body = `{"returnCode":{}}`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v2/users/"+userID+"/invite_code", strings.NewReader(body))
	if err != nil {
		return IdentityProvisioningResult{}, fmt.Errorf("%w: build invite code request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(req, organizationID)
	resp, err := s.client.Do(req)
	if err != nil {
		return IdentityProvisioningResult{}, fmt.Errorf("%w: call zitadel invite code: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		result := IdentityProvisioningResult{DeliveryMode: s.deliveryMode, UserID: userID}
		if s.deliveryMode == "return_code" {
			var out struct {
				InviteCode string `json:"inviteCode"`
			}
			_ = json.Unmarshal(responseBody, &out)
			result.InviteCode = out.InviteCode
			result.LoginURL = s.inviteLoginURL(userID, loginName, out.InviteCode, organizationID)
		}
		return result, nil
	}
	return IdentityProvisioningResult{}, fmt.Errorf("%w: zitadel invite code returned %d: %s", ErrIdentityProvisioningFailed, resp.StatusCode, strings.TrimSpace(string(responseBody)))
}

func (s *ZitadelUserProvisioningService) inviteLoginURL(userID, loginName, code, organizationID string) string {
	if s == nil || s.deliveryMode != "return_code" || s.baseURL == "" || userID == "" || loginName == "" || code == "" {
		return ""
	}
	values := url.Values{}
	values.Set("userID", userID)
	values.Set("loginname", loginName)
	values.Set("code", code)
	if organizationID != "" {
		values.Set("orgID", organizationID)
	}
	return s.baseURL + "/ui/login/user/invite?" + values.Encode()
}

func (s *ZitadelUserProvisioningService) findHumanUser(ctx context.Context, email, organizationID string) (string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v2/users", strings.NewReader(`{"query":{"offset":0,"limit":100}}`))
	if err != nil {
		return "", false, fmt.Errorf("%w: build user search request: %v", ErrIdentityProvisioningFailed, err)
	}
	s.setHeaders(req, organizationID)
	resp, err := s.client.Do(req)
	if err != nil {
		return "", false, fmt.Errorf("%w: call zitadel user search: %v", ErrIdentityProvisioningFailed, err)
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", false, fmt.Errorf("%w: zitadel user search returned %d: %s", ErrIdentityProvisioningFailed, resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	var out zitadelListUsersResponse
	if err := json.Unmarshal(responseBody, &out); err != nil {
		return "", false, fmt.Errorf("%w: decode user search response: %v", ErrIdentityProvisioningFailed, err)
	}
	for _, user := range out.Result {
		if user.Human == nil {
			continue
		}
		if normalizeEmail(user.Username) == email || normalizeEmail(user.Human.Email.Email) == email || containsNormalized(user.LoginNames, email) {
			return user.UserID, user.Human.PasswordChanged != "", nil
		}
	}
	return "", false, nil
}

func (s *ZitadelUserProvisioningService) setHeaders(req *http.Request, organizationID string) {
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if organizationID != "" {
		req.Header.Set("x-zitadel-orgid", organizationID)
	}
}

func containsNormalized(values []string, target string) bool {
	for _, value := range values {
		if normalizeEmail(value) == target {
			return true
		}
	}
	return false
}

func zitadelConflictMeansAlreadyExists(statusCode int, body []byte) bool {
	if statusCode != http.StatusConflict {
		return false
	}
	lower := strings.ToLower(string(body))
	return strings.Contains(lower, "already") ||
		strings.Contains(lower, "exists") ||
		strings.Contains(lower, "already_exists") ||
		strings.Contains(lower, "user_already_exists") ||
		strings.Contains(lower, "resource_already_exists")
}

func defaultLanguage(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "ja"
	}
	return value
}

func zitadelInviteDeliveryMode(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "return_code", "code", "dev":
		return "return_code"
	default:
		return "email"
	}
}

func httpClientOrDefault(client *http.Client) *http.Client {
	if client != nil {
		return client
	}
	return &http.Client{Timeout: 10 * time.Second}
}
