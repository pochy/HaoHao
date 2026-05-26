package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"example.com/haohao/backend/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	DataResourceDataset      = "dataset"
	DataResourceWorkTable    = "work_table"
	DataResourceDataPipeline = "data_pipeline"
	DataResourceScope        = "data_scope"

	DataActionView              = "can_view"
	DataActionUpdate            = "can_update"
	DataActionDelete            = "can_delete"
	DataActionManagePermissions = "can_manage_permissions"
	DataActionPreview           = "can_preview"
	DataActionQuery             = "can_query"
	DataActionExport            = "can_export"
	DataActionCreateDataset     = "can_create_dataset"
	DataActionCreateWorkTable   = "can_create_work_table"
	DataActionCreatePipeline    = "can_create_pipeline"
	DataActionSaveVersion       = "can_save_version"
	DataActionPublishVersion    = "can_publish_version"
	DataActionRun               = "can_run"
	DataActionManageSchedule    = "can_manage_schedule"
)

var (
	ErrDataPermissionDenied = errors.New("data resource permission denied")
	ErrDataAuthzUnavailable = errors.New("data resource authorization unavailable")
)

type DatasetScopeManager struct {
	UserID      int64
	PublicID    string
	Email       string
	DisplayName string
}

type DatasetPermissionGrant struct {
	ID                  int64
	ResourceType        string
	ResourcePublicID    string
	SubjectType         string
	SubjectUserID       *int64
	SubjectUserPublicID string
	SubjectUserEmail    string
	SubjectUserName     string
	Action              string
	CreatedByUserID     *int64
	CreatedAt           pgtype.Timestamptz
}

type dataAccessExpectedTuple struct {
	Kind             string
	PublicID         string
	Status           string
	Tuple            OpenFGATuple
	BindingID        int64
	GroupPublicID    string
	ResourceType     string
	ResourcePublicID string
	Action           string
	ExpiresAt        *time.Time
}

type DatasetAuthorizationService struct {
	pool       *pgxpool.Pool
	queries    *db.Queries
	client     OpenFGAClient
	enabled    bool
	failClosed bool
	boundary   *IAMAccessBoundaryService
}

func NewDatasetAuthorizationService(pool *pgxpool.Pool, queries *db.Queries, client OpenFGAClient, enabled, failClosed bool) *DatasetAuthorizationService {
	return &DatasetAuthorizationService{pool: pool, queries: queries, client: client, enabled: enabled, failClosed: failClosed}
}

func (s *DatasetAuthorizationService) SetAccessBoundaryService(boundary *IAMAccessBoundaryService) {
	if s != nil {
		s.boundary = boundary
	}
}

func (s *DatasetAuthorizationService) CheckResourceAction(ctx context.Context, tenantID, actorUserID int64, resourceType, resourcePublicID, action string) error {
	return s.CheckResourceActionWithConditions(ctx, tenantID, actorUserID, resourceType, resourcePublicID, action, IAMConditionEvaluationContext{})
}

func (s *DatasetAuthorizationService) CheckResourceActionWithConditions(ctx context.Context, tenantID, actorUserID int64, resourceType, resourcePublicID, action string, eval IAMConditionEvaluationContext) error {
	if strings.TrimSpace(resourcePublicID) == "" {
		return ErrDataPermissionDenied
	}
	user, err := s.openFGAUserForID(ctx, actorUserID)
	if err != nil {
		return err
	}
	if err := s.check(ctx, user, action, openFGADataResource(resourceType, resourcePublicID)); err != nil {
		return err
	}
	if err := s.checkBoundary(ctx, tenantID, actorUserID, resourceType, resourcePublicID, action); err != nil {
		return err
	}
	return s.checkIAMGroupConditions(ctx, tenantID, actorUserID, resourceType, resourcePublicID, action, eval)
}

func (s *DatasetAuthorizationService) CheckScopeAction(ctx context.Context, tenantID, actorUserID int64, action string) error {
	return s.CheckScopeActionWithConditions(ctx, tenantID, actorUserID, action, IAMConditionEvaluationContext{})
}

func (s *DatasetAuthorizationService) CheckScopeActionWithConditions(ctx context.Context, tenantID, actorUserID int64, action string, eval IAMConditionEvaluationContext) error {
	user, err := s.openFGAUserForID(ctx, actorUserID)
	if err != nil {
		return err
	}
	if err := s.EnsureScopeManagerTuples(ctx, tenantID, actorUserID); err != nil {
		return err
	}
	scope, err := s.ensureScope(ctx, tenantID)
	if err != nil {
		return err
	}
	if err := s.check(ctx, user, action, openFGADataScope(scope.PublicID.String())); err != nil {
		return err
	}
	if err := s.checkBoundary(ctx, tenantID, actorUserID, DataResourceScope, "", action); err != nil {
		return err
	}
	return s.checkIAMGroupConditions(ctx, tenantID, actorUserID, DataResourceScope, "", action, eval)
}

func (s *DatasetAuthorizationService) FilterResourcePublicIDs(ctx context.Context, actorUserID int64, resourceType, action string, publicIDs []string) (map[string]bool, error) {
	allowed := make(map[string]bool, len(publicIDs))
	if len(publicIDs) == 0 {
		return allowed, nil
	}
	user, err := s.openFGAUserForID(ctx, actorUserID)
	if err != nil {
		return nil, err
	}
	tuples := make([]OpenFGATuple, 0, len(publicIDs))
	index := make([]string, 0, len(publicIDs))
	for _, publicID := range publicIDs {
		if strings.TrimSpace(publicID) == "" {
			continue
		}
		tuples = append(tuples, OpenFGATuple{User: user, Relation: action, Object: openFGADataResource(resourceType, publicID)})
		index = append(index, publicID)
	}
	checks, err := s.batchCheck(ctx, tuples)
	if err != nil {
		return nil, err
	}
	for i, ok := range checks {
		if ok {
			publicID := index[i]
			tenantID, err := s.dataResourceTenantID(ctx, resourceType, publicID)
			if err != nil {
				return nil, err
			}
			if s.boundaryAllows(ctx, tenantID, actorUserID, resourceType, publicID, action) {
				allowed[publicID] = true
			}
		}
	}
	return allowed, nil
}

func (s *DatasetAuthorizationService) EnsureResourceOwnerTuples(ctx context.Context, tenantID, ownerUserID int64, resourceType, resourcePublicID string) error {
	scope, err := s.ensureScope(ctx, tenantID)
	if err != nil {
		return err
	}
	tuples := []OpenFGATuple{
		{User: openFGADataScope(scope.PublicID.String()), Relation: "scope", Object: openFGADataResource(resourceType, resourcePublicID)},
	}
	if ownerUserID > 0 {
		user, err := s.openFGAUserForID(ctx, ownerUserID)
		if err != nil {
			return err
		}
		tuples = append(tuples, OpenFGATuple{User: user, Relation: "owner", Object: openFGADataResource(resourceType, resourcePublicID)})
	}
	return s.writeTuples(ctx, tuples)
}

func (s *DatasetAuthorizationService) EnsureScopeManagerTuples(ctx context.Context, tenantID, actorUserID int64) error {
	scope, err := s.ensureScope(ctx, tenantID)
	if err != nil {
		return err
	}
	members, err := s.listTenantScopeManagers(ctx, tenantID)
	if err != nil {
		return err
	}
	return s.writeTuples(ctx, dataScopeManagerTuples(scope.PublicID.String(), members))
}

func (s *DatasetAuthorizationService) RepairTenantTuples(ctx context.Context, tenantID, actorUserID int64) error {
	if err := s.EnsureScopeManagerTuples(ctx, tenantID, actorUserID); err != nil {
		return err
	}
	rows, err := s.queries.ListTenantDataResourcesForPermissionBackfill(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("list tenant data resources for permission backfill: %w", err)
	}
	for _, row := range rows {
		ownerID := actorUserID
		if row.CreatedByUserID.Valid {
			ownerID = row.CreatedByUserID.Int64
		}
		if err := s.EnsureResourceOwnerTuples(ctx, tenantID, ownerID, row.ResourceType, row.PublicID.String()); err != nil {
			return err
		}
	}
	return nil
}

func (s *DatasetAuthorizationService) OpenFGADrift(ctx context.Context, tenantID int64) (DriveOpenFGASyncResult, error) {
	return s.openFGASync(ctx, tenantID, true)
}

func (s *DatasetAuthorizationService) RepairOpenFGASync(ctx context.Context, tenantID, actorUserID int64) (DriveOpenFGASyncResult, error) {
	return s.openFGASync(ctx, tenantID, false)
}

func (s *DatasetAuthorizationService) openFGASync(ctx context.Context, tenantID int64, dryRun bool) (DriveOpenFGASyncResult, error) {
	result := DriveOpenFGASyncResult{DryRun: dryRun}
	if err := s.ensureReady(); err != nil {
		return result, err
	}
	tuples, err := s.expectedDataAccessTuples(ctx, tenantID)
	if err != nil {
		return result, err
	}
	for _, expected := range tuples {
		item := DriveOpenFGASyncItem{Kind: expected.Kind, PublicID: expected.PublicID, Status: expected.Status}
		if ok, err := s.client.Check(ctx, expected.Tuple, s.currentTimeContext()); err == nil && ok {
			item.Action = "ok"
			result.Items = append(result.Items, item)
			continue
		}
		item.Action = "write"
		if dryRun {
			result.Items = append(result.Items, item)
			continue
		}
		if err := s.writeTuples(ctx, []OpenFGATuple{expected.Tuple}); err != nil {
			item.Error = err.Error()
			result.Items = append(result.Items, item)
			continue
		}
		if expected.BindingID > 0 {
			_, _ = s.pool.Exec(ctx, `UPDATE iam_group_bindings SET status = 'active', sync_error = '', synced_at = now(), updated_at = now() WHERE id = $1 AND scope_tenant_id = $2 AND status = 'pending_sync'`, expected.BindingID, tenantID)
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

func (s *DatasetAuthorizationService) expectedDataAccessTuples(ctx context.Context, tenantID int64) ([]dataAccessExpectedTuple, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("dataset authorization service is not configured")
	}
	items := make([]dataAccessExpectedTuple, 0)
	scope, err := s.ensureScope(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	scopeObject := openFGADataScope(scope.PublicID.String())

	resourceRows, err := s.pool.Query(ctx, `
SELECT 'dataset', public_id::text
FROM datasets
WHERE tenant_id = $1
  AND deleted_at IS NULL
UNION ALL
SELECT 'work_table', public_id::text
FROM dataset_work_tables
WHERE tenant_id = $1
  AND dropped_at IS NULL
UNION ALL
SELECT 'data_pipeline', public_id::text
FROM data_pipelines
WHERE tenant_id = $1
  AND archived_at IS NULL
ORDER BY 1, 2`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list data access resources for drift: %w", err)
	}
	defer resourceRows.Close()
	for resourceRows.Next() {
		var resourceType, resourcePublicID string
		if err := resourceRows.Scan(&resourceType, &resourcePublicID); err != nil {
			return nil, err
		}
		items = append(items, dataAccessExpectedTuple{
			Kind:     "data_scope_resource",
			PublicID: resourceType + ":" + resourcePublicID,
			Status:   "active",
			Tuple:    OpenFGATuple{User: scopeObject, Relation: "scope", Object: openFGADataResource(resourceType, resourcePublicID)},
		})
	}
	if err := resourceRows.Err(); err != nil {
		return nil, err
	}

	grantRows, err := s.pool.Query(ctx, `
SELECT g.id,
       g.resource_type,
       COALESCE(g.resource_public_id::text, ''),
       u.public_id::text,
       g.action
FROM dataset_permission_grants g
JOIN users u ON u.id = g.subject_user_id AND u.deactivated_at IS NULL
WHERE g.tenant_id = $1
  AND g.subject_type = 'user'
  AND g.revoked_at IS NULL
ORDER BY g.id`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list data access grants for drift: %w", err)
	}
	defer grantRows.Close()
	for grantRows.Next() {
		var grantID int64
		var resourceType, resourcePublicID, subjectPublicID, action string
		if err := grantRows.Scan(&grantID, &resourceType, &resourcePublicID, &subjectPublicID, &action); err != nil {
			return nil, err
		}
		items = append(items, dataAccessGrantExpectedTuples(grantID, resourceType, resourcePublicID, "user", subjectPublicID, action, scope.PublicID.String(), nil, "")...)
	}
	if err := grantRows.Err(); err != nil {
		return nil, err
	}

	bindingRows, err := s.pool.Query(ctx, `
SELECT b.id,
       b.public_id::text,
       b.status,
       b.scope_type,
       ig.public_id::text,
       COALESCE(tas.public_id::text, d.public_id::text, wt.public_id::text, dp.public_id::text, ''),
       b.role_code,
       b.expires_at
FROM iam_group_bindings b
JOIN iam_groups ig ON ig.id = b.group_id AND ig.deleted_at IS NULL
LEFT JOIN tenant_data_access_scopes tas ON b.scope_type = 'data_scope' AND tas.tenant_id = b.scope_tenant_id
LEFT JOIN datasets d ON b.scope_type = 'dataset' AND d.id = b.scope_resource_id AND d.tenant_id = b.scope_tenant_id AND d.deleted_at IS NULL
LEFT JOIN dataset_work_tables wt ON b.scope_type = 'work_table' AND wt.id = b.scope_resource_id AND wt.tenant_id = b.scope_tenant_id AND wt.dropped_at IS NULL
LEFT JOIN data_pipelines dp ON b.scope_type = 'data_pipeline' AND dp.id = b.scope_resource_id AND dp.tenant_id = b.scope_tenant_id AND dp.archived_at IS NULL
WHERE b.scope_tenant_id = $1
  AND b.scope_type IN ('data_scope', 'dataset', 'work_table', 'data_pipeline')
  AND b.status IN ('active', 'pending_sync')
ORDER BY b.id`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list iam data access bindings for drift: %w", err)
	}
	defer bindingRows.Close()
	for bindingRows.Next() {
		var bindingID int64
		var bindingPublicID, status, scopeType, groupPublicID, resourcePublicID, action string
		var expiresAt pgtype.Timestamptz
		if err := bindingRows.Scan(&bindingID, &bindingPublicID, &status, &scopeType, &groupPublicID, &resourcePublicID, &action, &expiresAt); err != nil {
			return nil, err
		}
		resourceType := dataAccessResourceType(scopeType)
		if resourceType != DataResourceScope && strings.TrimSpace(resourcePublicID) == "" {
			continue
		}
		for _, item := range dataAccessGrantExpectedTuples(bindingID, resourceType, resourcePublicID, "group", groupPublicID, action, scope.PublicID.String(), timePtrFromTimestamptz(expiresAt), bindingPublicID) {
			item.Kind = "iam_group_data_access_binding"
			item.Status = status
			item.BindingID = bindingID
			item.GroupPublicID = groupPublicID
			item.ExpiresAt = timePtrFromTimestamptz(expiresAt)
			items = append(items, item)
		}
	}
	if err := bindingRows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func dataAccessGrantExpectedTuples(id int64, resourceType, resourcePublicID, subjectType, subjectPublicID, action, scopePublicID string, expiresAt *time.Time, publicID string) []dataAccessExpectedTuple {
	relations, err := relationsForDataAction(resourceType, action)
	if err != nil {
		return nil
	}
	object := openFGADataResource(resourceType, resourcePublicID)
	if resourceType == DataResourceScope {
		object = openFGADataScope(scopePublicID)
	}
	user := openFGAUser(subjectPublicID)
	if subjectType == "group" {
		user = openFGADataGroupMember(subjectPublicID)
	}
	if publicID == "" {
		publicID = fmt.Sprintf("%d", id)
	}
	items := make([]dataAccessExpectedTuple, 0, len(relations))
	for _, relation := range relations {
		items = append(items, dataAccessExpectedTuple{
			Kind:             "dataset_permission_grant",
			PublicID:         publicID + ":" + relation,
			Status:           "active",
			Tuple:            tupleWithExpiry(OpenFGATuple{User: user, Relation: relation, Object: object}, expiresAt),
			ResourceType:     resourceType,
			ResourcePublicID: resourcePublicID,
			Action:           action,
		})
	}
	return items
}

func (s *DatasetAuthorizationService) ListPermissionGrants(ctx context.Context, tenantID int64, resourceType, resourcePublicID string) ([]DatasetPermissionGrant, error) {
	if err := validateDataResourceTarget(resourceType, resourcePublicID); err != nil {
		return nil, err
	}
	rows, err := s.queries.ListDatasetPermissionGrants(ctx, db.ListDatasetPermissionGrantsParams{
		TenantID:         tenantID,
		ResourceType:     resourceType,
		ResourcePublicID: pgDataPermissionUUID(resourcePublicID, resourceType != DataResourceScope),
	})
	if err != nil {
		return nil, fmt.Errorf("list dataset permission grants: %w", err)
	}
	items := make([]DatasetPermissionGrant, 0, len(rows))
	for _, row := range rows {
		items = append(items, datasetPermissionGrantFromDB(row))
	}
	return items, nil
}

func (s *DatasetAuthorizationService) PutPermissionGrants(ctx context.Context, tenantID, actorUserID int64, resourceType, resourcePublicID, subjectType, subjectPublicID string, actions []string) error {
	if err := validateDataResourceTarget(resourceType, resourcePublicID); err != nil {
		return err
	}
	user, subjectUserID, err := s.openFGAUserSubjectWithID(ctx, subjectType, subjectPublicID)
	if err != nil {
		return err
	}
	object := openFGADataResource(resourceType, resourcePublicID)
	if resourceType == DataResourceScope {
		scope, err := s.ensureScope(ctx, tenantID)
		if err != nil {
			return err
		}
		object = openFGADataScope(scope.PublicID.String())
	}
	existing, err := s.ListPermissionGrants(ctx, tenantID, resourceType, resourcePublicID)
	if err != nil {
		return err
	}
	deleteTuples := make([]OpenFGATuple, 0)
	for _, grant := range existing {
		if grant.SubjectType != strings.TrimSpace(subjectType) {
			continue
		}
		if subjectUserID.Valid && (grant.SubjectUserID == nil || *grant.SubjectUserID != subjectUserID.Int64) {
			continue
		}
		relations, err := relationsForDataAction(resourceType, grant.Action)
		if err != nil {
			return err
		}
		for _, relation := range relations {
			deleteTuples = append(deleteTuples, OpenFGATuple{User: user, Relation: relation, Object: object})
		}
	}
	if err := s.deleteTuples(ctx, deleteTuples); err != nil {
		return err
	}
	if err := s.queries.RevokeDatasetPermissionGrantsForSubject(ctx, db.RevokeDatasetPermissionGrantsForSubjectParams{
		TenantID: tenantID, ResourceType: resourceType, ResourcePublicID: pgDataPermissionUUID(resourcePublicID, resourceType != DataResourceScope), SubjectUserID: subjectUserID,
	}); err != nil {
		return fmt.Errorf("revoke dataset permission grants: %w", err)
	}
	tuples := make([]OpenFGATuple, 0, len(actions))
	for _, action := range actions {
		relations, err := relationsForDataAction(resourceType, action)
		if err != nil {
			return err
		}
		if _, err := s.queries.CreateDatasetPermissionGrant(ctx, db.CreateDatasetPermissionGrantParams{
			TenantID: tenantID, ResourceType: resourceType, ResourcePublicID: pgDataPermissionUUID(resourcePublicID, resourceType != DataResourceScope), SubjectUserID: subjectUserID, Action: action, CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: actorUserID > 0},
		}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("create dataset permission grant: %w", err)
		}
		for _, relation := range relations {
			tuples = append(tuples, OpenFGATuple{User: user, Relation: relation, Object: object})
		}
	}
	return s.writeTuples(ctx, tuples)
}

func (s *DatasetAuthorizationService) GrantGroupPermission(ctx context.Context, tenantID int64, subjectGroupPublicID, resourceType, resourcePublicID, action string, expiresAt *time.Time) error {
	if err := validateDataResourceTarget(resourceType, resourcePublicID); err != nil {
		return err
	}
	object := openFGADataResource(resourceType, resourcePublicID)
	if resourceType == DataResourceScope {
		scope, err := s.ensureScope(ctx, tenantID)
		if err != nil {
			return err
		}
		object = openFGADataScope(scope.PublicID.String())
	}
	relations, err := relationsForDataAction(resourceType, action)
	if err != nil {
		return err
	}
	tuples := make([]OpenFGATuple, 0, len(relations))
	for _, relation := range relations {
		tuples = append(tuples, tupleWithExpiry(OpenFGATuple{User: openFGADataGroupMember(subjectGroupPublicID), Relation: relation, Object: object}, expiresAt))
	}
	return s.writeTuples(ctx, tuples)
}

func (s *DatasetAuthorizationService) RevokeGroupPermission(ctx context.Context, tenantID int64, subjectGroupPublicID, resourceType, resourcePublicID, action string) error {
	if err := validateDataResourceTarget(resourceType, resourcePublicID); err != nil {
		return err
	}
	object := openFGADataResource(resourceType, resourcePublicID)
	if resourceType == DataResourceScope {
		scope, err := s.ensureScope(ctx, tenantID)
		if err != nil {
			return err
		}
		object = openFGADataScope(scope.PublicID.String())
	}
	relations, err := relationsForDataAction(resourceType, action)
	if err != nil {
		return err
	}
	tuples := make([]OpenFGATuple, 0, len(relations))
	for _, relation := range relations {
		tuples = append(tuples, OpenFGATuple{User: openFGADataGroupMember(subjectGroupPublicID), Relation: relation, Object: object})
	}
	if err := s.deleteTuples(ctx, tuples); err != nil {
		return err
	}
	return nil
}

func (s *DatasetAuthorizationService) WritePermissionTuples(ctx context.Context, tenantID int64, resourceType, resourcePublicID, subjectType, subjectPublicID string, actions []string) error {
	return s.PutPermissionGrants(ctx, tenantID, 0, resourceType, resourcePublicID, subjectType, subjectPublicID, actions)
}

func (s *DatasetAuthorizationService) ensureScope(ctx context.Context, tenantID int64) (db.TenantDataAccessScope, error) {
	if s == nil || s.queries == nil {
		return db.TenantDataAccessScope{}, fmt.Errorf("dataset authorization service is not configured")
	}
	scope, err := s.queries.EnsureTenantDataAccessScope(ctx, tenantID)
	if err != nil {
		return db.TenantDataAccessScope{}, fmt.Errorf("ensure tenant data access scope: %w", err)
	}
	return scope, nil
}

func (s *DatasetAuthorizationService) listTenantScopeManagers(ctx context.Context, tenantID int64) ([]DatasetScopeManager, error) {
	rows, err := s.pool.Query(ctx, `
SELECT u.id, u.public_id::text, u.email, u.display_name
FROM tenant_memberships tm
JOIN roles r ON r.id = tm.role_id AND r.code = 'tenant_admin'
JOIN users u ON u.id = tm.user_id AND u.deactivated_at IS NULL
WHERE tm.tenant_id = $1
  AND tm.active = true
ORDER BY u.display_name, u.email, u.id`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list tenant data scope managers: %w", err)
	}
	defer rows.Close()

	items := make([]DatasetScopeManager, 0)
	for rows.Next() {
		var item DatasetScopeManager
		if err := rows.Scan(&item.UserID, &item.PublicID, &item.Email, &item.DisplayName); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *DatasetAuthorizationService) openFGAUserForID(ctx context.Context, userID int64) (string, error) {
	if userID <= 0 || s == nil || s.queries == nil {
		return "", ErrDataPermissionDenied
	}
	user, err := s.queries.GetUserByID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrDataPermissionDenied
	}
	if err != nil {
		return "", fmt.Errorf("load data permission actor: %w", err)
	}
	return openFGAUser(user.PublicID.String()), nil
}

func (s *DatasetAuthorizationService) openFGASubject(ctx context.Context, subjectType, subjectPublicID string) (string, error) {
	subject, _, err := s.openFGAUserSubjectWithID(ctx, subjectType, subjectPublicID)
	return subject, err
}

func (s *DatasetAuthorizationService) openFGAUserSubjectWithID(ctx context.Context, subjectType, subjectPublicID string) (string, pgtype.Int8, error) {
	if strings.TrimSpace(subjectType) != "user" {
		return "", pgtype.Int8{}, ErrInvalidDatasetInput
	}
	parsed, err := uuid.Parse(strings.TrimSpace(subjectPublicID))
	if err != nil {
		return "", pgtype.Int8{}, ErrInvalidDatasetInput
	}
	user, err := s.queries.GetUserByPublicID(ctx, parsed)
	if err != nil || user.ID <= 0 {
		return "", pgtype.Int8{}, ErrDatasetNotFound
	}
	return openFGAUser(user.PublicID.String()), pgtype.Int8{Int64: user.ID, Valid: true}, nil
}

func (s *DatasetAuthorizationService) check(ctx context.Context, user, relation, object string) error {
	if err := s.ensureReady(); err != nil {
		if !s.failClosed {
			return nil
		}
		return err
	}
	allowed, err := s.client.Check(ctx, OpenFGATuple{User: user, Relation: relation, Object: object}, s.currentTimeContext())
	if err != nil {
		if s.failClosed {
			return fmt.Errorf("%w: %v", ErrDataAuthzUnavailable, err)
		}
		return nil
	}
	if !allowed {
		return ErrDataPermissionDenied
	}
	return nil
}

func (s *DatasetAuthorizationService) checkBoundary(ctx context.Context, tenantID, actorUserID int64, resourceType, resourcePublicID, action string) error {
	if s == nil || s.boundary == nil {
		return nil
	}
	decision, err := s.boundary.Evaluate(ctx, tenantID, actorUserID, resourceType, resourcePublicID, action)
	if err != nil {
		return err
	}
	if !decision.Allowed {
		return ErrDataPermissionDenied
	}
	return nil
}

func (s *DatasetAuthorizationService) boundaryAllows(ctx context.Context, tenantID, actorUserID int64, resourceType, resourcePublicID, action string) bool {
	return s.checkBoundary(ctx, tenantID, actorUserID, resourceType, resourcePublicID, action) == nil
}

func (s *DatasetAuthorizationService) checkIAMGroupConditions(ctx context.Context, tenantID, actorUserID int64, resourceType, resourcePublicID, action string, eval IAMConditionEvaluationContext) error {
	if s == nil || s.pool == nil {
		return nil
	}
	if ok, err := s.hasDirectDataGrant(ctx, tenantID, actorUserID, resourceType, resourcePublicID, action); err != nil {
		return err
	} else if ok {
		return nil
	}
	grants, err := listMatchingIAMGroupConditionalGrants(ctx, s.pool, tenantID, actorUserID, resourceType, resourcePublicID, action)
	if err != nil {
		return err
	}
	if len(grants) == 0 {
		return nil
	}
	attrs, err := iamResourceAttributes(ctx, s.pool, tenantID, resourceType, resourcePublicID)
	if err != nil {
		return err
	}
	conditions := make([]IAMPolicyConditions, 0, len(grants))
	for _, grant := range grants {
		conditions = append(conditions, grant.Conditions)
	}
	if eval.Now.IsZero() {
		eval.Now = time.Now().UTC()
	}
	if eval.ClientIP == "" {
		requestEval := iamConditionContextFromRequest(ctx, eval.Now, eval.StepUpSatisfied, eval.TriggerKind, attrs)
		eval.ClientIP = requestEval.ClientIP
		if !eval.StepUpSatisfied {
			eval.StepUpSatisfied = requestEval.StepUpSatisfied
		}
	}
	eval.ResourceAttributes = attrs
	if iamPolicyConditionsPassAny(conditions, eval) {
		return nil
	}
	return ErrDataPermissionDenied
}

func (s *DatasetAuthorizationService) hasDirectDataGrant(ctx context.Context, tenantID, actorUserID int64, resourceType, resourcePublicID, action string) (bool, error) {
	if resourceType == DataResourceScope {
		var ok bool
		err := s.pool.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1
  FROM dataset_permission_grants g
  WHERE g.tenant_id = $1
    AND g.subject_type = 'user'
    AND g.subject_user_id = $2
    AND g.resource_type = 'data_scope'
    AND g.revoked_at IS NULL
    AND (g.action = $3 OR g.action = 'can_manage_permissions')
)`, tenantID, actorUserID, action).Scan(&ok)
		return ok, err
	}
	var ok bool
	err := s.pool.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1
  FROM dataset_permission_grants g
  WHERE g.tenant_id = $1
    AND g.subject_type = 'user'
    AND g.subject_user_id = $2
    AND g.resource_type = $3
    AND g.resource_public_id = $4
    AND g.revoked_at IS NULL
    AND (g.action = $5 OR g.action = 'can_manage_permissions' OR (g.action = 'can_query' AND $5 = 'can_export'))
)`, tenantID, actorUserID, resourceType, uuidMust(resourcePublicID), action).Scan(&ok)
	return ok, err
}

func (s *DatasetAuthorizationService) dataResourceTenantID(ctx context.Context, resourceType, resourcePublicID string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, ErrDataAuthzUnavailable
	}
	parsed, err := uuid.Parse(strings.TrimSpace(resourcePublicID))
	if err != nil {
		return 0, ErrDataPermissionDenied
	}
	query := ""
	switch resourceType {
	case DataResourceDataset:
		query = `SELECT tenant_id FROM datasets WHERE public_id = $1 AND deleted_at IS NULL`
	case DataResourceWorkTable:
		query = `SELECT tenant_id FROM dataset_work_tables WHERE public_id = $1 AND dropped_at IS NULL`
	case DataResourceDataPipeline:
		query = `SELECT tenant_id FROM data_pipelines WHERE public_id = $1 AND archived_at IS NULL`
	default:
		return 0, ErrDataPermissionDenied
	}
	var tenantID int64
	if err := s.pool.QueryRow(ctx, query, parsed).Scan(&tenantID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrDataPermissionDenied
		}
		return 0, fmt.Errorf("load data resource tenant: %w", err)
	}
	return tenantID, nil
}

func (s *DatasetAuthorizationService) batchCheck(ctx context.Context, tuples []OpenFGATuple) ([]bool, error) {
	if len(tuples) == 0 {
		return nil, nil
	}
	if err := s.ensureReady(); err != nil {
		if !s.failClosed {
			return make([]bool, len(tuples)), nil
		}
		return nil, err
	}
	allowed, err := s.client.BatchCheck(ctx, tuples, s.currentTimeContext())
	if err != nil {
		if s.failClosed {
			return nil, fmt.Errorf("%w: %v", ErrDataAuthzUnavailable, err)
		}
		return make([]bool, len(tuples)), nil
	}
	return allowed, nil
}

func (s *DatasetAuthorizationService) currentTimeContext() map[string]any {
	return map[string]any{"current_time": time.Now().UTC()}
}

func (s *DatasetAuthorizationService) writeTuples(ctx context.Context, tuples []OpenFGATuple) error {
	if len(tuples) == 0 {
		return nil
	}
	if err := s.ensureReady(); err != nil {
		if !s.failClosed {
			return nil
		}
		return err
	}
	if err := s.client.WriteTuples(ctx, tuples); err != nil && s.failClosed {
		return fmt.Errorf("%w: %v", ErrDataAuthzUnavailable, err)
	}
	return nil
}

func (s *DatasetAuthorizationService) deleteTuples(ctx context.Context, tuples []OpenFGATuple) error {
	if len(tuples) == 0 {
		return nil
	}
	if err := s.ensureReady(); err != nil {
		if !s.failClosed {
			return nil
		}
		return err
	}
	if err := s.client.DeleteTuples(ctx, tuples); err != nil && s.failClosed {
		return fmt.Errorf("%w: %v", ErrDataAuthzUnavailable, err)
	}
	return nil
}

func (s *DatasetAuthorizationService) ensureReady() error {
	if s == nil || !s.enabled || s.client == nil {
		return ErrDataAuthzUnavailable
	}
	return nil
}

func relationForDataAction(resourceType, action string) (string, error) {
	relations, err := relationsForDataAction(resourceType, action)
	if err != nil {
		return "", err
	}
	if len(relations) != 1 {
		return "", ErrInvalidDatasetInput
	}
	return relations[0], nil
}

func relationsForDataAction(resourceType, action string) ([]string, error) {
	if resourceType == DataResourceScope && action == DataActionView {
		return []string{"dataset_viewer", "work_table_viewer", "pipeline_viewer"}, nil
	}
	switch action {
	case DataActionView:
		return []string{"viewer"}, nil
	case DataActionUpdate, DataActionSaveVersion:
		return []string{"updater"}, nil
	case DataActionDelete:
		return []string{"deleter"}, nil
	case DataActionManagePermissions:
		return []string{"permission_manager"}, nil
	case DataActionPreview:
		return []string{"viewer"}, nil
	case DataActionQuery:
		return []string{"query_runner"}, nil
	case DataActionExport:
		return []string{"exporter"}, nil
	case DataActionCreateDataset:
		return []string{"dataset_creator"}, nil
	case DataActionCreateWorkTable:
		return []string{"work_table_creator"}, nil
	case DataActionCreatePipeline:
		return []string{"pipeline_creator"}, nil
	case DataActionPublishVersion:
		return []string{"publisher"}, nil
	case DataActionRun:
		return []string{"runner"}, nil
	case DataActionManageSchedule:
		return []string{"scheduler"}, nil
	default:
		return nil, ErrInvalidDatasetInput
	}
}

func openFGADataResource(resourceType, publicID string) string {
	return openFGAObject(resourceType, publicID)
}

func openFGADataScope(publicID string) string {
	return openFGAObject(DataResourceScope, publicID)
}

func openFGADataGroup(publicID string) string {
	return openFGAGroup(publicID)
}

func openFGADataGroupMember(publicID string) string {
	return openFGADataGroup(publicID) + "#member"
}

func dataScopeManagerTuples(scopePublicID string, members []DatasetScopeManager) []OpenFGATuple {
	scope := openFGADataScope(scopePublicID)
	tuples := make([]OpenFGATuple, 0, len(members)*4)
	for _, member := range members {
		if strings.TrimSpace(member.PublicID) == "" {
			continue
		}
		user := openFGAUser(member.PublicID)
		tuples = append(tuples,
			OpenFGATuple{User: user, Relation: "owner", Object: scope},
			OpenFGATuple{User: user, Relation: "dataset_creator", Object: scope},
			OpenFGATuple{User: user, Relation: "work_table_creator", Object: scope},
			OpenFGATuple{User: user, Relation: "pipeline_creator", Object: scope},
		)
	}
	return tuples
}

func validateDataResourceTarget(resourceType, resourcePublicID string) error {
	switch resourceType {
	case DataResourceScope:
		return nil
	case DataResourceDataset, DataResourceWorkTable, DataResourceDataPipeline:
		if _, err := uuid.Parse(strings.TrimSpace(resourcePublicID)); err != nil {
			return ErrInvalidDatasetInput
		}
		return nil
	default:
		return ErrInvalidDatasetInput
	}
}

func pgDataPermissionUUID(value string, valid bool) pgtype.UUID {
	if !valid {
		return pgtype.UUID{}
	}
	parsed, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: parsed, Valid: true}
}

func pgTextString(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func datasetPermissionGrantFromDB(row db.ListDatasetPermissionGrantsRow) DatasetPermissionGrant {
	item := DatasetPermissionGrant{
		ID:                  row.ID,
		ResourceType:        row.ResourceType,
		ResourcePublicID:    dataPermissionUUIDString(row.ResourcePublicID),
		SubjectType:         row.SubjectType,
		SubjectUserID:       optionalPgInt8(row.SubjectUserID),
		SubjectUserPublicID: dataPermissionUUIDString(row.SubjectUserPublicID),
		SubjectUserEmail:    pgTextString(row.SubjectUserEmail),
		SubjectUserName:     pgTextString(row.SubjectUserDisplayName),
		Action:              row.Action,
		CreatedByUserID:     optionalPgInt8(row.CreatedByUserID),
		CreatedAt:           row.CreatedAt,
	}
	return item
}

func dataPermissionUUIDString(value pgtype.UUID) string {
	if !value.Valid {
		return ""
	}
	return uuid.UUID(value.Bytes).String()
}
