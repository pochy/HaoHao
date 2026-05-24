package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	db "example.com/haohao/backend/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	ExternalIdentityProviderZitadel = "zitadel"

	TenantIdentityMappingStatusActive  = "active"
	TenantIdentityMappingStatusRevoked = "revoked"
)

var (
	ErrExternalIdentityInvalidInput = errors.New("invalid external identity input")
	ErrExternalIdentityDuplicate    = errors.New("external identity mapping already exists")
	ErrExternalIdentityNotFound     = errors.New("external identity mapping not found")
)

type TenantIdentityMapping struct {
	ID                int64
	PublicID          string
	Provider          string
	TenantID          int64
	TenantSlug        string
	TenantDisplayName string
	ExternalOrgID     string
	ExternalOrgDomain string
	Status            string
	LastSyncedAt      *time.Time
	SyncError         string
	CreatedByUserID   *int64
	RevokedByUserID   *int64
	RevokedAt         *time.Time
	CreatedAt         pgtype.Timestamptz
	UpdatedAt         pgtype.Timestamptz
}

type TenantIdentityMappingInput struct {
	TenantSlug        string
	ExternalOrgID     string
	ExternalOrgDomain string
}

type ZitadelGroupImportInput struct {
	ExternalGroupID string
	Name            string
	DisplayName     string
	Description     string
}

type ExternalRoleMapping struct {
	ID                int64
	PublicID          string
	Provider          string
	ExternalProjectID string
	ExternalRoleKey   string
	TargetScope       string
	TargetRoleCode    string
	Status            string
	LastSyncedAt      *time.Time
	SyncError         string
	CreatedByUserID   *int64
	RevokedByUserID   *int64
	RevokedAt         *time.Time
	CreatedAt         pgtype.Timestamptz
	UpdatedAt         pgtype.Timestamptz
}

type ExternalRoleMappingInput struct {
	ExternalProjectID string
	ExternalRoleKey   string
	TargetScope       string
	TargetRoleCode    string
}

type SuperadminBootstrapConfig struct {
	UserIDs  []string
	GroupIDs []string
}

type SuperadminBootstrapResult struct {
	ConfiguredUserIDs  []string
	ConfiguredGroupIDs []string
	GrantedUserCount   int
	ImportedGroupCount int
	MissingSuperadmin  bool
}

type ExternalIdentityService struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	audit   AuditRecorder
}

func NewExternalIdentityService(pool *pgxpool.Pool, queries *db.Queries, audit AuditRecorder) *ExternalIdentityService {
	return &ExternalIdentityService{pool: pool, queries: queries, audit: audit}
}

func (s *ExternalIdentityService) ListZitadelTenantMappings(ctx context.Context, includeRevoked bool, limit int32) ([]TenantIdentityMapping, error) {
	if err := s.ensureConfigured(false); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.queries.ListTenantIdentityMappings(ctx, db.ListTenantIdentityMappingsParams{
		Provider:       ExternalIdentityProviderZitadel,
		IncludeRevoked: includeRevoked,
		LimitCount:     limit,
	})
	if err != nil {
		return nil, fmt.Errorf("list zitadel tenant mappings: %w", err)
	}
	items := make([]TenantIdentityMapping, 0, len(rows))
	for _, row := range rows {
		items = append(items, tenantIdentityMappingFromListRow(row))
	}
	return items, nil
}

func (s *ExternalIdentityService) CreateZitadelTenantMapping(ctx context.Context, actorUserID int64, input TenantIdentityMappingInput, auditCtx AuditContext) (TenantIdentityMapping, error) {
	if err := s.ensureConfigured(true); err != nil {
		return TenantIdentityMapping{}, err
	}
	normalized, err := normalizeTenantIdentityMappingInput(input)
	if err != nil {
		return TenantIdentityMapping{}, err
	}
	tenant, err := s.queries.GetTenantBySlug(ctx, normalized.TenantSlug)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !tenant.Active) {
		return TenantIdentityMapping{}, ErrExternalIdentityNotFound
	}
	if err != nil {
		return TenantIdentityMapping{}, fmt.Errorf("get tenant by slug: %w", err)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return TenantIdentityMapping{}, fmt.Errorf("begin external identity mapping transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()
	qtx := s.queries.WithTx(tx)

	row, err := qtx.CreateTenantIdentityMapping(ctx, db.CreateTenantIdentityMappingParams{
		Provider:          ExternalIdentityProviderZitadel,
		TenantID:          tenant.ID,
		ExternalOrgID:     normalized.ExternalOrgID,
		ExternalOrgDomain: normalized.ExternalOrgDomain,
		CreatedByUserID:   pgtype.Int8{Int64: actorUserID, Valid: true},
	})
	if isUniqueViolation(err) {
		return TenantIdentityMapping{}, ErrExternalIdentityDuplicate
	}
	if err != nil {
		return TenantIdentityMapping{}, fmt.Errorf("create tenant identity mapping: %w", err)
	}

	mapping := tenantIdentityMappingFromDB(row, tenant.Slug, tenant.DisplayName)
	auditCtx.TenantID = &tenant.ID
	if err := s.audit.RecordWithQueries(ctx, qtx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "external_identity.tenant_mapping.create",
		TargetType:   "tenant_identity_mapping",
		TargetID:     mapping.PublicID,
		Metadata: map[string]any{
			"provider":            mapping.Provider,
			"tenant_slug":         tenant.Slug,
			"external_org_id":     mapping.ExternalOrgID,
			"external_org_domain": mapping.ExternalOrgDomain,
		},
	}); err != nil {
		return TenantIdentityMapping{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return TenantIdentityMapping{}, fmt.Errorf("commit external identity mapping transaction: %w", err)
	}
	return mapping, nil
}

func (s *ExternalIdentityService) RevokeZitadelTenantMapping(ctx context.Context, actorUserID int64, mappingPublicID string, auditCtx AuditContext) error {
	if err := s.ensureConfigured(true); err != nil {
		return err
	}
	parsed, err := uuid.Parse(strings.TrimSpace(mappingPublicID))
	if err != nil {
		return fmt.Errorf("%w: invalid mapping public id", ErrExternalIdentityInvalidInput)
	}
	row, err := s.queries.RevokeTenantIdentityMapping(ctx, db.RevokeTenantIdentityMappingParams{
		PublicID:        parsed,
		Provider:        ExternalIdentityProviderZitadel,
		RevokedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrExternalIdentityNotFound
	}
	if err != nil {
		return fmt.Errorf("revoke tenant identity mapping: %w", err)
	}
	mapping := tenantIdentityMappingFromDB(row, "", "")
	auditCtx.TenantID = &mapping.TenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "external_identity.tenant_mapping.revoke",
		TargetType:   "tenant_identity_mapping",
		TargetID:     mapping.PublicID,
		Metadata: map[string]any{
			"provider":        mapping.Provider,
			"external_org_id": mapping.ExternalOrgID,
		},
	})
	return nil
}

func (s *ExternalIdentityService) ImportZitadelGroup(ctx context.Context, actorUserID int64, input ZitadelGroupImportInput, auditCtx AuditContext) (IAMGroup, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroup{}, err
	}
	normalized, err := normalizeZitadelGroupImportInput(input)
	if err != nil {
		return IAMGroup{}, err
	}
	row, err := s.queries.UpsertZitadelPlatformIAMGroup(ctx, db.UpsertZitadelPlatformIAMGroupParams{
		Name:            normalized.Name,
		DisplayName:     normalized.DisplayName,
		Description:     normalized.Description,
		ExternalID:      textFromString(normalized.ExternalGroupID),
		CreatedByUserID: int8FromPositiveInt64(actorUserID),
	})
	if isUniqueViolation(err) {
		return IAMGroup{}, ErrExternalIdentityDuplicate
	}
	if err != nil {
		return IAMGroup{}, fmt.Errorf("upsert zitadel iam group: %w", err)
	}
	group := iamGroupFromDB(row)
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "external_identity.zitadel_group.import",
		TargetType:   "iam_group",
		TargetID:     group.PublicID,
		Metadata: map[string]any{
			"external_group_id": group.ExternalID,
			"name":              group.Name,
			"display_name":      group.DisplayName,
		},
	})
	return group, nil
}

func (s *ExternalIdentityService) ListZitadelRoleMappings(ctx context.Context, includeRevoked bool, limit int32) ([]ExternalRoleMapping, error) {
	if err := s.ensureConfigured(false); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.queries.ListExternalRoleMappings(ctx, db.ListExternalRoleMappingsParams{
		Provider:       ExternalIdentityProviderZitadel,
		IncludeRevoked: includeRevoked,
		LimitCount:     limit,
	})
	if err != nil {
		return nil, fmt.Errorf("list zitadel role mappings: %w", err)
	}
	items := make([]ExternalRoleMapping, 0, len(rows))
	for _, row := range rows {
		items = append(items, externalRoleMappingFromDB(row))
	}
	return items, nil
}

func (s *ExternalIdentityService) CreateZitadelRoleMapping(ctx context.Context, actorUserID int64, input ExternalRoleMappingInput, auditCtx AuditContext) (ExternalRoleMapping, error) {
	if err := s.ensureConfigured(true); err != nil {
		return ExternalRoleMapping{}, err
	}
	normalized, err := normalizeExternalRoleMappingInput(input)
	if err != nil {
		return ExternalRoleMapping{}, err
	}
	if err := s.queries.EnsureRoleCode(ctx, normalized.TargetRoleCode); err != nil {
		return ExternalRoleMapping{}, fmt.Errorf("ensure target role code: %w", err)
	}
	row, err := s.queries.CreateExternalRoleMapping(ctx, db.CreateExternalRoleMappingParams{
		Provider:          ExternalIdentityProviderZitadel,
		ExternalProjectID: normalized.ExternalProjectID,
		ExternalRoleKey:   normalized.ExternalRoleKey,
		TargetScope:       normalized.TargetScope,
		TargetRoleCode:    normalized.TargetRoleCode,
		CreatedByUserID:   int8FromPositiveInt64(actorUserID),
	})
	if isUniqueViolation(err) {
		return ExternalRoleMapping{}, ErrExternalIdentityDuplicate
	}
	if err != nil {
		return ExternalRoleMapping{}, fmt.Errorf("create zitadel role mapping: %w", err)
	}
	mapping := externalRoleMappingFromDB(row)
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "external_identity.role_mapping.create",
		TargetType:   "external_role_mapping",
		TargetID:     mapping.PublicID,
		Metadata: map[string]any{
			"provider":            mapping.Provider,
			"external_project_id": mapping.ExternalProjectID,
			"external_role_key":   mapping.ExternalRoleKey,
			"target_scope":        mapping.TargetScope,
			"target_role_code":    mapping.TargetRoleCode,
		},
	})
	return mapping, nil
}

func (s *ExternalIdentityService) RevokeZitadelRoleMapping(ctx context.Context, actorUserID int64, mappingPublicID string, auditCtx AuditContext) error {
	if err := s.ensureConfigured(true); err != nil {
		return err
	}
	parsed, err := uuid.Parse(strings.TrimSpace(mappingPublicID))
	if err != nil {
		return fmt.Errorf("%w: invalid mapping public id", ErrExternalIdentityInvalidInput)
	}
	row, err := s.queries.RevokeExternalRoleMapping(ctx, db.RevokeExternalRoleMappingParams{
		PublicID:        parsed,
		Provider:        ExternalIdentityProviderZitadel,
		RevokedByUserID: int8FromPositiveInt64(actorUserID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrExternalIdentityNotFound
	}
	if err != nil {
		return fmt.Errorf("revoke zitadel role mapping: %w", err)
	}
	mapping := externalRoleMappingFromDB(row)
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "external_identity.role_mapping.revoke",
		TargetType:   "external_role_mapping",
		TargetID:     mapping.PublicID,
		Metadata: map[string]any{
			"provider":            mapping.Provider,
			"external_project_id": mapping.ExternalProjectID,
			"external_role_key":   mapping.ExternalRoleKey,
			"target_scope":        mapping.TargetScope,
			"target_role_code":    mapping.TargetRoleCode,
		},
	})
	return nil
}

func (s *ExternalIdentityService) BootstrapSuperAdmins(ctx context.Context, cfg SuperadminBootstrapConfig) (SuperadminBootstrapResult, error) {
	if err := s.ensureConfigured(false); err != nil {
		return SuperadminBootstrapResult{}, err
	}
	result := SuperadminBootstrapResult{
		ConfiguredUserIDs:  normalizeExternalIDs(cfg.UserIDs),
		ConfiguredGroupIDs: normalizeExternalIDs(cfg.GroupIDs),
	}

	if len(result.ConfiguredUserIDs) > 0 {
		if err := s.ensureConfigured(true); err != nil {
			return SuperadminBootstrapResult{}, err
		}
		if err := s.queries.EnsureRoleCode(ctx, "platform_system_superadmin"); err != nil {
			return SuperadminBootstrapResult{}, fmt.Errorf("ensure platform_system_superadmin role: %w", err)
		}
		users, err := s.queries.ListUsersByZitadelSubjectOrExternalID(ctx, result.ConfiguredUserIDs)
		if err != nil {
			return SuperadminBootstrapResult{}, fmt.Errorf("list zitadel bootstrap superadmin users: %w", err)
		}
		for _, user := range users {
			if err := s.queries.GrantExistingRoleByCodeToUser(ctx, db.GrantExistingRoleByCodeToUserParams{UserID: user.ID, RoleCode: "platform_system_superadmin"}); err != nil {
				return SuperadminBootstrapResult{}, fmt.Errorf("grant platform_system_superadmin role: %w", err)
			}
			result.GrantedUserCount++
		}
		s.audit.RecordBestEffort(ctx, AuditEventInput{
			AuditContext: AuditContext{ActorType: AuditActorSystem},
			Action:       "external_identity.superadmin.bootstrap_users",
			TargetType:   "role",
			TargetID:     "platform_system_superadmin",
			Metadata: map[string]any{
				"configured_user_count": len(result.ConfiguredUserIDs),
				"granted_user_count":    result.GrantedUserCount,
			},
		})
	}

	if len(result.ConfiguredGroupIDs) > 0 {
		if err := s.ensureConfigured(true); err != nil {
			return SuperadminBootstrapResult{}, err
		}
		for _, groupID := range result.ConfiguredGroupIDs {
			input := ZitadelGroupImportInput{
				ExternalGroupID: groupID,
				Name:            zitadelGroupName(groupID),
				DisplayName:     "Zitadel Bootstrap Superadmin " + groupID,
				Description:     "Zitadel-managed bootstrap superadmin group. Membership-to-role sync is handled by the group sync phase.",
			}
			if _, err := s.ImportZitadelGroup(ctx, 0, input, AuditContext{ActorType: AuditActorSystem}); err != nil {
				return SuperadminBootstrapResult{}, err
			}
			result.ImportedGroupCount++
		}
	}

	count, err := s.queries.CountUsersWithRoleCode(ctx, "platform_system_superadmin")
	if err != nil {
		return SuperadminBootstrapResult{}, fmt.Errorf("count platform_system_superadmin users: %w", err)
	}
	result.MissingSuperadmin = count == 0
	if result.MissingSuperadmin {
		s.audit.RecordBestEffort(ctx, AuditEventInput{
			AuditContext: AuditContext{ActorType: AuditActorSystem},
			Action:       "external_identity.superadmin.missing",
			TargetType:   "role",
			TargetID:     "platform_system_superadmin",
			Metadata: map[string]any{
				"configured_user_count":  len(result.ConfiguredUserIDs),
				"configured_group_count": len(result.ConfiguredGroupIDs),
			},
		})
	}
	return result, nil
}

func (s *ExternalIdentityService) ensureConfigured(write bool) error {
	if s == nil || s.queries == nil {
		return fmt.Errorf("external identity service is not configured")
	}
	if write && s.pool == nil {
		return fmt.Errorf("external identity service write dependencies are not configured")
	}
	if write && s.audit == nil {
		return fmt.Errorf("audit recorder is not configured")
	}
	return nil
}

func normalizeTenantIdentityMappingInput(input TenantIdentityMappingInput) (TenantIdentityMappingInput, error) {
	input.TenantSlug = strings.ToLower(strings.TrimSpace(input.TenantSlug))
	input.ExternalOrgID = strings.TrimSpace(input.ExternalOrgID)
	input.ExternalOrgDomain = strings.ToLower(strings.TrimSpace(input.ExternalOrgDomain))
	if input.TenantSlug == "" || input.ExternalOrgID == "" {
		return TenantIdentityMappingInput{}, fmt.Errorf("%w: tenant slug and external org id are required", ErrExternalIdentityInvalidInput)
	}
	if len(input.ExternalOrgID) > 256 || len(input.ExternalOrgDomain) > 256 {
		return TenantIdentityMappingInput{}, fmt.Errorf("%w: external org fields are too long", ErrExternalIdentityInvalidInput)
	}
	return input, nil
}

func normalizeZitadelGroupImportInput(input ZitadelGroupImportInput) (ZitadelGroupImportInput, error) {
	input.ExternalGroupID = strings.TrimSpace(input.ExternalGroupID)
	input.Name = strings.ToLower(strings.TrimSpace(input.Name))
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	input.Description = strings.TrimSpace(input.Description)
	if input.ExternalGroupID == "" {
		return ZitadelGroupImportInput{}, fmt.Errorf("%w: external group id is required", ErrExternalIdentityInvalidInput)
	}
	if len(input.ExternalGroupID) > 512 {
		return ZitadelGroupImportInput{}, fmt.Errorf("%w: external group id is too long", ErrExternalIdentityInvalidInput)
	}
	if input.Name == "" {
		input.Name = zitadelGroupName(input.ExternalGroupID)
	}
	if input.DisplayName == "" {
		input.DisplayName = input.Name
	}
	if len([]rune(input.Name)) > maxIAMGroupNameLength || len([]rune(input.DisplayName)) > maxIAMGroupDisplayNameLength || len([]rune(input.Description)) > maxIAMGroupDescriptionLength {
		return ZitadelGroupImportInput{}, fmt.Errorf("%w: group fields are too long", ErrExternalIdentityInvalidInput)
	}
	return input, nil
}

func normalizeExternalRoleMappingInput(input ExternalRoleMappingInput) (ExternalRoleMappingInput, error) {
	input.ExternalProjectID = strings.TrimSpace(input.ExternalProjectID)
	input.ExternalRoleKey = strings.TrimSpace(input.ExternalRoleKey)
	input.TargetScope = strings.ToLower(strings.TrimSpace(input.TargetScope))
	input.TargetRoleCode = strings.ToLower(strings.TrimSpace(input.TargetRoleCode))
	if input.ExternalRoleKey == "" || input.TargetRoleCode == "" {
		return ExternalRoleMappingInput{}, fmt.Errorf("%w: external role key and target role code are required", ErrExternalIdentityInvalidInput)
	}
	if input.TargetScope != "platform" && input.TargetScope != "tenant" {
		return ExternalRoleMappingInput{}, fmt.Errorf("%w: target scope must be platform or tenant", ErrExternalIdentityInvalidInput)
	}
	if len(input.ExternalProjectID) > 256 || len(input.ExternalRoleKey) > 256 || len(input.TargetRoleCode) > 128 {
		return ExternalRoleMappingInput{}, fmt.Errorf("%w: role mapping fields are too long", ErrExternalIdentityInvalidInput)
	}
	return input, nil
}

func zitadelGroupName(externalGroupID string) string {
	name := "zitadel_" + sanitizeIdentifier(externalGroupID)
	if len([]rune(name)) > maxIAMGroupNameLength {
		runes := []rune(name)
		name = string(runes[:maxIAMGroupNameLength])
	}
	return name
}

func sanitizeIdentifier(value string) string {
	var builder strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			builder.WriteByte('_')
			lastUnderscore = true
		}
	}
	out := strings.Trim(builder.String(), "_")
	if out == "" {
		return "group"
	}
	return out
}

func normalizeExternalIDs(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		item := strings.TrimSpace(value)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func tenantIdentityMappingFromDB(row db.TenantIdentityMapping, tenantSlug, tenantDisplayName string) TenantIdentityMapping {
	lastSyncedAt := timestamptzPtr(row.LastSyncedAt)
	revokedAt := timestamptzPtr(row.RevokedAt)
	return TenantIdentityMapping{
		ID:                row.ID,
		PublicID:          row.PublicID.String(),
		Provider:          row.Provider,
		TenantID:          row.TenantID,
		TenantSlug:        tenantSlug,
		TenantDisplayName: tenantDisplayName,
		ExternalOrgID:     row.ExternalOrgID,
		ExternalOrgDomain: row.ExternalOrgDomain,
		Status:            row.Status,
		LastSyncedAt:      timePtrFromTimestamptzPtr(lastSyncedAt),
		SyncError:         row.SyncError,
		CreatedByUserID:   int64PtrFromInt8(row.CreatedByUserID),
		RevokedByUserID:   int64PtrFromInt8(row.RevokedByUserID),
		RevokedAt:         timePtrFromTimestamptzPtr(revokedAt),
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
}

func tenantIdentityMappingFromListRow(row db.ListTenantIdentityMappingsRow) TenantIdentityMapping {
	item := tenantIdentityMappingFromDB(db.TenantIdentityMapping{
		ID:                row.ID,
		PublicID:          row.PublicID,
		Provider:          row.Provider,
		TenantID:          row.TenantID,
		ExternalOrgID:     row.ExternalOrgID,
		ExternalOrgDomain: row.ExternalOrgDomain,
		Status:            row.Status,
		LastSyncedAt:      row.LastSyncedAt,
		SyncError:         row.SyncError,
		CreatedByUserID:   row.CreatedByUserID,
		RevokedByUserID:   row.RevokedByUserID,
		RevokedAt:         row.RevokedAt,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}, row.TenantSlug, row.TenantDisplayName)
	return item
}

func externalRoleMappingFromDB(row db.ExternalRoleMapping) ExternalRoleMapping {
	lastSyncedAt := timestamptzPtr(row.LastSyncedAt)
	revokedAt := timestamptzPtr(row.RevokedAt)
	return ExternalRoleMapping{
		ID:                row.ID,
		PublicID:          row.PublicID.String(),
		Provider:          row.Provider,
		ExternalProjectID: row.ExternalProjectID,
		ExternalRoleKey:   row.ExternalRoleKey,
		TargetScope:       row.TargetScope,
		TargetRoleCode:    row.TargetRoleCode,
		Status:            row.Status,
		LastSyncedAt:      timePtrFromTimestamptzPtr(lastSyncedAt),
		SyncError:         row.SyncError,
		CreatedByUserID:   int64PtrFromInt8(row.CreatedByUserID),
		RevokedByUserID:   int64PtrFromInt8(row.RevokedByUserID),
		RevokedAt:         timePtrFromTimestamptzPtr(revokedAt),
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
}

func int8FromPositiveInt64(value int64) pgtype.Int8 {
	if value <= 0 {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: value, Valid: true}
}

func timestamptzPtr(value pgtype.Timestamptz) *pgtype.Timestamptz {
	if !value.Valid {
		return nil
	}
	out := value
	return &out
}

func timePtrFromTimestamptzPtr(value *pgtype.Timestamptz) *time.Time {
	if value == nil || !value.Valid {
		return nil
	}
	out := value.Time
	return &out
}
