package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	db "example.com/haohao/backend/internal/db"
	"example.com/haohao/backend/internal/platform"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	IAMAccessBoundaryStatusActive  = "active"
	IAMAccessBoundaryStatusRevoked = "revoked"

	IAMAccessBoundaryPrincipalUser     = "user"
	IAMAccessBoundaryPrincipalIAMGroup = "iam_group"

	IAMAccessBoundaryDecisionAllowed       = "allowed"
	IAMAccessBoundaryDecisionDenied        = "denied"
	IAMAccessBoundaryDecisionNotApplicable = "not_applicable"
)

var (
	ErrIAMAccessBoundaryInvalidInput = errors.New("invalid iam access boundary input")
	ErrIAMAccessBoundaryNotFound     = errors.New("iam access boundary not found")
)

type IAMAccessBoundaryService struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	audit   AuditRecorder
	now     func() time.Time
}

type IAMAccessBoundary struct {
	ID                   int64
	PublicID             string
	TenantID             int64
	Name                 string
	PrincipalType        string
	PrincipalPublicID    string
	PrincipalDisplayName string
	ScopeType            string
	ResourcePublicID     string
	ResourceName         string
	AllowedActions       []string
	Conditions           IAMPolicyConditions
	Status               string
	CreatedByUserID      *int64
	RevokedByUserID      *int64
	RevokedAt            *time.Time
	CreatedAt            pgtype.Timestamptz
	UpdatedAt            pgtype.Timestamptz
}

type IAMAccessBoundaryInput struct {
	Name              string
	PrincipalType     string
	PrincipalPublicID string
	ScopeType         string
	ResourcePublicID  string
	AllowedActions    []string
	Conditions        *IAMPolicyConditions
}

type IAMAccessBoundaryDecision struct {
	Decision         string
	Allowed          bool
	Reason           string
	BoundaryPublicID string
}

func NewIAMAccessBoundaryService(pool *pgxpool.Pool, queries *db.Queries, audit AuditRecorder) *IAMAccessBoundaryService {
	return &IAMAccessBoundaryService{pool: pool, queries: queries, audit: audit, now: time.Now}
}

func (s *IAMAccessBoundaryService) ListBoundaries(ctx context.Context, tenantID int64) ([]IAMAccessBoundary, error) {
	if err := s.ensureConfigured(); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, iamAccessBoundarySelectSQL+`
WHERE b.tenant_id = $1
ORDER BY b.status ASC, b.name ASC, b.id ASC`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list iam access boundaries: %w", err)
	}
	defer rows.Close()
	return scanIAMAccessBoundaries(rows)
}

func (s *IAMAccessBoundaryService) GetBoundary(ctx context.Context, tenantID int64, boundaryPublicID string) (IAMAccessBoundary, error) {
	if err := s.ensureConfigured(); err != nil {
		return IAMAccessBoundary{}, err
	}
	parsed, err := uuid.Parse(strings.TrimSpace(boundaryPublicID))
	if err != nil {
		return IAMAccessBoundary{}, ErrIAMAccessBoundaryInvalidInput
	}
	return s.getBoundaryByPublicID(ctx, tenantID, parsed)
}

func (s *IAMAccessBoundaryService) CreateBoundary(ctx context.Context, actorUserID, tenantID int64, input IAMAccessBoundaryInput, auditCtx AuditContext) (IAMAccessBoundary, error) {
	if err := s.ensureConfigured(); err != nil {
		return IAMAccessBoundary{}, err
	}
	normalized, principalUserID, principalGroupID, err := s.normalizeInput(ctx, tenantID, input)
	if err != nil {
		return IAMAccessBoundary{}, err
	}
	row, err := s.pool.Query(ctx, `
INSERT INTO iam_access_boundaries (
    tenant_id, name, principal_type, principal_user_id, principal_group_id,
    scope_type, resource_public_id, allowed_actions, conditions_json, created_by_user_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9::jsonb, $10)
RETURNING public_id::text`, tenantID, normalized.Name, normalized.PrincipalType, nullableInt8(principalUserID), nullableInt8(principalGroupID), normalized.ScopeType, nullableUUIDText(normalized.ResourcePublicID), boundaryJSONString(normalized.AllowedActions), string(iamPolicyConditionsJSON(*normalized.Conditions)), nullableInt8(actorUserID))
	if err != nil {
		return IAMAccessBoundary{}, fmt.Errorf("create iam access boundary: %w", err)
	}
	defer row.Close()
	var publicID string
	if row.Next() {
		if err := row.Scan(&publicID); err != nil {
			return IAMAccessBoundary{}, err
		}
	}
	if err := row.Err(); err != nil {
		return IAMAccessBoundary{}, err
	}
	boundary, err := s.GetBoundary(ctx, tenantID, publicID)
	if err != nil {
		return IAMAccessBoundary{}, err
	}
	s.recordAudit(ctx, auditCtx, tenantID, actorUserID, "iam_access_boundary.create", boundary.PublicID, map[string]any{"name": boundary.Name, "principalType": boundary.PrincipalType, "scopeType": boundary.ScopeType, "allowedActions": boundary.AllowedActions})
	return boundary, nil
}

func (s *IAMAccessBoundaryService) UpdateBoundary(ctx context.Context, actorUserID, tenantID int64, boundaryPublicID string, input IAMAccessBoundaryInput, auditCtx AuditContext) (IAMAccessBoundary, error) {
	if err := s.ensureConfigured(); err != nil {
		return IAMAccessBoundary{}, err
	}
	boundary, err := s.GetBoundary(ctx, tenantID, boundaryPublicID)
	if err != nil {
		return IAMAccessBoundary{}, err
	}
	normalized, principalUserID, principalGroupID, err := s.normalizeInput(ctx, tenantID, input)
	if err != nil {
		return IAMAccessBoundary{}, err
	}
	tag, err := s.pool.Exec(ctx, `
UPDATE iam_access_boundaries
SET name = $1,
    principal_type = $2,
    principal_user_id = $3,
    principal_group_id = $4,
    scope_type = $5,
    resource_public_id = $6,
    allowed_actions = $7::jsonb,
    conditions_json = $8::jsonb,
    updated_at = now()
WHERE tenant_id = $9
  AND public_id = $10
  AND status = 'active'`, normalized.Name, normalized.PrincipalType, nullableInt8(principalUserID), nullableInt8(principalGroupID), normalized.ScopeType, nullableUUIDText(normalized.ResourcePublicID), boundaryJSONString(normalized.AllowedActions), string(iamPolicyConditionsJSON(*normalized.Conditions)), tenantID, boundary.PublicID)
	if err != nil {
		return IAMAccessBoundary{}, fmt.Errorf("update iam access boundary: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return IAMAccessBoundary{}, ErrIAMAccessBoundaryNotFound
	}
	updated, err := s.GetBoundary(ctx, tenantID, boundary.PublicID)
	if err != nil {
		return IAMAccessBoundary{}, err
	}
	s.recordAudit(ctx, auditCtx, tenantID, actorUserID, "iam_access_boundary.update", updated.PublicID, map[string]any{"name": updated.Name, "principalType": updated.PrincipalType, "scopeType": updated.ScopeType})
	return updated, nil
}

func (s *IAMAccessBoundaryService) RevokeBoundary(ctx context.Context, actorUserID, tenantID int64, boundaryPublicID string, auditCtx AuditContext) error {
	if err := s.ensureConfigured(); err != nil {
		return err
	}
	parsed, err := uuid.Parse(strings.TrimSpace(boundaryPublicID))
	if err != nil {
		return ErrIAMAccessBoundaryInvalidInput
	}
	tag, err := s.pool.Exec(ctx, `
UPDATE iam_access_boundaries
SET status = 'revoked',
    revoked_by_user_id = $1,
    revoked_at = now(),
    updated_at = now()
WHERE tenant_id = $2
  AND public_id = $3
  AND status = 'active'`, nullableInt8(actorUserID), tenantID, parsed)
	if err != nil {
		return fmt.Errorf("revoke iam access boundary: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrIAMAccessBoundaryNotFound
	}
	s.recordAudit(ctx, auditCtx, tenantID, actorUserID, "iam_access_boundary.revoke", parsed.String(), nil)
	return nil
}

func (s *IAMAccessBoundaryService) Evaluate(ctx context.Context, tenantID, actorUserID int64, resourceType, resourcePublicID, action string) (IAMAccessBoundaryDecision, error) {
	if s == nil || s.pool == nil {
		return IAMAccessBoundaryDecision{Decision: IAMAccessBoundaryDecisionNotApplicable, Allowed: true, Reason: "boundary_not_configured"}, nil
	}
	resourceType = strings.ToLower(strings.TrimSpace(resourceType))
	resourcePublicID = strings.TrimSpace(resourcePublicID)
	action = strings.ToLower(strings.TrimSpace(action))
	item, ok := IAMActionCatalogForCheck(resourceType, action)
	if !ok {
		return IAMAccessBoundaryDecision{}, ErrIAMAccessBoundaryInvalidInput
	}
	rows, err := s.pool.Query(ctx, iamAccessBoundarySelectSQL+`
WHERE b.tenant_id = $1
  AND b.status = 'active'
  AND (
      b.principal_user_id = $2
      OR b.principal_group_id IN (
          SELECT gm.group_id
          FROM iam_group_members gm
          JOIN iam_groups g ON g.id = gm.group_id
          WHERE gm.user_id = $2
            AND gm.deleted_at IS NULL
            AND (gm.expires_at IS NULL OR gm.expires_at > now())
            AND g.scope_type = 'tenant'
            AND g.tenant_id = $1
            AND g.status = 'active'
            AND g.deleted_at IS NULL
      )
  )
ORDER BY b.id ASC`, tenantID, actorUserID)
	if err != nil {
		return IAMAccessBoundaryDecision{}, fmt.Errorf("list boundary candidates: %w", err)
	}
	defer rows.Close()
	boundaries, err := scanIAMAccessBoundaries(rows)
	if err != nil {
		return IAMAccessBoundaryDecision{}, err
	}
	if len(boundaries) == 0 {
		return IAMAccessBoundaryDecision{Decision: IAMAccessBoundaryDecisionNotApplicable, Allowed: true, Reason: "no_active_boundary"}, nil
	}
	for _, boundary := range boundaries {
		if !stringInSlice(item.Action, boundary.AllowedActions) {
			continue
		}
		if ok, err := s.boundaryConditionsPass(ctx, boundary.Conditions); err != nil || !ok {
			if err != nil {
				return IAMAccessBoundaryDecision{}, err
			}
			continue
		}
		matches, err := s.boundaryResourceMatches(ctx, tenantID, boundary.ScopeType, boundary.ResourcePublicID, resourceType, resourcePublicID)
		if err != nil {
			return IAMAccessBoundaryDecision{}, err
		}
		if matches {
			return IAMAccessBoundaryDecision{Decision: IAMAccessBoundaryDecisionAllowed, Allowed: true, Reason: "boundary_allowed", BoundaryPublicID: boundary.PublicID}, nil
		}
	}
	return IAMAccessBoundaryDecision{Decision: IAMAccessBoundaryDecisionDenied, Allowed: false, Reason: "boundary_denied"}, nil
}

func (s *IAMAccessBoundaryService) EvaluatePrincipal(ctx context.Context, tenantID int64, principalType, principalPublicID, resourceType, resourcePublicID, action string) (IAMAccessBoundaryDecision, error) {
	if s == nil || s.pool == nil {
		return IAMAccessBoundaryDecision{Decision: IAMAccessBoundaryDecisionNotApplicable, Allowed: true, Reason: "boundary_not_configured"}, nil
	}
	principalType = strings.ToLower(strings.TrimSpace(principalType))
	principalPublicID = strings.TrimSpace(principalPublicID)
	resourceType = strings.ToLower(strings.TrimSpace(resourceType))
	resourcePublicID = strings.TrimSpace(resourcePublicID)
	action = strings.ToLower(strings.TrimSpace(action))
	item, ok := IAMActionCatalogForCheck(resourceType, action)
	if !ok {
		return IAMAccessBoundaryDecision{}, ErrIAMAccessBoundaryInvalidInput
	}
	parsedPrincipal, err := uuid.Parse(principalPublicID)
	if err != nil {
		return IAMAccessBoundaryDecision{}, ErrIAMAccessBoundaryInvalidInput
	}
	query := iamAccessBoundarySelectSQL
	args := []any{tenantID, parsedPrincipal}
	switch principalType {
	case IAMAccessBoundaryPrincipalUser:
		query += `
WHERE b.tenant_id = $1
  AND b.status = 'active'
  AND (
      b.principal_user_id = (SELECT id FROM users WHERE public_id = $2)
      OR b.principal_group_id IN (
          SELECT gm.group_id
          FROM iam_group_members gm
          JOIN iam_groups g ON g.id = gm.group_id
          JOIN users u ON u.id = gm.user_id
          WHERE u.public_id = $2
            AND gm.deleted_at IS NULL
            AND (gm.expires_at IS NULL OR gm.expires_at > now())
            AND g.scope_type = 'tenant'
            AND g.tenant_id = $1
            AND g.status = 'active'
            AND g.deleted_at IS NULL
      )
  )
ORDER BY b.id ASC`
	case IAMAccessBoundaryPrincipalIAMGroup:
		query += `
WHERE b.tenant_id = $1
  AND b.status = 'active'
  AND b.principal_group_id = (SELECT id FROM iam_groups WHERE tenant_id = $1 AND public_id = $2)
ORDER BY b.id ASC`
	default:
		return IAMAccessBoundaryDecision{}, ErrIAMAccessBoundaryInvalidInput
	}
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return IAMAccessBoundaryDecision{}, fmt.Errorf("list boundary candidates: %w", err)
	}
	defer rows.Close()
	boundaries, err := scanIAMAccessBoundaries(rows)
	if err != nil {
		return IAMAccessBoundaryDecision{}, err
	}
	if len(boundaries) == 0 {
		return IAMAccessBoundaryDecision{Decision: IAMAccessBoundaryDecisionNotApplicable, Allowed: true, Reason: "no_active_boundary"}, nil
	}
	for _, boundary := range boundaries {
		if !stringInSlice(item.Action, boundary.AllowedActions) {
			continue
		}
		if ok, err := s.boundaryConditionsPass(ctx, boundary.Conditions); err != nil || !ok {
			if err != nil {
				return IAMAccessBoundaryDecision{}, err
			}
			continue
		}
		matches, err := s.boundaryResourceMatches(ctx, tenantID, boundary.ScopeType, boundary.ResourcePublicID, resourceType, resourcePublicID)
		if err != nil {
			return IAMAccessBoundaryDecision{}, err
		}
		if matches {
			return IAMAccessBoundaryDecision{Decision: IAMAccessBoundaryDecisionAllowed, Allowed: true, Reason: "boundary_allowed", BoundaryPublicID: boundary.PublicID}, nil
		}
	}
	return IAMAccessBoundaryDecision{Decision: IAMAccessBoundaryDecisionDenied, Allowed: false, Reason: "boundary_denied"}, nil
}

func (s *IAMAccessBoundaryService) normalizeInput(ctx context.Context, tenantID int64, input IAMAccessBoundaryInput) (IAMAccessBoundaryInput, int64, int64, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.PrincipalType = strings.ToLower(strings.TrimSpace(input.PrincipalType))
	input.PrincipalPublicID = strings.TrimSpace(input.PrincipalPublicID)
	input.ScopeType = strings.ToLower(strings.TrimSpace(input.ScopeType))
	input.ResourcePublicID = strings.TrimSpace(input.ResourcePublicID)
	if input.Name == "" || len(input.Name) > maxIAMRoleNameLength || input.PrincipalPublicID == "" {
		return IAMAccessBoundaryInput{}, 0, 0, ErrIAMAccessBoundaryInvalidInput
	}
	actions, err := normalizeBoundaryActions(input.ScopeType, input.AllowedActions)
	if err != nil {
		return IAMAccessBoundaryInput{}, 0, 0, err
	}
	conditions, err := normalizeIAMPolicyConditions(nil, input.Conditions)
	if err != nil {
		return IAMAccessBoundaryInput{}, 0, 0, ErrIAMAccessBoundaryInvalidInput
	}
	input.AllowedActions = actions
	input.Conditions = &conditions
	if err := s.validateBoundaryResource(ctx, tenantID, input.ScopeType, input.ResourcePublicID); err != nil {
		return IAMAccessBoundaryInput{}, 0, 0, err
	}
	switch input.PrincipalType {
	case IAMAccessBoundaryPrincipalUser:
		userID, err := s.resolveTenantUser(ctx, tenantID, input.PrincipalPublicID)
		return input, userID, 0, err
	case IAMAccessBoundaryPrincipalIAMGroup:
		groupID, err := s.resolveTenantIAMGroup(ctx, tenantID, input.PrincipalPublicID)
		return input, 0, groupID, err
	default:
		return IAMAccessBoundaryInput{}, 0, 0, ErrIAMAccessBoundaryInvalidInput
	}
}

func (s *IAMAccessBoundaryService) boundaryConditionsPass(ctx context.Context, conditions IAMPolicyConditions) (bool, error) {
	now := s.now
	if now == nil {
		now = time.Now
	}
	if conditions.ExpiresAt != nil && !conditions.ExpiresAt.After(now().UTC()) {
		return false, nil
	}
	if len(conditions.AllowedClientIPCIDRs) == 0 {
		return true, nil
	}
	meta := platform.RequestMetadataFromContext(ctx)
	if strings.TrimSpace(meta.ClientIP) == "" {
		return false, nil
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(meta.ClientIP))
	if err != nil {
		return false, nil
	}
	for _, cidr := range conditions.AllowedClientIPCIDRs {
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil {
			return false, nil
		}
		if prefix.Contains(addr) {
			return true, nil
		}
	}
	return false, nil
}

func (s *IAMAccessBoundaryService) boundaryResourceMatches(ctx context.Context, tenantID int64, boundaryScope, boundaryResourcePublicID, resourceType, resourcePublicID string) (bool, error) {
	if boundaryScope == IAMGroupScopeDataScope {
		return isDataScopeResourceType(resourceType), nil
	}
	if boundaryScope == resourceType && strings.EqualFold(boundaryResourcePublicID, resourcePublicID) {
		return true, nil
	}
	switch boundaryScope {
	case IAMGroupScopeDriveWorkspace:
		return s.driveWorkspaceBoundaryMatches(ctx, tenantID, boundaryResourcePublicID, resourceType, resourcePublicID)
	case IAMGroupScopeDriveFolder:
		return s.driveFolderBoundaryMatches(ctx, tenantID, boundaryResourcePublicID, resourceType, resourcePublicID)
	default:
		return false, nil
	}
}

func (s *IAMAccessBoundaryService) driveWorkspaceBoundaryMatches(ctx context.Context, tenantID int64, workspacePublicID, resourceType, resourcePublicID string) (bool, error) {
	var ok bool
	switch resourceType {
	case IAMGroupScopeDriveFolder:
		err := s.pool.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1
  FROM drive_folders f
  JOIN drive_workspaces w ON w.id = f.workspace_id
  WHERE f.tenant_id = $1 AND f.public_id = $2 AND f.deleted_at IS NULL AND w.public_id = $3
)`, tenantID, uuidMust(resourcePublicID), uuidMust(workspacePublicID)).Scan(&ok)
		return ok, err
	case IAMGroupScopeDriveFile:
		err := s.pool.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1
  FROM file_objects f
  JOIN drive_workspaces w ON w.id = f.workspace_id
  WHERE f.tenant_id = $1 AND f.public_id = $2 AND f.purpose = 'drive' AND f.deleted_at IS NULL AND w.public_id = $3
)`, tenantID, uuidMust(resourcePublicID), uuidMust(workspacePublicID)).Scan(&ok)
		return ok, err
	default:
		return false, nil
	}
}

func (s *IAMAccessBoundaryService) driveFolderBoundaryMatches(ctx context.Context, tenantID int64, folderPublicID, resourceType, resourcePublicID string) (bool, error) {
	var ok bool
	switch resourceType {
	case IAMGroupScopeDriveFolder:
		err := s.pool.QueryRow(ctx, `
WITH RECURSIVE ancestors AS (
  SELECT id, parent_folder_id
  FROM drive_folders
  WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL
  UNION ALL
  SELECT parent.id, parent.parent_folder_id
  FROM drive_folders parent
  JOIN ancestors child ON child.parent_folder_id = parent.id
  WHERE parent.tenant_id = $1 AND parent.deleted_at IS NULL
)
SELECT EXISTS (
  SELECT 1 FROM ancestors a JOIN drive_folders boundary ON boundary.id = a.id
  WHERE boundary.public_id = $3
)`, tenantID, uuidMust(resourcePublicID), uuidMust(folderPublicID)).Scan(&ok)
		return ok, err
	case IAMGroupScopeDriveFile:
		err := s.pool.QueryRow(ctx, `
WITH RECURSIVE ancestors AS (
  SELECT folder.id, folder.parent_folder_id
  FROM file_objects file
  JOIN drive_folders folder ON folder.id = file.drive_folder_id
  WHERE file.tenant_id = $1 AND file.public_id = $2 AND file.purpose = 'drive' AND file.deleted_at IS NULL AND folder.deleted_at IS NULL
  UNION ALL
  SELECT parent.id, parent.parent_folder_id
  FROM drive_folders parent
  JOIN ancestors child ON child.parent_folder_id = parent.id
  WHERE parent.tenant_id = $1 AND parent.deleted_at IS NULL
)
SELECT EXISTS (
  SELECT 1 FROM ancestors a JOIN drive_folders boundary ON boundary.id = a.id
  WHERE boundary.public_id = $3
)`, tenantID, uuidMust(resourcePublicID), uuidMust(folderPublicID)).Scan(&ok)
		return ok, err
	default:
		return false, nil
	}
}

func (s *IAMAccessBoundaryService) resolveTenantUser(ctx context.Context, tenantID int64, publicID string) (int64, error) {
	parsed, err := uuid.Parse(publicID)
	if err != nil {
		return 0, ErrIAMAccessBoundaryInvalidInput
	}
	var id int64
	err = s.pool.QueryRow(ctx, `
SELECT u.id
FROM users u
JOIN tenant_memberships tm ON tm.user_id = u.id AND tm.tenant_id = $1 AND tm.active = true
WHERE u.public_id = $2
  AND u.deactivated_at IS NULL
LIMIT 1`, tenantID, parsed).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrIAMAccessBoundaryNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("resolve boundary user: %w", err)
	}
	return id, nil
}

func (s *IAMAccessBoundaryService) resolveTenantIAMGroup(ctx context.Context, tenantID int64, publicID string) (int64, error) {
	parsed, err := uuid.Parse(publicID)
	if err != nil {
		return 0, ErrIAMAccessBoundaryInvalidInput
	}
	var id int64
	err = s.pool.QueryRow(ctx, `
SELECT id
FROM iam_groups
WHERE tenant_id = $1
  AND public_id = $2
  AND scope_type = 'tenant'
  AND status = 'active'
  AND deleted_at IS NULL`, tenantID, parsed).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrIAMAccessBoundaryNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("resolve boundary group: %w", err)
	}
	return id, nil
}

func (s *IAMAccessBoundaryService) validateBoundaryResource(ctx context.Context, tenantID int64, scopeType, resourcePublicID string) error {
	if scopeType == IAMGroupScopeDataScope {
		if strings.TrimSpace(resourcePublicID) != "" {
			return ErrIAMAccessBoundaryInvalidInput
		}
		return nil
	}
	parsed, err := uuid.Parse(strings.TrimSpace(resourcePublicID))
	if err != nil {
		return ErrIAMAccessBoundaryInvalidInput
	}
	var ok bool
	query := ""
	switch scopeType {
	case IAMGroupScopeDriveWorkspace:
		query = `SELECT EXISTS (SELECT 1 FROM drive_workspaces WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL)`
	case IAMGroupScopeDriveFolder:
		query = `SELECT EXISTS (SELECT 1 FROM drive_folders WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL)`
	case IAMGroupScopeDriveFile:
		query = `SELECT EXISTS (SELECT 1 FROM file_objects WHERE tenant_id = $1 AND public_id = $2 AND purpose = 'drive' AND deleted_at IS NULL)`
	case IAMGroupScopeDataset:
		query = `SELECT EXISTS (SELECT 1 FROM datasets WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL)`
	case IAMGroupScopeWorkTable:
		query = `SELECT EXISTS (SELECT 1 FROM dataset_work_tables WHERE tenant_id = $1 AND public_id = $2 AND dropped_at IS NULL)`
	case IAMGroupScopeDataPipeline:
		query = `SELECT EXISTS (SELECT 1 FROM data_pipelines WHERE tenant_id = $1 AND public_id = $2 AND archived_at IS NULL)`
	default:
		return ErrIAMAccessBoundaryInvalidInput
	}
	if err := s.pool.QueryRow(ctx, query, tenantID, parsed).Scan(&ok); err != nil {
		return fmt.Errorf("validate boundary resource: %w", err)
	}
	if !ok {
		return ErrIAMAccessBoundaryNotFound
	}
	return nil
}

func (s *IAMAccessBoundaryService) getBoundaryByPublicID(ctx context.Context, tenantID int64, publicID uuid.UUID) (IAMAccessBoundary, error) {
	rows, err := s.pool.Query(ctx, iamAccessBoundarySelectSQL+`
WHERE b.tenant_id = $1
  AND b.public_id = $2`, tenantID, publicID)
	if err != nil {
		return IAMAccessBoundary{}, fmt.Errorf("get iam access boundary: %w", err)
	}
	defer rows.Close()
	items, err := scanIAMAccessBoundaries(rows)
	if err != nil {
		return IAMAccessBoundary{}, err
	}
	if len(items) == 0 {
		return IAMAccessBoundary{}, ErrIAMAccessBoundaryNotFound
	}
	return items[0], nil
}

func (s *IAMAccessBoundaryService) ensureConfigured() error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("iam access boundary service is not configured")
	}
	return nil
}

func (s *IAMAccessBoundaryService) recordAudit(ctx context.Context, auditCtx AuditContext, tenantID, actorUserID int64, action, targetPublicID string, details map[string]any) {
	if s == nil || s.audit == nil {
		return
	}
	auditCtx.TenantID = &tenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       action,
		TargetType:   "iam_access_boundary",
		TargetID:     targetPublicID,
		Metadata:     details,
	})
}

func normalizeBoundaryActions(scopeType string, actions []string) ([]string, error) {
	scopeType = strings.ToLower(strings.TrimSpace(scopeType))
	if len(actions) == 0 {
		return nil, ErrIAMAccessBoundaryInvalidInput
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(actions))
	for _, action := range actions {
		action = strings.ToLower(strings.TrimSpace(action))
		if action == "" {
			continue
		}
		item, ok := iamActionCatalogByAction(action)
		if !ok || !boundaryScopeCanContainAction(scopeType, item.ResourceType) {
			return nil, ErrIAMAccessBoundaryInvalidInput
		}
		if _, ok := seen[action]; ok {
			continue
		}
		seen[action] = struct{}{}
		out = append(out, action)
	}
	if len(out) == 0 || len(out) > maxIAMPolicyConditionListItems {
		return nil, ErrIAMAccessBoundaryInvalidInput
	}
	sort.Strings(out)
	return out, nil
}

func boundaryScopeCanContainAction(scopeType, actionResourceType string) bool {
	if scopeType == actionResourceType {
		return true
	}
	switch scopeType {
	case IAMGroupScopeDriveWorkspace:
		return actionResourceType == IAMGroupScopeDriveFolder || actionResourceType == IAMGroupScopeDriveFile
	case IAMGroupScopeDriveFolder:
		return actionResourceType == IAMGroupScopeDriveFile
	case IAMGroupScopeDataScope:
		return isDataScopeResourceType(actionResourceType)
	default:
		return false
	}
}

func iamActionCatalogByAction(action string) (IAMActionCatalogItem, bool) {
	for _, item := range IAMActionCatalog() {
		if item.Action == action {
			return item, true
		}
	}
	return IAMActionCatalogItem{}, false
}

func isDataScopeResourceType(resourceType string) bool {
	switch resourceType {
	case IAMGroupScopeDataScope, IAMGroupScopeDataset, IAMGroupScopeWorkTable, IAMGroupScopeDataPipeline:
		return true
	default:
		return false
	}
}

func scanIAMAccessBoundaries(rows pgx.Rows) ([]IAMAccessBoundary, error) {
	items := make([]IAMAccessBoundary, 0)
	for rows.Next() {
		item, err := scanIAMAccessBoundary(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func scanIAMAccessBoundary(row pgx.Row) (IAMAccessBoundary, error) {
	var item IAMAccessBoundary
	var allowedActionsJSON, conditionsJSON []byte
	var revokedAt pgtype.Timestamptz
	var createdBy, revokedBy pgtype.Int8
	err := row.Scan(
		&item.ID,
		&item.PublicID,
		&item.TenantID,
		&item.Name,
		&item.PrincipalType,
		&item.PrincipalPublicID,
		&item.PrincipalDisplayName,
		&item.ScopeType,
		&item.ResourcePublicID,
		&item.ResourceName,
		&allowedActionsJSON,
		&conditionsJSON,
		&item.Status,
		&createdBy,
		&revokedBy,
		&revokedAt,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return IAMAccessBoundary{}, err
	}
	_ = json.Unmarshal(allowedActionsJSON, &item.AllowedActions)
	item.Conditions = iamPolicyConditionsFromDB(conditionsJSON, nil)
	item.CreatedByUserID = int64PtrFromPG(createdBy)
	item.RevokedByUserID = int64PtrFromPG(revokedBy)
	item.RevokedAt = timePtrFromTimestamptz(revokedAt)
	return item, nil
}

func int64PtrFromPG(value pgtype.Int8) *int64 {
	if !value.Valid {
		return nil
	}
	out := value.Int64
	return &out
}

const iamAccessBoundarySelectSQL = `
SELECT
    b.id,
    b.public_id::text,
    b.tenant_id,
    b.name,
    b.principal_type,
    COALESCE(u.public_id::text, g.public_id::text, '') AS principal_public_id,
    COALESCE(NULLIF(u.display_name, ''), u.email, NULLIF(g.display_name, ''), g.name, '') AS principal_display_name,
    b.scope_type,
    COALESCE(b.resource_public_id::text, '') AS resource_public_id,
	COALESCE(dw.name, df.name, fo.original_filename, d.name, wt.display_name, dp.name, CASE WHEN b.scope_type = 'data_scope' THEN 'Data access scope' ELSE '' END) AS resource_name,
    b.allowed_actions,
    b.conditions_json,
    b.status,
    b.created_by_user_id,
    b.revoked_by_user_id,
    b.revoked_at,
    b.created_at,
    b.updated_at
FROM iam_access_boundaries b
LEFT JOIN users u ON u.id = b.principal_user_id
LEFT JOIN iam_groups g ON g.id = b.principal_group_id
LEFT JOIN drive_workspaces dw ON b.scope_type = 'drive_workspace' AND dw.public_id = b.resource_public_id
LEFT JOIN drive_folders df ON b.scope_type = 'drive_folder' AND df.public_id = b.resource_public_id
LEFT JOIN file_objects fo ON b.scope_type = 'drive_file' AND fo.public_id = b.resource_public_id AND fo.purpose = 'drive'
LEFT JOIN datasets d ON b.scope_type = 'dataset' AND d.public_id = b.resource_public_id
LEFT JOIN dataset_work_tables wt ON b.scope_type = 'work_table' AND wt.public_id = b.resource_public_id
LEFT JOIN data_pipelines dp ON b.scope_type = 'data_pipeline' AND dp.public_id = b.resource_public_id
`

func nullableUUIDText(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parsed, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil {
		return nil
	}
	return parsed
}

func boundaryJSONString(value any) string {
	data, err := json.Marshal(value)
	if err != nil || len(data) == 0 {
		return "null"
	}
	return string(data)
}

func uuidMust(value string) uuid.UUID {
	parsed, _ := uuid.Parse(strings.TrimSpace(value))
	return parsed
}

func stringInSlice(value string, values []string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}
