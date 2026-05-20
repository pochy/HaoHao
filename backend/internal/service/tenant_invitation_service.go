package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"sort"
	"strings"
	"time"

	db "example.com/haohao/backend/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidTenantInvitation       = errors.New("invalid tenant invitation")
	ErrTenantInvitationNotFound      = errors.New("tenant invitation not found")
	ErrTenantInvitationEmailMismatch = errors.New("tenant invitation email mismatch")
	ErrTenantInvitationNotPending    = errors.New("tenant invitation is not pending")
	ErrTenantInvitationAccountExists = errors.New("tenant invitation account already exists")
)

type TenantInvitation struct {
	ID                        int64
	PublicID                  string
	TenantID                  int64
	TenantSlug                string
	TenantDisplayName         string
	InviteeEmailNormalized    string
	RoleCodes                 []string
	Status                    string
	Token                     string
	AcceptURL                 string
	IdentitySetupDeliveryMode string
	IdentitySetupUserID       string
	IdentitySetupInviteCode   string
	IdentitySetupLoginURL     string
	IdentitySetupEmailCode    string
	IdentityStatus            string
	ExpiresAt                 time.Time
	CreatedAt                 time.Time
	UpdatedAt                 time.Time
}

type TenantInvitationInput struct {
	TenantID  int64
	ActorID   int64
	Email     string
	RoleCodes []string
}

type TenantInvitationRegistrationInput struct {
	Token       string
	Password    string
	DisplayName string
}

type TenantInvitationRegistrationResult struct {
	Invitation TenantInvitation
	User       User
}

type TenantInvitationService struct {
	pool            *pgxpool.Pool
	queries         *db.Queries
	outbox          *OutboxService
	audit           AuditRecorder
	ttl             time.Duration
	frontendBaseURL string
	realtime        RealtimePublisher
	provisioner     TenantInvitationIdentityProvisioner
	emailSender     EmailSender
}

func NewTenantInvitationService(pool *pgxpool.Pool, queries *db.Queries, outbox *OutboxService, audit AuditRecorder, ttl time.Duration, frontendBaseURL string) *TenantInvitationService {
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	return &TenantInvitationService{
		pool:            pool,
		queries:         queries,
		outbox:          outbox,
		audit:           audit,
		ttl:             ttl,
		frontendBaseURL: strings.TrimRight(frontendBaseURL, "/"),
	}
}

func (s *TenantInvitationService) SetRealtimeService(realtime RealtimePublisher) {
	if s != nil {
		s.realtime = realtime
	}
}

func (s *TenantInvitationService) SetIdentityProvisioner(provisioner TenantInvitationIdentityProvisioner) {
	if s != nil {
		s.provisioner = provisioner
	}
}

func (s *TenantInvitationService) SetEmailSender(sender EmailSender) {
	if s != nil {
		s.emailSender = sender
	}
}

func (s *TenantInvitationService) Create(ctx context.Context, input TenantInvitationInput, auditCtx AuditContext) (TenantInvitation, error) {
	if s == nil || s.pool == nil || s.queries == nil {
		return TenantInvitation{}, fmt.Errorf("tenant invitation service is not configured")
	}
	normalized, err := normalizeTenantInvitationInput(input)
	if err != nil {
		return TenantInvitation{}, err
	}
	token, err := newInvitationToken()
	if err != nil {
		return TenantInvitation{}, err
	}
	rolePayload, err := json.Marshal(normalized.RoleCodes)
	if err != nil {
		return TenantInvitation{}, fmt.Errorf("encode invitation roles: %w", err)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return TenantInvitation{}, fmt.Errorf("begin tenant invitation transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()
	qtx := s.queries.WithTx(tx)

	row, err := qtx.CreateTenantInvitation(ctx, db.CreateTenantInvitationParams{
		TenantID:               normalized.TenantID,
		InvitedByUserID:        pgtype.Int8{Int64: normalized.ActorID, Valid: normalized.ActorID > 0},
		InviteeEmailNormalized: normalized.Email,
		RoleCodes:              rolePayload,
		TokenHash:              invitationTokenHash(token),
		ExpiresAt:              pgTimestamp(time.Now().Add(s.ttl)),
	})
	if err != nil {
		return TenantInvitation{}, fmt.Errorf("create tenant invitation: %w", err)
	}
	var directNotification *db.Notification
	var directNotificationRecipientID int64
	if s.outbox != nil {
		if _, err := s.outbox.EnqueueWithQueries(ctx, qtx, OutboxEventInput{
			TenantID:      &normalized.TenantID,
			AggregateType: "tenant_invitation",
			AggregateID:   row.PublicID.String(),
			EventType:     "tenant_invitation.created",
			Payload: map[string]any{
				"invitationId": row.ID,
				"tenantId":     row.TenantID,
				"token":        token,
			},
		}); err != nil {
			return TenantInvitation{}, err
		}
	}
	if invitee, err := qtx.GetUserByEmail(ctx, normalized.Email); err == nil && !invitee.DeactivatedAt.Valid {
		metadata, _ := json.Marshal(map[string]any{
			"tenantId":     row.TenantID,
			"invitationId": row.PublicID.String(),
		})
		notification, err := qtx.CreateNotification(ctx, db.CreateNotificationParams{
			TenantID:        pgtype.Int8{Int64: row.TenantID, Valid: true},
			RecipientUserID: invitee.ID,
			Channel:         "in_app",
			Template:        "tenant_invitation",
			Subject:         "Tenant invitation",
			Body:            "You have a new tenant invitation.",
			Metadata:        metadata,
		})
		if err != nil {
			return TenantInvitation{}, fmt.Errorf("create invitation notification: %w", err)
		}
		directNotification = &notification
		directNotificationRecipientID = invitee.ID
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return TenantInvitation{}, fmt.Errorf("lookup invitee user: %w", err)
	}
	if s.audit != nil {
		if err := s.audit.RecordWithQueries(ctx, qtx, AuditEventInput{
			AuditContext: auditCtx,
			Action:       "tenant_invitation.create",
			TargetType:   "tenant_invitation",
			TargetID:     row.PublicID.String(),
			Metadata: map[string]any{
				"roleCodes": rowRoleCodes(row),
			},
		}); err != nil {
			return TenantInvitation{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return TenantInvitation{}, fmt.Errorf("commit tenant invitation transaction: %w", err)
	}
	item := tenantInvitationFromDB(row)
	item.Token = token
	item.AcceptURL = s.acceptURL(token)
	item.IdentityStatus = TenantInvitationIdentityStatusNeedsRegistration
	if directNotification != nil && s.realtime != nil {
		notification := notificationFromDB(*directNotification)
		_, _ = s.realtime.Publish(ctx, RealtimeEventInput{
			TenantID:         notification.TenantID,
			RecipientUserID:  directNotificationRecipientID,
			EventType:        "notification.created",
			ResourceType:     "notification",
			ResourcePublicID: notification.PublicID,
			Payload: map[string]any{
				"notification": notificationPayload(notification),
			},
		})
	}
	return item, nil
}

func (s *TenantInvitationService) List(ctx context.Context, tenantID int64, limit int) ([]TenantInvitation, error) {
	if s == nil || s.queries == nil {
		return nil, fmt.Errorf("tenant invitation service is not configured")
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.queries.ListTenantInvitations(ctx, db.ListTenantInvitationsParams{
		TenantID: tenantID,
		Limit:    int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list tenant invitations: %w", err)
	}
	items := make([]TenantInvitation, 0, len(rows))
	for _, row := range rows {
		items = append(items, tenantInvitationFromDB(row))
	}
	return items, nil
}

func (s *TenantInvitationService) ProvisionIdentityForInvitation(ctx context.Context, tenantID int64, publicID string) (TenantInvitation, error) {
	if s == nil || s.queries == nil {
		return TenantInvitation{}, fmt.Errorf("tenant invitation service is not configured")
	}
	parsed, err := uuid.Parse(strings.TrimSpace(publicID))
	if err != nil {
		return TenantInvitation{}, ErrTenantInvitationNotFound
	}
	row, err := s.queries.GetTenantInvitationByPublicIDForTenant(ctx, db.GetTenantInvitationByPublicIDForTenantParams{
		TenantID: tenantID,
		PublicID: parsed,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return TenantInvitation{}, ErrTenantInvitationNotFound
	}
	if err != nil {
		return TenantInvitation{}, fmt.Errorf("get tenant invitation: %w", err)
	}
	if row.Status != "pending" || !row.ExpiresAt.Valid || !row.ExpiresAt.Time.After(time.Now()) {
		return TenantInvitation{}, ErrTenantInvitationNotPending
	}
	identityResult, err := s.ensureInviteeIdentity(ctx, row.InviteeEmailNormalized)
	if err != nil {
		return TenantInvitation{}, err
	}
	token, err := newInvitationToken()
	if err != nil {
		return TenantInvitation{}, err
	}
	renewed, err := s.queries.RenewTenantInvitationToken(ctx, db.RenewTenantInvitationTokenParams{
		TenantID:  tenantID,
		PublicID:  parsed,
		TokenHash: invitationTokenHash(token),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return TenantInvitation{}, ErrTenantInvitationNotPending
	}
	if err != nil {
		return TenantInvitation{}, fmt.Errorf("renew tenant invitation token: %w", err)
	}
	item := tenantInvitationFromDB(renewed)
	item.Token = token
	item.AcceptURL = s.acceptURL(token)
	applyIdentityProvisioningResult(&item, identityResult)
	return item, nil
}

func (s *TenantInvitationService) SetupIdentityForInvitation(ctx context.Context, publicID, token string) (TenantInvitation, error) {
	if s == nil || s.queries == nil {
		return TenantInvitation{}, fmt.Errorf("tenant invitation service is not configured")
	}
	parsed, err := uuid.Parse(strings.TrimSpace(publicID))
	if err != nil {
		return TenantInvitation{}, ErrTenantInvitationNotFound
	}
	if strings.TrimSpace(token) == "" {
		return TenantInvitation{}, ErrTenantInvitationNotFound
	}
	row, err := s.queries.GetPendingTenantInvitationByPublicIDAndTokenHash(ctx, db.GetPendingTenantInvitationByPublicIDAndTokenHashParams{
		PublicID:  parsed,
		TokenHash: invitationTokenHash(token),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return TenantInvitation{}, ErrTenantInvitationNotFound
	}
	if err != nil {
		return TenantInvitation{}, fmt.Errorf("get pending tenant invitation: %w", err)
	}
	identityResult, err := s.ensureInviteeIdentity(ctx, row.InviteeEmailNormalized)
	if err != nil {
		return TenantInvitation{}, err
	}
	item := tenantInvitationFromDB(row)
	item.AcceptURL = s.acceptURL(token)
	applyIdentityProvisioningResult(&item, identityResult)
	return item, nil
}

func (s *TenantInvitationService) Resolve(ctx context.Context, token string) (TenantInvitation, error) {
	if s == nil || s.queries == nil {
		return TenantInvitation{}, fmt.Errorf("tenant invitation service is not configured")
	}
	row, err := s.queries.ResolveTenantInvitationByTokenHash(ctx, invitationTokenHash(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return TenantInvitation{}, ErrTenantInvitationNotFound
	}
	if err != nil {
		return TenantInvitation{}, fmt.Errorf("resolve tenant invitation: %w", err)
	}
	item := tenantInvitationFromResolveRow(row)
	item.IdentityStatus = TenantInvitationIdentityStatusNeedsRegistration
	if item.Status != "pending" {
		item.IdentityStatus = TenantInvitationIdentityStatusAccepted
		return item, nil
	}
	if !item.ExpiresAt.After(time.Now()) {
		item.IdentityStatus = TenantInvitationIdentityStatusAccepted
		return item, nil
	}
	user, err := s.queries.GetUserByEmail(ctx, item.InviteeEmailNormalized)
	if err == nil && !user.DeactivatedAt.Valid {
		item.IdentityStatus = TenantInvitationIdentityStatusNeedsSignIn
		return item, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return TenantInvitation{}, fmt.Errorf("lookup invitee user: %w", err)
	}
	return item, nil
}

func (s *TenantInvitationService) Revoke(ctx context.Context, tenantID int64, publicID string, auditCtx AuditContext) error {
	if s == nil || s.pool == nil || s.queries == nil {
		return fmt.Errorf("tenant invitation service is not configured")
	}
	parsed, err := uuid.Parse(strings.TrimSpace(publicID))
	if err != nil {
		return ErrTenantInvitationNotFound
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin revoke invitation transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()
	qtx := s.queries.WithTx(tx)
	row, err := qtx.RevokeTenantInvitation(ctx, db.RevokeTenantInvitationParams{
		PublicID: parsed,
		TenantID: tenantID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTenantInvitationNotFound
	}
	if err != nil {
		return fmt.Errorf("revoke tenant invitation: %w", err)
	}
	if s.audit != nil {
		if err := s.audit.RecordWithQueries(ctx, qtx, AuditEventInput{
			AuditContext: auditCtx,
			Action:       "tenant_invitation.revoke",
			TargetType:   "tenant_invitation",
			TargetID:     row.PublicID.String(),
		}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *TenantInvitationService) Accept(ctx context.Context, user User, token string, auditCtx AuditContext) (TenantInvitation, error) {
	if s == nil || s.pool == nil || s.queries == nil {
		return TenantInvitation{}, fmt.Errorf("tenant invitation service is not configured")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return TenantInvitation{}, fmt.Errorf("begin accept invitation transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()
	qtx := s.queries.WithTx(tx)
	row, err := qtx.GetPendingTenantInvitationByTokenHash(ctx, invitationTokenHash(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return TenantInvitation{}, ErrTenantInvitationNotFound
	}
	if err != nil {
		return TenantInvitation{}, fmt.Errorf("get pending invitation: %w", err)
	}
	if normalizeEmail(user.Email) != row.InviteeEmailNormalized {
		return TenantInvitation{}, ErrTenantInvitationEmailMismatch
	}

	accepted, roleCodes, err := s.acceptInvitationWithQueries(ctx, qtx, row, user.ID, user.DefaultTenantID)
	if err != nil {
		return TenantInvitation{}, err
	}
	if s.audit != nil {
		if err := s.audit.RecordWithQueries(ctx, qtx, AuditEventInput{
			AuditContext: auditCtx,
			Action:       "tenant_invitation.accept",
			TargetType:   "tenant_invitation",
			TargetID:     accepted.PublicID.String(),
			Metadata: map[string]any{
				"roleCodes": roleCodes,
			},
		}); err != nil {
			return TenantInvitation{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return TenantInvitation{}, fmt.Errorf("commit accept invitation transaction: %w", err)
	}
	return tenantInvitationFromDB(accepted), nil
}

const (
	TenantInvitationIdentityStatusNeedsRegistration = "needs_registration"
	TenantInvitationIdentityStatusNeedsSignIn       = "needs_sign_in"
	TenantInvitationIdentityStatusAccepted          = "accepted"
)

func (s *TenantInvitationService) Register(ctx context.Context, input TenantInvitationRegistrationInput, auditReq AuditRequest) (TenantInvitationRegistrationResult, error) {
	if s == nil || s.pool == nil || s.queries == nil {
		return TenantInvitationRegistrationResult{}, fmt.Errorf("tenant invitation service is not configured")
	}
	if s.provisioner == nil {
		return TenantInvitationRegistrationResult{}, ErrIdentityProvisioningUnavailable
	}
	token := strings.TrimSpace(input.Token)
	password := strings.TrimSpace(input.Password)
	if token == "" {
		return TenantInvitationRegistrationResult{}, ErrTenantInvitationNotFound
	}
	if len(password) < 8 {
		return TenantInvitationRegistrationResult{}, fmt.Errorf("%w: password must be at least 8 characters", ErrInvalidTenantInvitation)
	}

	row, err := s.queries.GetPendingTenantInvitationByTokenHash(ctx, invitationTokenHash(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return TenantInvitationRegistrationResult{}, ErrTenantInvitationNotFound
	}
	if err != nil {
		return TenantInvitationRegistrationResult{}, fmt.Errorf("get pending invitation: %w", err)
	}

	email := row.InviteeEmailNormalized
	displayName := strings.TrimSpace(input.DisplayName)
	if displayName == "" {
		displayName = fallbackDisplayName(email, "")
	}
	if existing, err := s.queries.GetUserByEmail(ctx, email); err == nil {
		if existing.DeactivatedAt.Valid {
			return TenantInvitationRegistrationResult{}, ErrUnauthorized
		}
		return TenantInvitationRegistrationResult{}, ErrTenantInvitationAccountExists
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return TenantInvitationRegistrationResult{}, fmt.Errorf("lookup invitee user: %w", err)
	}

	identity, err := s.provisioner.CreateHumanUserWithPassword(ctx, IdentityRegistrationInput{
		Email:       email,
		DisplayName: displayName,
		Password:    password,
	})
	if err != nil {
		return TenantInvitationRegistrationResult{}, err
	}
	if identity.AlreadyExist {
		return TenantInvitationRegistrationResult{}, ErrTenantInvitationAccountExists
	}
	if identity.UserID == "" {
		return TenantInvitationRegistrationResult{}, fmt.Errorf("%w: identity user id is required", ErrIdentityProvisioningFailed)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return TenantInvitationRegistrationResult{}, fmt.Errorf("begin invitation registration transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()
	qtx := s.queries.WithTx(tx)

	created, err := qtx.CreateOIDCUser(ctx, db.CreateOIDCUserParams{
		Email:       email,
		DisplayName: displayName,
	})
	if err != nil {
		return TenantInvitationRegistrationResult{}, fmt.Errorf("create invited user: %w", err)
	}
	user := dbUser(created.ID, created.PublicID.String(), created.Email, created.DisplayName, created.DeactivatedAt, created.DefaultTenantID)

	if err := qtx.CreateUserIdentity(ctx, db.CreateUserIdentityParams{
		UserID:        user.ID,
		Provider:      "zitadel",
		Subject:       identity.UserID,
		Email:         email,
		EmailVerified: true,
	}); err != nil {
		return TenantInvitationRegistrationResult{}, fmt.Errorf("link invited identity: %w", err)
	}

	accepted, roleCodes, err := s.acceptInvitationWithQueries(ctx, qtx, row, user.ID, user.DefaultTenantID)
	if err != nil {
		return TenantInvitationRegistrationResult{}, err
	}
	if s.audit != nil {
		if err := s.audit.RecordWithQueries(ctx, qtx, AuditEventInput{
			AuditContext: UserAuditContext(user.ID, &row.TenantID, auditReq),
			Action:       "tenant_invitation.register_accept",
			TargetType:   "tenant_invitation",
			TargetID:     accepted.PublicID.String(),
			Metadata: map[string]any{
				"roleCodes": roleCodes,
			},
		}); err != nil {
			return TenantInvitationRegistrationResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return TenantInvitationRegistrationResult{}, fmt.Errorf("commit invitation registration transaction: %w", err)
	}

	invitation := tenantInvitationFromDB(accepted)
	invitation.IdentityStatus = TenantInvitationIdentityStatusAccepted
	user.DefaultTenantID = &row.TenantID
	return TenantInvitationRegistrationResult{Invitation: invitation, User: user}, nil
}

func (s *TenantInvitationService) acceptInvitationWithQueries(ctx context.Context, qtx *db.Queries, row db.TenantInvitation, userID int64, defaultTenantID *int64) (db.TenantInvitation, []string, error) {
	roleCodes := rowRoleCodes(row)
	roles, err := qtx.GetRolesByCode(ctx, roleCodes)
	if err != nil {
		return db.TenantInvitation{}, nil, fmt.Errorf("load invitation roles: %w", err)
	}
	roleIDByCode := make(map[string]int64, len(roles))
	for _, role := range roles {
		roleIDByCode[role.Code] = role.ID
	}
	for _, roleCode := range roleCodes {
		roleID, ok := roleIDByCode[roleCode]
		if !ok {
			return db.TenantInvitation{}, nil, fmt.Errorf("%w: unsupported role", ErrInvalidTenantInvitation)
		}
		if err := qtx.UpsertTenantMembership(ctx, db.UpsertTenantMembershipParams{
			UserID:   userID,
			TenantID: row.TenantID,
			RoleID:   roleID,
			Source:   "local_override",
		}); err != nil {
			return db.TenantInvitation{}, nil, fmt.Errorf("upsert invitation membership: %w", err)
		}
	}
	accepted, err := qtx.AcceptTenantInvitation(ctx, db.AcceptTenantInvitationParams{
		ID:               row.ID,
		AcceptedByUserID: pgtype.Int8{Int64: userID, Valid: true},
	})
	if err != nil {
		return db.TenantInvitation{}, nil, fmt.Errorf("accept invitation: %w", err)
	}
	if defaultTenantID == nil {
		if _, err := qtx.SetUserDefaultTenant(ctx, db.SetUserDefaultTenantParams{
			ID:              userID,
			DefaultTenantID: pgtype.Int8{Int64: row.TenantID, Valid: true},
		}); err != nil {
			return db.TenantInvitation{}, nil, fmt.Errorf("set default tenant after invitation: %w", err)
		}
	}
	return accepted, roleCodes, nil
}

func (s *TenantInvitationService) HandleInvitationCreated(ctx context.Context, invitationID int64, token string) error {
	if s == nil || s.queries == nil || s.emailSender == nil || strings.TrimSpace(token) == "" {
		return nil
	}
	row, err := s.queries.GetTenantInvitationByID(ctx, invitationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get tenant invitation for email: %w", err)
	}
	if row.Status != "pending" || !row.ExpiresAt.Valid || !row.ExpiresAt.Time.After(time.Now()) {
		return nil
	}
	token = strings.TrimSpace(token)
	if row.TokenHash != invitationTokenHash(token) {
		return nil
	}
	acceptURL := s.acceptURL(token)
	if acceptURL == "" {
		return nil
	}
	subject, body := tenantInvitationEmailContent(acceptURL, row.ExpiresAt.Time)
	return s.emailSender.SendEmail(ctx, EmailMessage{
		ToEmail: row.InviteeEmailNormalized,
		Subject: subject,
		Body:    body,
	})
}

func tenantInvitationEmailContent(acceptURL string, expiresAt time.Time) (string, string) {
	subject := "HaoHao tenant invitation"
	body := strings.Join([]string{
		"You have been invited to HaoHao.",
		"",
		"Open this invitation URL to join the tenant:",
		"",
		acceptURL,
		"",
		"This invitation expires at " + expiresAt.UTC().Format(time.RFC3339) + ".",
	}, "\n")
	return subject, body
}

func (s *TenantInvitationService) ensureInviteeIdentity(ctx context.Context, email string) (IdentityProvisioningResult, error) {
	if s.provisioner == nil {
		return IdentityProvisioningResult{}, nil
	}
	return s.provisioner.EnsureHumanUser(ctx, email)
}

func applyIdentityProvisioningResult(item *TenantInvitation, result IdentityProvisioningResult) {
	if item == nil {
		return
	}
	item.IdentitySetupDeliveryMode = result.DeliveryMode
	item.IdentitySetupUserID = result.UserID
	item.IdentitySetupInviteCode = result.InviteCode
	item.IdentitySetupLoginURL = result.LoginURL
	item.IdentitySetupEmailCode = result.EmailVerificationCode
}

func normalizeTenantInvitationInput(input TenantInvitationInput) (TenantInvitationInput, error) {
	input.Email = normalizeEmail(input.Email)
	if input.TenantID <= 0 || input.ActorID <= 0 || input.Email == "" {
		return TenantInvitationInput{}, fmt.Errorf("%w: tenant, actor, and email are required", ErrInvalidTenantInvitation)
	}
	if _, err := mail.ParseAddress(input.Email); err != nil {
		return TenantInvitationInput{}, fmt.Errorf("%w: invalid email", ErrInvalidTenantInvitation)
	}
	if len(input.RoleCodes) == 0 {
		input.RoleCodes = []string{"todo_user"}
	}
	set := make(map[string]struct{}, len(input.RoleCodes))
	for _, roleCode := range input.RoleCodes {
		normalized := strings.ToLower(strings.TrimSpace(roleCode))
		if !IsSupportedTenantRole(normalized) {
			return TenantInvitationInput{}, fmt.Errorf("%w: unsupported role", ErrInvalidTenantInvitation)
		}
		set[normalized] = struct{}{}
	}
	input.RoleCodes = input.RoleCodes[:0]
	for roleCode := range set {
		input.RoleCodes = append(input.RoleCodes, roleCode)
	}
	sort.Strings(input.RoleCodes)
	return input, nil
}

func normalizeEmail(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func newInvitationToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate invitation token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func invitationTokenHash(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

func rowRoleCodes(row db.TenantInvitation) []string {
	var roles []string
	if len(row.RoleCodes) > 0 {
		_ = json.Unmarshal(row.RoleCodes, &roles)
	}
	sort.Strings(roles)
	return roles
}

func tenantInvitationFromDB(row db.TenantInvitation) TenantInvitation {
	return TenantInvitation{
		ID:                     row.ID,
		PublicID:               row.PublicID.String(),
		TenantID:               row.TenantID,
		InviteeEmailNormalized: row.InviteeEmailNormalized,
		RoleCodes:              rowRoleCodes(row),
		Status:                 row.Status,
		ExpiresAt:              row.ExpiresAt.Time,
		CreatedAt:              row.CreatedAt.Time,
		UpdatedAt:              row.UpdatedAt.Time,
	}
}

func tenantInvitationFromResolveRow(row db.ResolveTenantInvitationByTokenHashRow) TenantInvitation {
	return TenantInvitation{
		ID:                     row.ID,
		PublicID:               row.PublicID.String(),
		TenantID:               row.TenantID,
		TenantSlug:             row.TenantSlug,
		TenantDisplayName:      row.TenantDisplayName,
		InviteeEmailNormalized: row.InviteeEmailNormalized,
		RoleCodes:              rowRoleCodesFromJSON(row.RoleCodes),
		Status:                 row.Status,
		ExpiresAt:              row.ExpiresAt.Time,
		CreatedAt:              row.CreatedAt.Time,
		UpdatedAt:              row.UpdatedAt.Time,
	}
}

func rowRoleCodesFromJSON(payload []byte) []string {
	var roles []string
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &roles)
	}
	sort.Strings(roles)
	return roles
}

func (s *TenantInvitationService) acceptURL(token string) string {
	if s.frontendBaseURL == "" {
		return ""
	}
	values := url.Values{}
	values.Set("token", token)
	return s.frontendBaseURL + "/invitations/accept?" + values.Encode()
}
