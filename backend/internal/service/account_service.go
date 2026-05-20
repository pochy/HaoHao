package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	db "example.com/haohao/backend/internal/db"

	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalidAccountInput        = errors.New("invalid account input")
	ErrAccountOperationDisabled   = errors.New("account operation disabled")
	ErrAccountIdentityUnavailable = errors.New("account identity unavailable")
)

type AccountIdentityManager interface {
	FindHumanUserByEmail(ctx context.Context, email string) (string, bool, error)
	RequestHumanPasswordReset(ctx context.Context, userID string) error
	ChangeHumanPassword(ctx context.Context, userID, currentPassword, newPassword string) error
	UpdateHumanProfile(ctx context.Context, userID, displayName string) error
	StartHumanEmailChange(ctx context.Context, userID, newEmail string) error
	VerifyHumanEmail(ctx context.Context, userID, code string) (ExternalIdentity, error)
}

type AccountInfo struct {
	User              User
	AuthMode          string
	Provider          string
	ManagedBy         string
	CanEditProfile    bool
	CanChangeEmail    bool
	CanChangePassword bool
}

type AccountService struct {
	queries                  *db.Queries
	session                  *SessionService
	audit                    AuditRecorder
	authMode                 string
	enableLocalPasswordLogin bool
	identity                 AccountIdentityManager
}

func NewAccountService(queries *db.Queries, session *SessionService, audit AuditRecorder, authMode string, enableLocalPasswordLogin bool, identity AccountIdentityManager) *AccountService {
	return &AccountService{
		queries:                  queries,
		session:                  session,
		audit:                    audit,
		authMode:                 strings.ToLower(strings.TrimSpace(authMode)),
		enableLocalPasswordLogin: enableLocalPasswordLogin,
		identity:                 identity,
	}
}

func (s *AccountService) CurrentAccount(ctx context.Context, sessionID string) (AccountInfo, error) {
	current, err := s.session.CurrentSession(ctx, sessionID)
	if err != nil {
		return AccountInfo{}, err
	}
	info := AccountInfo{
		User:              current.User,
		AuthMode:          s.authMode,
		Provider:          "local",
		ManagedBy:         "local",
		CanEditProfile:    true,
		CanChangeEmail:    false,
		CanChangePassword: s.authMode != "zitadel" && s.enableLocalPasswordLogin,
	}
	identity, err := s.queries.GetPrimaryUserIdentityByUserID(ctx, current.User.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return info, nil
	}
	if err != nil {
		return AccountInfo{}, fmt.Errorf("load account identity: %w", err)
	}
	info.Provider = identity.Provider
	if identity.ProvisioningSource.Valid && strings.TrimSpace(identity.ProvisioningSource.String) != "" {
		info.ManagedBy = strings.TrimSpace(identity.ProvisioningSource.String)
	} else {
		info.ManagedBy = identity.Provider
	}
	if info.ManagedBy == "scim" || identity.Provider == "scim" {
		info.CanEditProfile = false
		info.CanChangeEmail = false
		info.CanChangePassword = false
		return info, nil
	}
	if s.authMode == "zitadel" && identity.Provider == "zitadel" && strings.TrimSpace(identity.Subject) != "" && s.identity != nil {
		info.CanEditProfile = true
		info.CanChangeEmail = true
		info.CanChangePassword = true
	}
	return info, nil
}

func (s *AccountService) RequestPasswordReset(ctx context.Context, email string, auditRequest AuditRequest) error {
	if s.authMode != "zitadel" {
		return ErrAuthModeUnsupported
	}
	if s.identity == nil {
		return ErrAccountIdentityUnavailable
	}
	email = normalizeEmail(email)
	if email == "" {
		return fmt.Errorf("%w: email is required", ErrInvalidAccountInput)
	}
	userID, _, err := s.identity.FindHumanUserByEmail(ctx, email)
	if err != nil {
		return err
	}
	if userID == "" {
		return nil
	}
	if err := s.identity.RequestHumanPasswordReset(ctx, userID); err != nil {
		return err
	}
	if s.audit != nil {
		s.audit.RecordBestEffort(ctx, AuditEventInput{
			AuditContext: AuditContext{
				ActorType: AuditActorSystem,
				Request:   auditRequest,
			},
			Action:     "account.password_reset.request",
			TargetType: "account",
			TargetID:   "password_reset",
		})
	}
	return nil
}

func (s *AccountService) UpdateProfile(ctx context.Context, sessionID, csrfHeader, displayName string, auditRequest AuditRequest) (User, error) {
	current, err := s.session.CurrentSessionWithCSRF(ctx, sessionID, csrfHeader)
	if err != nil {
		return User{}, err
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" || len([]rune(displayName)) > 120 {
		return User{}, fmt.Errorf("%w: display name is required", ErrInvalidAccountInput)
	}
	identity, managed, err := s.zitadelIdentityForUser(ctx, current.User.ID)
	if err != nil {
		return User{}, err
	}
	if managed == "scim" {
		return User{}, ErrAccountOperationDisabled
	}
	if s.authMode == "zitadel" {
		if s.identity == nil || identity.Subject == "" {
			return User{}, ErrAccountIdentityUnavailable
		}
		if err := s.identity.UpdateHumanProfile(ctx, identity.Subject, displayName); err != nil {
			return User{}, err
		}
	}
	updated, err := s.queries.UpdateUserDisplayName(ctx, db.UpdateUserDisplayNameParams{
		ID:          current.User.ID,
		DisplayName: displayName,
	})
	if err != nil {
		return User{}, fmt.Errorf("update account profile: %w", err)
	}
	user := dbUser(updated.ID, updated.PublicID.String(), updated.Email, updated.DisplayName, updated.DeactivatedAt, updated.DefaultTenantID)
	s.auditAccountBestEffort(ctx, user, current.ActiveTenantID, auditRequest, "account.profile.update")
	return user, nil
}

func (s *AccountService) ChangePassword(ctx context.Context, sessionID, csrfHeader, currentPassword, newPassword string, auditRequest AuditRequest) error {
	current, err := s.session.CurrentSessionWithCSRF(ctx, sessionID, csrfHeader)
	if err != nil {
		return err
	}
	currentPassword = strings.TrimSpace(currentPassword)
	newPassword = strings.TrimSpace(newPassword)
	if currentPassword == "" || len([]rune(newPassword)) < 8 {
		return fmt.Errorf("%w: current and new password are required", ErrInvalidAccountInput)
	}
	identity, managed, err := s.zitadelIdentityForUser(ctx, current.User.ID)
	if err != nil {
		return err
	}
	if managed == "scim" {
		return ErrAccountOperationDisabled
	}
	if s.authMode == "zitadel" {
		if s.identity == nil || identity.Subject == "" {
			return ErrAccountIdentityUnavailable
		}
		if err := s.identity.ChangeHumanPassword(ctx, identity.Subject, currentPassword, newPassword); err != nil {
			return err
		}
	} else {
		if !s.enableLocalPasswordLogin {
			return ErrAuthModeUnsupported
		}
		rows, err := s.queries.UpdateUserPasswordWithCurrentPassword(ctx, db.UpdateUserPasswordWithCurrentPasswordParams{
			ID:      current.User.ID,
			Crypt:   currentPassword,
			Crypt_2: newPassword,
		})
		if err != nil {
			return fmt.Errorf("update local account password: %w", err)
		}
		if rows == 0 {
			return ErrInvalidCredentials
		}
	}
	s.auditAccountBestEffort(ctx, current.User, current.ActiveTenantID, auditRequest, "account.password.change")
	return nil
}

func (s *AccountService) StartEmailChange(ctx context.Context, sessionID, csrfHeader, newEmail string, auditRequest AuditRequest) error {
	current, err := s.session.CurrentSessionWithCSRF(ctx, sessionID, csrfHeader)
	if err != nil {
		return err
	}
	if s.authMode != "zitadel" {
		return ErrAuthModeUnsupported
	}
	if s.identity == nil {
		return ErrAccountIdentityUnavailable
	}
	newEmail = normalizeEmail(newEmail)
	if newEmail == "" {
		return fmt.Errorf("%w: email is required", ErrInvalidAccountInput)
	}
	identity, managed, err := s.zitadelIdentityForUser(ctx, current.User.ID)
	if err != nil {
		return err
	}
	if managed == "scim" {
		return ErrAccountOperationDisabled
	}
	if identity.Subject == "" {
		return ErrAccountIdentityUnavailable
	}
	if err := s.identity.StartHumanEmailChange(ctx, identity.Subject, newEmail); err != nil {
		return err
	}
	s.auditAccountBestEffort(ctx, current.User, current.ActiveTenantID, auditRequest, "account.email.change.request")
	return nil
}

func (s *AccountService) VerifyEmailChange(ctx context.Context, sessionID, csrfHeader, code string, auditRequest AuditRequest) (User, error) {
	current, err := s.session.CurrentSessionWithCSRF(ctx, sessionID, csrfHeader)
	if err != nil {
		return User{}, err
	}
	if s.authMode != "zitadel" {
		return User{}, ErrAuthModeUnsupported
	}
	if s.identity == nil {
		return User{}, ErrAccountIdentityUnavailable
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return User{}, fmt.Errorf("%w: verification code is required", ErrInvalidAccountInput)
	}
	identity, managed, err := s.zitadelIdentityForUser(ctx, current.User.ID)
	if err != nil {
		return User{}, err
	}
	if managed == "scim" {
		return User{}, ErrAccountOperationDisabled
	}
	updatedIdentity, err := s.identity.VerifyHumanEmail(ctx, identity.Subject, code)
	if err != nil {
		return User{}, err
	}
	email := normalizeEmail(updatedIdentity.Email)
	if email == "" {
		return User{}, fmt.Errorf("%w: verified email is empty", ErrAccountIdentityUnavailable)
	}
	displayName := current.User.DisplayName
	if strings.TrimSpace(updatedIdentity.DisplayName) != "" {
		displayName = strings.TrimSpace(updatedIdentity.DisplayName)
	}
	updated, err := s.queries.UpdateUserProfile(ctx, db.UpdateUserProfileParams{
		ID:          current.User.ID,
		Email:       email,
		DisplayName: displayName,
	})
	if err != nil {
		return User{}, fmt.Errorf("update verified account email: %w", err)
	}
	if err := s.queries.UpdateUserIdentityProfile(ctx, db.UpdateUserIdentityProfileParams{
		Provider:      "zitadel",
		Subject:       identity.Subject,
		Email:         email,
		EmailVerified: true,
	}); err != nil {
		return User{}, fmt.Errorf("update account identity email: %w", err)
	}
	user := dbUser(updated.ID, updated.PublicID.String(), updated.Email, updated.DisplayName, updated.DeactivatedAt, updated.DefaultTenantID)
	s.auditAccountBestEffort(ctx, user, current.ActiveTenantID, auditRequest, "account.email.change.verify")
	return user, nil
}

func (s *AccountService) zitadelIdentityForUser(ctx context.Context, userID int64) (db.GetUserIdentityByUserIDProviderRow, string, error) {
	identity, err := s.queries.GetUserIdentityByUserIDProvider(ctx, db.GetUserIdentityByUserIDProviderParams{
		UserID:   userID,
		Provider: "zitadel",
	})
	if errors.Is(err, pgx.ErrNoRows) {
		if s.authMode == "zitadel" {
			return db.GetUserIdentityByUserIDProviderRow{}, "", ErrAccountIdentityUnavailable
		}
		return db.GetUserIdentityByUserIDProviderRow{}, "local", nil
	}
	if err != nil {
		return db.GetUserIdentityByUserIDProviderRow{}, "", fmt.Errorf("load zitadel identity: %w", err)
	}
	managed := identity.Provider
	if identity.ProvisioningSource.Valid && strings.TrimSpace(identity.ProvisioningSource.String) != "" {
		managed = strings.TrimSpace(identity.ProvisioningSource.String)
	}
	return identity, managed, nil
}

func (s *AccountService) auditAccountBestEffort(ctx context.Context, user User, tenantID *int64, request AuditRequest, action string) {
	if s.audit == nil {
		return
	}
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: UserAuditContext(user.ID, tenantID, request),
		Action:       action,
		TargetType:   "account",
		TargetID:     user.PublicID,
	})
}
