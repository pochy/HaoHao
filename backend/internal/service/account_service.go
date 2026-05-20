package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	db "example.com/haohao/backend/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidAccountInput        = errors.New("invalid account input")
	ErrAccountOperationDisabled   = errors.New("account operation disabled")
	ErrAccountIdentityUnavailable = errors.New("account identity unavailable")
	ErrPasswordResetTokenInvalid  = errors.New("password reset token invalid")
)

type AccountIdentityManager interface {
	FindHumanUserByEmail(ctx context.Context, email string) (string, bool, error)
	RequestHumanPasswordReset(ctx context.Context, userID string) error
	ResetHumanPassword(ctx context.Context, userID, newPassword string) error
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
	pool                     *pgxpool.Pool
	queries                  *db.Queries
	session                  *SessionService
	outbox                   *OutboxService
	audit                    AuditRecorder
	authMode                 string
	enableLocalPasswordLogin bool
	identity                 AccountIdentityManager
	frontendBaseURL          string
	passwordResetTTL         time.Duration
}

func NewAccountService(queries *db.Queries, session *SessionService, audit AuditRecorder, authMode string, enableLocalPasswordLogin bool, identity AccountIdentityManager) *AccountService {
	return &AccountService{
		queries:                  queries,
		session:                  session,
		audit:                    audit,
		authMode:                 strings.ToLower(strings.TrimSpace(authMode)),
		enableLocalPasswordLogin: enableLocalPasswordLogin,
		identity:                 identity,
		passwordResetTTL:         24 * time.Hour,
	}
}

func (s *AccountService) SetPasswordResetDependencies(pool *pgxpool.Pool, outbox *OutboxService, frontendBaseURL string, ttl time.Duration) {
	if s == nil {
		return
	}
	s.pool = pool
	s.outbox = outbox
	s.frontendBaseURL = strings.TrimRight(strings.TrimSpace(frontendBaseURL), "/")
	if ttl > 0 {
		s.passwordResetTTL = ttl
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
	email = normalizeEmail(email)
	if email == "" {
		return fmt.Errorf("%w: email is required", ErrInvalidAccountInput)
	}
	user, err := s.queries.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load password reset user: %w", err)
	}
	if user.DeactivatedAt.Valid {
		return nil
	}
	channels, err := s.requestPasswordResetForUser(ctx, user.ID, nil, nil, "self_service")
	if errors.Is(err, ErrAccountOperationDisabled) || errors.Is(err, ErrAccountIdentityUnavailable) {
		return nil
	}
	if err != nil {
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
			Metadata: map[string]any{
				"channels": channels,
			},
		})
	}
	return nil
}

func (s *AccountService) CompletePasswordReset(ctx context.Context, token, newPassword string, auditRequest AuditRequest) error {
	if s == nil || s.pool == nil || s.queries == nil {
		return fmt.Errorf("account service is not configured")
	}
	token = strings.TrimSpace(token)
	newPassword = strings.TrimSpace(newPassword)
	if token == "" {
		return fmt.Errorf("%w: token is required", ErrInvalidAccountInput)
	}
	if err := validateAccountPassword(newPassword); err != nil {
		return err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin password reset transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()
	qtx := s.queries.WithTx(tx)

	reset, err := qtx.GetPendingPasswordResetTokenByHash(ctx, passwordResetTokenHash(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPasswordResetTokenInvalid
	}
	if err != nil {
		return fmt.Errorf("load password reset token: %w", err)
	}
	if err := qtx.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{
		ID:    reset.UserID,
		Crypt: newPassword,
	}); err != nil {
		return fmt.Errorf("update reset password: %w", err)
	}
	if s.authMode == "zitadel" && s.identity != nil {
		identities, err := qtx.ListUserIdentitiesByUserID(ctx, reset.UserID)
		if err != nil {
			return fmt.Errorf("load reset identities: %w", err)
		}
		for _, identity := range identities {
			if identity.Provider != "zitadel" || strings.TrimSpace(identity.Subject) == "" {
				continue
			}
			if err := s.identity.ResetHumanPassword(ctx, strings.TrimSpace(identity.Subject), newPassword); err != nil {
				return fmt.Errorf("reset zitadel password: %w", err)
			}
			break
		}
	}
	affectedRows, err := qtx.MarkPasswordResetTokenUsed(ctx, reset.ID)
	if err != nil {
		return fmt.Errorf("mark password reset token used: %w", err)
	}
	if affectedRows == 0 {
		return ErrPasswordResetTokenInvalid
	}
	if s.audit != nil {
		auditCtx := AuditContext{
			ActorType: AuditActorSystem,
			Request:   auditRequest,
		}
		if reset.TenantID.Valid {
			auditCtx.TenantID = &reset.TenantID.Int64
		}
		if err := s.audit.RecordWithQueries(ctx, qtx, AuditEventInput{
			AuditContext: auditCtx,
			Action:       "account.password_reset.complete",
			TargetType:   "account",
			TargetID:     reset.PublicID.String(),
			Metadata: map[string]any{
				"source": reset.Source,
			},
		}); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit password reset transaction: %w", err)
	}
	return nil
}

func (s *AccountService) RequestPasswordResetForTenantAdmin(ctx context.Context, userID int64, tenantID, requestedByUserID int64) ([]string, error) {
	if userID <= 0 || tenantID <= 0 || requestedByUserID <= 0 {
		return nil, fmt.Errorf("%w: user, tenant, and requester are required", ErrInvalidAccountInput)
	}
	return s.requestPasswordResetForUser(ctx, userID, &tenantID, &requestedByUserID, "tenant_admin")
}

func (s *AccountService) requestPasswordResetForUser(ctx context.Context, userID int64, tenantID *int64, requestedByUserID *int64, source string) ([]string, error) {
	channels := []string{}
	if s == nil || s.queries == nil {
		return channels, fmt.Errorf("account service is not configured")
	}

	identities, err := s.queries.ListUserIdentitiesByUserID(ctx, userID)
	if err != nil {
		return channels, fmt.Errorf("list user identities for password reset: %w", err)
	}
	for _, identity := range identities {
		if identity.Provider == "scim" || (identity.ProvisioningSource.Valid && identity.ProvisioningSource.String == "scim") {
			return channels, ErrAccountOperationDisabled
		}
	}
	zitadelSubject := ""
	for _, identity := range identities {
		if identity.Provider != "zitadel" || strings.TrimSpace(identity.Subject) == "" {
			continue
		}
		zitadelSubject = strings.TrimSpace(identity.Subject)
		break
	}
	if s.authMode == "zitadel" {
		if zitadelSubject == "" || s.identity == nil {
			return channels, nil
		}
		if err := s.createLocalPasswordReset(ctx, userID, tenantID, requestedByUserID, source); err != nil {
			return channels, err
		}
		channels = append(channels, "local", "zitadel")
		return channels, nil
	}

	if zitadelSubject != "" && s.identity != nil {
		if err := s.identity.RequestHumanPasswordReset(ctx, zitadelSubject); err != nil {
			return channels, err
		}
		channels = append(channels, "zitadel")
	}

	hasLocalPassword, err := s.queries.UserHasLocalPassword(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return channels, nil
	}
	if err != nil {
		return channels, fmt.Errorf("check local password reset availability: %w", err)
	}
	if hasLocalPassword {
		if err := s.createLocalPasswordReset(ctx, userID, tenantID, requestedByUserID, source); err != nil {
			return channels, err
		}
		channels = append(channels, "local")
	}
	return channels, nil
}

func (s *AccountService) createLocalPasswordReset(ctx context.Context, userID int64, tenantID *int64, requestedByUserID *int64, source string) error {
	if s.outbox == nil || s.frontendBaseURL == "" {
		return ErrAccountIdentityUnavailable
	}
	user, err := s.queries.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("get password reset recipient: %w", err)
	}
	token, err := newPasswordResetToken()
	if err != nil {
		return err
	}
	reset, err := s.queries.CreatePasswordResetToken(ctx, db.CreatePasswordResetTokenParams{
		UserID:            userID,
		TenantID:          pgInt8(tenantID),
		RequestedByUserID: pgInt8(requestedByUserID),
		TokenHash:         passwordResetTokenHash(token),
		Source:            source,
		ExpiresAt:         pgTimestamp(time.Now().Add(s.passwordResetTTL)),
	})
	if err != nil {
		return fmt.Errorf("create local password reset token: %w", err)
	}
	resetURL := s.frontendBaseURL + "/reset-password?token=" + token
	if _, err := s.outbox.Enqueue(ctx, OutboxEventInput{
		TenantID:      tenantID,
		AggregateType: "password_reset",
		AggregateID:   reset.PublicID.String(),
		EventType:     "notification.email_requested",
		Payload: map[string]any{
			"recipientUserId": userID,
			"recipientEmail":  user.Email,
			"subject":         "Password reset",
			"body":            "Use this link to reset your password: " + resetURL,
		},
	}); err != nil {
		return err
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
	if currentPassword == "" {
		return fmt.Errorf("%w: current password is required", ErrInvalidAccountInput)
	}
	if err := validateAccountPassword(newPassword); err != nil {
		return err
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

func newPasswordResetToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate password reset token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func validateAccountPassword(password string) error {
	if len([]rune(password)) < 8 {
		return fmt.Errorf("%w: password must be at least 8 characters", ErrInvalidAccountInput)
	}
	return nil
}

func passwordResetTokenHash(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}
