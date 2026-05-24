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

	datasetManagersSystemKey = "dataset_managers"
)

var (
	ErrDataPermissionDenied = errors.New("data resource permission denied")
	ErrDataAuthzUnavailable = errors.New("data resource authorization unavailable")
)

type DatasetPermissionGroup struct {
	ID              int64
	PublicID        string
	TenantID        int64
	Name            string
	Description     string
	SystemKey       string
	CreatedByUserID *int64
	CreatedAt       pgtype.Timestamptz
	UpdatedAt       pgtype.Timestamptz
}

type DatasetPermissionGroupMember struct {
	UserID      int64
	PublicID    string
	Email       string
	DisplayName string
	ExpiresAt   *time.Time
	CreatedAt   pgtype.Timestamptz
}

type DatasetPermissionGrant struct {
	ID                   int64
	ResourceType         string
	ResourcePublicID     string
	SubjectType          string
	SubjectUserID        *int64
	SubjectUserPublicID  string
	SubjectUserEmail     string
	SubjectUserName      string
	SubjectGroupID       *int64
	SubjectGroupPublicID string
	SubjectGroupName     string
	Action               string
	CreatedByUserID      *int64
	CreatedAt            pgtype.Timestamptz
}

type dataAccessExpectedTuple struct {
	Kind                       string
	PublicID                   string
	Status                     string
	Tuple                      OpenFGATuple
	BindingID                  int64
	DatasetPermissionGroupID   int64
	DatasetPermissionGroupName string
	ResourceType               string
	ResourcePublicID           string
	Action                     string
	ExpiresAt                  *time.Time
}

type DatasetAuthorizationService struct {
	pool       *pgxpool.Pool
	queries    *db.Queries
	client     OpenFGAClient
	enabled    bool
	failClosed bool
}

func NewDatasetAuthorizationService(pool *pgxpool.Pool, queries *db.Queries, client OpenFGAClient, enabled, failClosed bool) *DatasetAuthorizationService {
	return &DatasetAuthorizationService{pool: pool, queries: queries, client: client, enabled: enabled, failClosed: failClosed}
}

func (s *DatasetAuthorizationService) CheckResourceAction(ctx context.Context, tenantID, actorUserID int64, resourceType, resourcePublicID, action string) error {
	if strings.TrimSpace(resourcePublicID) == "" {
		return ErrDataPermissionDenied
	}
	user, err := s.openFGAUserForID(ctx, actorUserID)
	if err != nil {
		return err
	}
	return s.check(ctx, user, action, openFGADataResource(resourceType, resourcePublicID))
}

func (s *DatasetAuthorizationService) CheckScopeAction(ctx context.Context, tenantID, actorUserID int64, action string) error {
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
	return s.check(ctx, user, action, openFGADataScope(scope.PublicID.String()))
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
			allowed[index[i]] = true
		}
	}
	return allowed, nil
}

func (s *DatasetAuthorizationService) EnsureResourceOwnerTuples(ctx context.Context, tenantID, ownerUserID int64, resourceType, resourcePublicID string) error {
	scope, err := s.ensureScope(ctx, tenantID)
	if err != nil {
		return err
	}
	managers, err := s.ensureManagersGroup(ctx, tenantID, ownerUserID)
	if err != nil {
		return err
	}
	tuples := []OpenFGATuple{
		{User: openFGADataScope(scope.PublicID.String()), Relation: "scope", Object: openFGADataResource(resourceType, resourcePublicID)},
		{User: openFGADataGroupMember(managers.PublicID.String()), Relation: "owner", Object: openFGADataResource(resourceType, resourcePublicID)},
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
	managers, err := s.ensureManagersGroup(ctx, tenantID, actorUserID)
	if err != nil {
		return err
	}
	if err := s.queries.AddTenantAdminsToDatasetManagersGroup(ctx, db.AddTenantAdminsToDatasetManagersGroupParams{
		GroupID:       managers.ID,
		TenantID:      tenantID,
		AddedByUserID: pgtype.Int8{Int64: actorUserID, Valid: actorUserID > 0},
	}); err != nil {
		return fmt.Errorf("add tenant admins to dataset managers group: %w", err)
	}
	members, err := s.listGroupMembers(ctx, managers.ID)
	if err != nil {
		return err
	}
	return s.writeTuples(ctx, dataScopeManagerTuples(scope.PublicID.String(), managers.PublicID.String(), members))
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

func (s *DatasetAuthorizationService) ListGroups(ctx context.Context, tenantID int64, limit int32) ([]DatasetPermissionGroup, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	if err := s.RepairTenantTuples(ctx, tenantID, 0); err != nil {
		return nil, err
	}
	rows, err := s.queries.ListDatasetPermissionGroups(ctx, db.ListDatasetPermissionGroupsParams{TenantID: tenantID, LimitCount: limit})
	if err != nil {
		return nil, fmt.Errorf("list dataset permission groups: %w", err)
	}
	items := make([]DatasetPermissionGroup, 0, len(rows))
	for _, row := range rows {
		items = append(items, datasetPermissionGroupFromDB(row))
	}
	return items, nil
}

func (s *DatasetAuthorizationService) CreateGroup(ctx context.Context, tenantID, actorUserID int64, name, description string) (DatasetPermissionGroup, error) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" {
		return DatasetPermissionGroup{}, ErrInvalidDatasetInput
	}
	row, err := s.queries.CreateDatasetPermissionGroup(ctx, db.CreateDatasetPermissionGroupParams{
		TenantID:        tenantID,
		Name:            name,
		Description:     description,
		CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: actorUserID > 0},
	})
	if err != nil {
		return DatasetPermissionGroup{}, fmt.Errorf("create dataset permission group: %w", err)
	}
	group := datasetPermissionGroupFromDB(row)
	if _, err := s.ensureDatasetIAMGroup(ctx, group, actorUserID); err != nil {
		return DatasetPermissionGroup{}, err
	}
	return group, nil
}

func (s *DatasetAuthorizationService) EnsureIAMGroup(ctx context.Context, tenantID, actorUserID, iamGroupID int64, iamGroupPublicID, iamGroupName string) (DatasetPermissionGroup, error) {
	name := strings.TrimSpace(iamGroupName)
	if name == "" {
		name = strings.TrimSpace(iamGroupPublicID)
	}
	row, err := s.queries.EnsureIAMDatasetPermissionGroup(ctx, db.EnsureIAMDatasetPermissionGroupParams{
		TenantID:        tenantID,
		Name:            "IAM: " + name,
		Description:     "System-managed Data Access group synced from IAM group " + strings.TrimSpace(iamGroupPublicID) + ".",
		SystemKey:       textFromString("iam_group:" + strings.TrimSpace(iamGroupPublicID)),
		CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: actorUserID > 0},
	})
	if err != nil {
		return DatasetPermissionGroup{}, fmt.Errorf("ensure iam dataset permission group: %w", err)
	}
	group := datasetPermissionGroupFromDB(row)
	if _, err := s.ensureDatasetIAMGroup(ctx, group, actorUserID); err != nil {
		return DatasetPermissionGroup{}, err
	}
	existingMembers, err := s.listGroupMembers(ctx, row.ID)
	if err != nil {
		return DatasetPermissionGroup{}, err
	}
	if err := s.queries.SyncIAMGroupMembersToDatasetPermissionGroup(ctx, db.SyncIAMGroupMembersToDatasetPermissionGroupParams{
		IamGroupID:     iamGroupID,
		DatasetGroupID: row.ID,
		AddedByUserID:  pgtype.Int8{Int64: actorUserID, Valid: actorUserID > 0},
	}); err != nil {
		return DatasetPermissionGroup{}, fmt.Errorf("sync iam group members to dataset permission group: %w", err)
	}
	members, err := s.listGroupMembers(ctx, row.ID)
	if err != nil {
		return DatasetPermissionGroup{}, err
	}
	for _, member := range members {
		if err := s.syncDatasetIAMGroupMember(ctx, group, member.UserID, actorUserID, member.ExpiresAt, false); err != nil {
			return DatasetPermissionGroup{}, err
		}
	}
	tuples := make([]OpenFGATuple, 0, len(members))
	for _, member := range members {
		tuples = append(tuples, tupleWithExpiry(OpenFGATuple{User: openFGAUser(member.PublicID), Relation: "member", Object: openFGADataGroup(row.PublicID.String())}, member.ExpiresAt))
	}
	if err := s.writeTuples(ctx, tuples); err != nil {
		return DatasetPermissionGroup{}, err
	}
	current := make(map[string]struct{}, len(members))
	for _, member := range members {
		current[member.PublicID] = struct{}{}
	}
	deleteTuples := make([]OpenFGATuple, 0)
	for _, member := range existingMembers {
		if _, ok := current[member.PublicID]; ok {
			continue
		}
		deleteTuples = append(deleteTuples, OpenFGATuple{User: openFGAUser(member.PublicID), Relation: "member", Object: openFGADataGroup(row.PublicID.String())})
	}
	if err := s.deleteTuples(ctx, deleteTuples); err != nil {
		return DatasetPermissionGroup{}, err
	}
	return group, nil
}

func (s *DatasetAuthorizationService) GetGroup(ctx context.Context, tenantID int64, groupPublicID string) (DatasetPermissionGroup, []DatasetPermissionGroupMember, error) {
	group, err := s.getGroupRow(ctx, tenantID, groupPublicID)
	if err != nil {
		return DatasetPermissionGroup{}, nil, err
	}
	members, err := s.listGroupMembers(ctx, group.ID)
	if err != nil {
		return DatasetPermissionGroup{}, nil, err
	}
	return datasetPermissionGroupFromDB(group), members, nil
}

func (s *DatasetAuthorizationService) UpdateGroup(ctx context.Context, tenantID int64, groupPublicID, name, description string) (DatasetPermissionGroup, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(groupPublicID))
	if err != nil {
		return DatasetPermissionGroup{}, ErrDatasetNotFound
	}
	row, err := s.queries.UpdateDatasetPermissionGroup(ctx, db.UpdateDatasetPermissionGroupParams{
		TenantID: tenantID, PublicID: parsed, Name: strings.TrimSpace(name), Description: strings.TrimSpace(description),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return DatasetPermissionGroup{}, ErrDatasetNotFound
	}
	if err != nil {
		return DatasetPermissionGroup{}, fmt.Errorf("update dataset permission group: %w", err)
	}
	group := datasetPermissionGroupFromDB(row)
	if _, err := s.ensureDatasetIAMGroup(ctx, group, 0); err != nil {
		return DatasetPermissionGroup{}, err
	}
	return group, nil
}

func (s *DatasetAuthorizationService) AddGroupMember(ctx context.Context, tenantID, actorUserID int64, groupPublicID, userPublicID string) error {
	group, err := s.getGroupRow(ctx, tenantID, groupPublicID)
	if err != nil {
		return err
	}
	parsedUserID, err := uuid.Parse(strings.TrimSpace(userPublicID))
	if err != nil {
		return ErrInvalidDatasetInput
	}
	user, err := s.queries.GetUserByPublicID(ctx, parsedUserID)
	if err != nil {
		return ErrDatasetNotFound
	}
	if _, err := s.queries.AddDatasetPermissionGroupMember(ctx, db.AddDatasetPermissionGroupMemberParams{
		GroupID: group.ID, UserID: user.ID, AddedByUserID: pgtype.Int8{Int64: actorUserID, Valid: actorUserID > 0}, ExpiresAt: pgtype.Timestamptz{},
	}); err != nil {
		return fmt.Errorf("add dataset permission group member: %w", err)
	}
	if err := s.syncDatasetIAMGroupMember(ctx, datasetPermissionGroupFromDB(group), user.ID, actorUserID, nil, false); err != nil {
		return err
	}
	return s.writeTuples(ctx, []OpenFGATuple{{User: openFGAUser(user.PublicID.String()), Relation: "member", Object: openFGADataGroup(group.PublicID.String())}})
}

func (s *DatasetAuthorizationService) RemoveGroupMember(ctx context.Context, tenantID int64, groupPublicID, userPublicID string) error {
	group, err := s.getGroupRow(ctx, tenantID, groupPublicID)
	if err != nil {
		return err
	}
	parsedUserID, err := uuid.Parse(strings.TrimSpace(userPublicID))
	if err != nil {
		return ErrInvalidDatasetInput
	}
	user, err := s.queries.GetUserByPublicID(ctx, parsedUserID)
	if err != nil {
		return ErrDatasetNotFound
	}
	if err := s.deleteTuples(ctx, []OpenFGATuple{{User: openFGAUser(user.PublicID.String()), Relation: "member", Object: openFGADataGroup(group.PublicID.String())}}); err != nil {
		return err
	}
	if _, err := s.queries.RemoveDatasetPermissionGroupMember(ctx, db.RemoveDatasetPermissionGroupMemberParams{GroupID: group.ID, UserID: user.ID}); errors.Is(err, pgx.ErrNoRows) {
		return ErrDatasetNotFound
	} else if err != nil {
		return fmt.Errorf("remove dataset permission group member: %w", err)
	}
	if err := s.syncDatasetIAMGroupMember(ctx, datasetPermissionGroupFromDB(group), user.ID, 0, nil, true); err != nil {
		return err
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
		if expected.BindingID > 0 && expected.DatasetPermissionGroupID > 0 {
			if err := s.GrantGroupPermission(ctx, tenantID, 0, expected.DatasetPermissionGroupID, expected.DatasetPermissionGroupName, expected.ResourceType, expected.ResourcePublicID, expected.Action, expected.ExpiresAt); err != nil {
				item.Error = err.Error()
				result.Items = append(result.Items, item)
				continue
			}
		} else if err := s.writeTuples(ctx, []OpenFGATuple{expected.Tuple}); err != nil {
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

	memberRows, err := s.pool.Query(ctx, `
SELECT g.public_id::text,
       u.public_id::text,
       m.expires_at
FROM dataset_permission_group_members m
JOIN dataset_permission_groups g ON g.id = m.group_id AND g.tenant_id = $1 AND g.deleted_at IS NULL
JOIN users u ON u.id = m.user_id AND u.deactivated_at IS NULL
WHERE m.deleted_at IS NULL
ORDER BY g.public_id::text, u.public_id::text`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list data access group members for drift: %w", err)
	}
	defer memberRows.Close()
	for memberRows.Next() {
		var groupPublicID, userPublicID string
		var expiresAt pgtype.Timestamptz
		if err := memberRows.Scan(&groupPublicID, &userPublicID, &expiresAt); err != nil {
			return nil, err
		}
		items = append(items, dataAccessExpectedTuple{
			Kind:     "dataset_permission_group_member",
			PublicID: groupPublicID + ":" + userPublicID,
			Status:   "active",
			Tuple:    tupleWithExpiry(OpenFGATuple{User: openFGAUser(userPublicID), Relation: "member", Object: openFGADataGroup(groupPublicID)}, timePtrFromTimestamptz(expiresAt)),
		})
	}
	if err := memberRows.Err(); err != nil {
		return nil, err
	}

	grantRows, err := s.pool.Query(ctx, `
SELECT g.id,
       g.resource_type,
       COALESCE(g.resource_public_id::text, ''),
       g.subject_type,
       COALESCE(u.public_id::text, pg.public_id::text, ''),
       g.action
FROM dataset_permission_grants g
LEFT JOIN users u ON g.subject_type = 'user' AND u.id = g.subject_user_id AND u.deactivated_at IS NULL
LEFT JOIN dataset_permission_groups pg ON g.subject_type = 'group' AND pg.id = g.subject_group_id AND pg.deleted_at IS NULL
WHERE g.tenant_id = $1
  AND g.revoked_at IS NULL
ORDER BY g.id`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list data access grants for drift: %w", err)
	}
	defer grantRows.Close()
	for grantRows.Next() {
		var grantID int64
		var resourceType, resourcePublicID, subjectType, subjectPublicID, action string
		if err := grantRows.Scan(&grantID, &resourceType, &resourcePublicID, &subjectType, &subjectPublicID, &action); err != nil {
			return nil, err
		}
		if strings.TrimSpace(subjectPublicID) == "" {
			continue
		}
		items = append(items, dataAccessGrantExpectedTuples(grantID, resourceType, resourcePublicID, subjectType, subjectPublicID, action, scope.PublicID.String(), nil, 0, "")...)
	}
	if err := grantRows.Err(); err != nil {
		return nil, err
	}

	bindingRows, err := s.pool.Query(ctx, `
SELECT b.id,
       b.public_id::text,
       b.status,
       b.scope_type,
       COALESCE(tas.public_id::text, d.public_id::text, wt.public_id::text, dp.public_id::text, ''),
       b.role_code,
       b.expires_at,
       pg.id,
       pg.public_id::text
FROM iam_group_bindings b
JOIN dataset_permission_groups pg ON pg.id = b.dataset_permission_group_id AND pg.deleted_at IS NULL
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
		var bindingID, datasetGroupID int64
		var bindingPublicID, status, scopeType, resourcePublicID, action, datasetGroupPublicID string
		var expiresAt pgtype.Timestamptz
		if err := bindingRows.Scan(&bindingID, &bindingPublicID, &status, &scopeType, &resourcePublicID, &action, &expiresAt, &datasetGroupID, &datasetGroupPublicID); err != nil {
			return nil, err
		}
		resourceType := dataAccessResourceType(scopeType)
		if resourceType != DataResourceScope && strings.TrimSpace(resourcePublicID) == "" {
			continue
		}
		for _, item := range dataAccessGrantExpectedTuples(bindingID, resourceType, resourcePublicID, "group", datasetGroupPublicID, action, scope.PublicID.String(), timePtrFromTimestamptz(expiresAt), datasetGroupID, bindingPublicID) {
			item.Kind = "iam_group_data_access_binding"
			item.Status = status
			item.BindingID = bindingID
			item.DatasetPermissionGroupID = datasetGroupID
			item.DatasetPermissionGroupName = datasetGroupPublicID
			item.ExpiresAt = timePtrFromTimestamptz(expiresAt)
			items = append(items, item)
		}
	}
	if err := bindingRows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func dataAccessGrantExpectedTuples(id int64, resourceType, resourcePublicID, subjectType, subjectPublicID, action, scopePublicID string, expiresAt *time.Time, datasetGroupID int64, publicID string) []dataAccessExpectedTuple {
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

func (s *DatasetAuthorizationService) ensureDatasetIAMGroup(ctx context.Context, group DatasetPermissionGroup, actorUserID int64) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, nil
	}
	externalID := "dataset_permission_group:" + group.PublicID
	groupType := IAMGroupTypeAccess
	if strings.TrimSpace(group.SystemKey) != "" {
		groupType = IAMGroupTypeSystem
	}
	createdBy := actorUserID
	if createdBy == 0 && group.CreatedByUserID != nil {
		createdBy = *group.CreatedByUserID
	}
	var iamGroupID int64
	err := s.pool.QueryRow(ctx, `
INSERT INTO iam_groups (
    tenant_id,
    scope_type,
    group_type,
    name,
    display_name,
    description,
    source,
    external_id,
    status,
    created_by_user_id
) VALUES (
    $1,
    'tenant',
    $2,
    'dataset_permission_group_' || $6,
    $3,
    $4,
    'dataset_permission_group',
    $5,
    'active',
    NULLIF($7, 0)
)
ON CONFLICT (source, external_id) WHERE source IN ('drive_group', 'dataset_permission_group') AND external_id IS NOT NULL AND deleted_at IS NULL DO UPDATE
SET display_name = EXCLUDED.display_name,
    description = EXCLUDED.description,
    status = 'active',
    updated_at = now()
RETURNING id`, group.TenantID, groupType, group.Name, group.Description, externalID, strings.TrimPrefix(externalID, "dataset_permission_group:"), createdBy).Scan(&iamGroupID)
	if err != nil {
		return 0, fmt.Errorf("ensure dataset iam group link: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE dataset_permission_groups SET iam_group_id = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, iamGroupID, group.ID, group.TenantID); err != nil {
		return 0, fmt.Errorf("link dataset permission group to iam group: %w", err)
	}
	if createdBy > 0 {
		if _, err := s.pool.Exec(ctx, `
INSERT INTO iam_group_owners (group_id, user_id, added_by_user_id)
VALUES ($1, $2, $2)
ON CONFLICT (group_id, user_id) WHERE deleted_at IS NULL DO NOTHING`, iamGroupID, createdBy); err != nil {
			return 0, fmt.Errorf("sync dataset iam group owner: %w", err)
		}
	}
	return iamGroupID, nil
}

func (s *DatasetAuthorizationService) syncDatasetIAMGroupMember(ctx context.Context, group DatasetPermissionGroup, userID, actorUserID int64, expiresAt *time.Time, removed bool) error {
	iamGroupID, err := s.ensureDatasetIAMGroup(ctx, group, actorUserID)
	if err != nil {
		return err
	}
	if iamGroupID == 0 || userID == 0 {
		return nil
	}
	if removed {
		if _, err := s.pool.Exec(ctx, `
UPDATE iam_group_members
SET deleted_at = COALESCE(deleted_at, now()),
    updated_at = now()
WHERE group_id = $1
  AND user_id = $2
  AND deleted_at IS NULL`, iamGroupID, userID); err != nil {
			return fmt.Errorf("remove dataset iam group member: %w", err)
		}
		return nil
	}
	if _, err := s.pool.Exec(ctx, `
INSERT INTO iam_group_members (group_id, user_id, added_by_user_id, expires_at)
VALUES ($1, $2, NULLIF($3, 0), $4)
ON CONFLICT (group_id, user_id) WHERE deleted_at IS NULL DO UPDATE
SET added_by_user_id = EXCLUDED.added_by_user_id,
    expires_at = EXCLUDED.expires_at,
    updated_at = now()`, iamGroupID, userID, actorUserID, expiresAt); err != nil {
		return fmt.Errorf("sync dataset iam group member: %w", err)
	}
	return nil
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
	user, subjectUserID, subjectGroupID, err := s.openFGASubjectWithIDs(ctx, tenantID, subjectType, subjectPublicID)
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
		if subjectGroupID.Valid && (grant.SubjectGroupID == nil || *grant.SubjectGroupID != subjectGroupID.Int64) {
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
		TenantID: tenantID, ResourceType: resourceType, ResourcePublicID: pgDataPermissionUUID(resourcePublicID, resourceType != DataResourceScope), SubjectType: subjectType, SubjectUserID: subjectUserID, SubjectGroupID: subjectGroupID,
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
			TenantID: tenantID, ResourceType: resourceType, ResourcePublicID: pgDataPermissionUUID(resourcePublicID, resourceType != DataResourceScope), SubjectType: subjectType, SubjectUserID: subjectUserID, SubjectGroupID: subjectGroupID, Action: action, CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: actorUserID > 0},
		}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("create dataset permission grant: %w", err)
		}
		for _, relation := range relations {
			tuples = append(tuples, OpenFGATuple{User: user, Relation: relation, Object: object})
		}
	}
	return s.writeTuples(ctx, tuples)
}

func (s *DatasetAuthorizationService) GrantGroupPermission(ctx context.Context, tenantID, actorUserID, subjectGroupID int64, subjectGroupPublicID, resourceType, resourcePublicID, action string, expiresAt *time.Time) error {
	if err := validateDataResourceTarget(resourceType, resourcePublicID); err != nil {
		return err
	}
	object := openFGADataResource(resourceType, resourcePublicID)
	resourcePublicUUID := pgDataPermissionUUID(resourcePublicID, resourceType != DataResourceScope)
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
	if _, err := s.queries.CreateDatasetPermissionGrant(ctx, db.CreateDatasetPermissionGrantParams{
		TenantID:         tenantID,
		ResourceType:     resourceType,
		ResourcePublicID: resourcePublicUUID,
		SubjectType:      "group",
		SubjectUserID:    pgtype.Int8{},
		SubjectGroupID:   pgtype.Int8{Int64: subjectGroupID, Valid: true},
		Action:           action,
		CreatedByUserID:  pgtype.Int8{Int64: actorUserID, Valid: actorUserID > 0},
	}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("create dataset permission grant: %w", err)
	}
	tuples := make([]OpenFGATuple, 0, len(relations))
	for _, relation := range relations {
		tuples = append(tuples, tupleWithExpiry(OpenFGATuple{User: openFGADataGroupMember(subjectGroupPublicID), Relation: relation, Object: object}, expiresAt))
	}
	return s.writeTuples(ctx, tuples)
}

func (s *DatasetAuthorizationService) RevokeGroupPermission(ctx context.Context, tenantID, subjectGroupID int64, subjectGroupPublicID, resourceType, resourcePublicID, action string) error {
	if err := validateDataResourceTarget(resourceType, resourcePublicID); err != nil {
		return err
	}
	object := openFGADataResource(resourceType, resourcePublicID)
	resourcePublicUUID := pgDataPermissionUUID(resourcePublicID, resourceType != DataResourceScope)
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
	if err := s.queries.RevokeDatasetPermissionGrantForGroupAction(ctx, db.RevokeDatasetPermissionGrantForGroupActionParams{
		TenantID:         tenantID,
		ResourceType:     resourceType,
		ResourcePublicID: resourcePublicUUID,
		SubjectGroupID:   pgtype.Int8{Int64: subjectGroupID, Valid: true},
		Action:           action,
	}); err != nil {
		return fmt.Errorf("revoke dataset permission grant: %w", err)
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

func (s *DatasetAuthorizationService) ensureManagersGroup(ctx context.Context, tenantID, actorUserID int64) (db.DatasetPermissionGroup, error) {
	group, err := s.queries.EnsureDatasetManagersGroup(ctx, db.EnsureDatasetManagersGroupParams{
		TenantID: tenantID, CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: actorUserID > 0},
	})
	if err != nil {
		return db.DatasetPermissionGroup{}, fmt.Errorf("ensure dataset managers group: %w", err)
	}
	return group, nil
}

func (s *DatasetAuthorizationService) getGroupRow(ctx context.Context, tenantID int64, groupPublicID string) (db.DatasetPermissionGroup, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(groupPublicID))
	if err != nil {
		return db.DatasetPermissionGroup{}, ErrDatasetNotFound
	}
	group, err := s.queries.GetDatasetPermissionGroupByPublicIDForTenant(ctx, db.GetDatasetPermissionGroupByPublicIDForTenantParams{TenantID: tenantID, PublicID: parsed})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.DatasetPermissionGroup{}, ErrDatasetNotFound
	}
	if err != nil {
		return db.DatasetPermissionGroup{}, fmt.Errorf("get dataset permission group: %w", err)
	}
	return group, nil
}

func (s *DatasetAuthorizationService) listGroupMembers(ctx context.Context, groupID int64) ([]DatasetPermissionGroupMember, error) {
	rows, err := s.queries.ListDatasetPermissionGroupMembers(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("list dataset permission group members: %w", err)
	}
	items := make([]DatasetPermissionGroupMember, 0, len(rows))
	for _, row := range rows {
		items = append(items, DatasetPermissionGroupMember{UserID: row.UserID, PublicID: row.UserPublicID.String(), Email: row.Email, DisplayName: row.DisplayName, ExpiresAt: timePtrFromTimestamptz(row.ExpiresAt), CreatedAt: row.CreatedAt})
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

func (s *DatasetAuthorizationService) openFGASubject(ctx context.Context, tenantID int64, subjectType, subjectPublicID string) (string, error) {
	subject, _, _, err := s.openFGASubjectWithIDs(ctx, tenantID, subjectType, subjectPublicID)
	return subject, err
}

func (s *DatasetAuthorizationService) openFGASubjectWithIDs(ctx context.Context, tenantID int64, subjectType, subjectPublicID string) (string, pgtype.Int8, pgtype.Int8, error) {
	switch strings.TrimSpace(subjectType) {
	case "user":
		parsed, err := uuid.Parse(strings.TrimSpace(subjectPublicID))
		if err != nil {
			return "", pgtype.Int8{}, pgtype.Int8{}, ErrInvalidDatasetInput
		}
		user, err := s.queries.GetUserByPublicID(ctx, parsed)
		if err != nil || user.ID <= 0 {
			return "", pgtype.Int8{}, pgtype.Int8{}, ErrDatasetNotFound
		}
		return openFGAUser(user.PublicID.String()), pgtype.Int8{Int64: user.ID, Valid: true}, pgtype.Int8{}, nil
	case "group":
		group, err := s.getGroupRow(ctx, tenantID, subjectPublicID)
		if err != nil {
			return "", pgtype.Int8{}, pgtype.Int8{}, err
		}
		return openFGADataGroupMember(group.PublicID.String()), pgtype.Int8{}, pgtype.Int8{Int64: group.ID, Valid: true}, nil
	default:
		return "", pgtype.Int8{}, pgtype.Int8{}, ErrInvalidDatasetInput
	}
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
	return openFGAObject("dataset_group", publicID)
}

func openFGADataGroupMember(publicID string) string {
	return openFGADataGroup(publicID) + "#member"
}

func dataScopeManagerTuples(scopePublicID, groupPublicID string, members []DatasetPermissionGroupMember) []OpenFGATuple {
	groupMember := openFGADataGroupMember(groupPublicID)
	scope := openFGADataScope(scopePublicID)
	tuples := []OpenFGATuple{
		{User: groupMember, Relation: "owner", Object: scope},
		{User: groupMember, Relation: "dataset_creator", Object: scope},
		{User: groupMember, Relation: "work_table_creator", Object: scope},
		{User: groupMember, Relation: "pipeline_creator", Object: scope},
	}
	for _, member := range members {
		if strings.TrimSpace(member.PublicID) == "" {
			continue
		}
		tuples = append(tuples, tupleWithExpiry(OpenFGATuple{User: openFGAUser(member.PublicID), Relation: "member", Object: openFGADataGroup(groupPublicID)}, member.ExpiresAt))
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

func datasetPermissionGroupFromDB(row db.DatasetPermissionGroup) DatasetPermissionGroup {
	return DatasetPermissionGroup{
		ID:              row.ID,
		PublicID:        row.PublicID.String(),
		TenantID:        row.TenantID,
		Name:            row.Name,
		Description:     row.Description,
		SystemKey:       pgTextString(row.SystemKey),
		CreatedByUserID: optionalPgInt8(row.CreatedByUserID),
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func pgTextString(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func datasetPermissionGrantFromDB(row db.ListDatasetPermissionGrantsRow) DatasetPermissionGrant {
	item := DatasetPermissionGrant{
		ID:                   row.ID,
		ResourceType:         row.ResourceType,
		ResourcePublicID:     dataPermissionUUIDString(row.ResourcePublicID),
		SubjectType:          row.SubjectType,
		SubjectUserID:        optionalPgInt8(row.SubjectUserID),
		SubjectUserPublicID:  dataPermissionUUIDString(row.SubjectUserPublicID),
		SubjectUserEmail:     pgTextString(row.SubjectUserEmail),
		SubjectUserName:      pgTextString(row.SubjectUserDisplayName),
		SubjectGroupID:       optionalPgInt8(row.SubjectGroupID),
		SubjectGroupPublicID: dataPermissionUUIDString(row.SubjectGroupPublicID),
		SubjectGroupName:     pgTextString(row.SubjectGroupName),
		Action:               row.Action,
		CreatedByUserID:      optionalPgInt8(row.CreatedByUserID),
		CreatedAt:            row.CreatedAt,
	}
	return item
}

func dataPermissionUUIDString(value pgtype.UUID) string {
	if !value.Valid {
		return ""
	}
	return uuid.UUID(value.Bytes).String()
}
