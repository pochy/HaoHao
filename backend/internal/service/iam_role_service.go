package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	db "example.com/haohao/backend/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	IAMRoleStatusActive   = "active"
	IAMRoleStatusArchived = "archived"

	IAMRolePolicyTenantRole = "tenant_role"
	IAMRolePolicyDrive      = "drive"
	IAMRolePolicyDataAccess = "data_access"

	maxIAMRoleNameLength        = 160
	maxIAMRoleDescriptionLength = 2000
)

var (
	ErrIAMRoleInvalidInput = errors.New("invalid iam role input")
	ErrIAMRoleNotFound     = errors.New("iam role not found")
	ErrIAMRoleDuplicate    = errors.New("iam role already exists")
)

type IAMRoleService struct {
	pool      *pgxpool.Pool
	queries   *db.Queries
	audit     AuditRecorder
	iamGroups *IAMGroupService
}

type IAMRole struct {
	ID                int64
	PublicID          string
	TenantID          int64
	Name              string
	Description       string
	TrustedEntityType string
	Status            string
	CreatedByUserID   *int64
	ArchivedByUserID  *int64
	ArchivedAt        *time.Time
	CreatedAt         pgtype.Timestamptz
	UpdatedAt         pgtype.Timestamptz
	PolicyCount       int64
	GroupCount        int64
}

type IAMRolePolicyItem struct {
	ID               int64
	Kind             string
	ScopeType        string
	ScopeTenantID    int64
	ResourcePublicID string
	RoleCode         string
	ExpiresAt        *time.Time
	Conditions       IAMPolicyConditions
	CreatedAt        pgtype.Timestamptz
}

type IAMRoleGroupAssignment struct {
	ID               int64
	GroupID          int64
	GroupPublicID    string
	GroupName        string
	GroupDisplayName string
	Status           string
	CreatedByUserID  *int64
	RevokedByUserID  *int64
	RevokedAt        *time.Time
	CreatedAt        pgtype.Timestamptz
	UpdatedAt        pgtype.Timestamptz
}

type IAMRoleDetail struct {
	Role        IAMRole
	Policies    []IAMRolePolicyItem
	Assignments []IAMRoleGroupAssignment
}

type IAMRoleInput struct {
	Name           string
	Description    string
	PolicyItems    []IAMRolePolicyInput
	GroupPublicIDs []string
}

type IAMRolePolicyInput struct {
	Kind             string
	ScopeType        string
	ResourcePublicID string
	RoleCode         string
	ExpiresAt        *time.Time
	Conditions       *IAMPolicyConditions
}

func NewIAMRoleService(pool *pgxpool.Pool, queries *db.Queries, audit AuditRecorder, iamGroups *IAMGroupService) *IAMRoleService {
	return &IAMRoleService{pool: pool, queries: queries, audit: audit, iamGroups: iamGroups}
}

func (s *IAMRoleService) ListRoles(ctx context.Context, tenantID int64) ([]IAMRole, error) {
	if err := s.ensureConfigured(false); err != nil {
		return nil, err
	}
	rows, err := s.queries.ListIAMRolesForTenant(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list iam roles: %w", err)
	}
	items := make([]IAMRole, 0, len(rows))
	for _, row := range rows {
		items = append(items, iamRoleFromListRow(row))
	}
	return items, nil
}

func (s *IAMRoleService) GetRole(ctx context.Context, tenantID int64, rolePublicID string) (IAMRoleDetail, error) {
	if err := s.ensureConfigured(false); err != nil {
		return IAMRoleDetail{}, err
	}
	role, err := s.getRole(ctx, tenantID, rolePublicID)
	if err != nil {
		return IAMRoleDetail{}, err
	}
	return s.roleDetail(ctx, role)
}

func (s *IAMRoleService) CreateRole(ctx context.Context, actorUserID, tenantID int64, input IAMRoleInput, auditCtx AuditContext) (IAMRoleDetail, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMRoleDetail{}, err
	}
	normalized, err := normalizeIAMRoleInput(input, true)
	if err != nil {
		return IAMRoleDetail{}, err
	}

	groups, err := s.loadTenantGroups(ctx, tenantID, normalized.GroupPublicIDs)
	if err != nil {
		return IAMRoleDetail{}, err
	}
	policies, err := s.normalizePolicyInputs(ctx, tenantID, normalized.PolicyItems)
	if err != nil {
		return IAMRoleDetail{}, err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return IAMRoleDetail{}, fmt.Errorf("begin iam role transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()
	qtx := s.queries.WithTx(tx)

	role, err := qtx.CreateIAMRole(ctx, db.CreateIAMRoleParams{
		TenantID:        tenantID,
		Name:            normalized.Name,
		Description:     normalized.Description,
		CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
	})
	if isIAMRoleUniqueViolation(err) {
		return IAMRoleDetail{}, ErrIAMRoleDuplicate
	}
	if err != nil {
		return IAMRoleDetail{}, fmt.Errorf("create iam role: %w", err)
	}

	createdPolicies := make([]db.IamRolePolicyItem, 0, len(policies))
	for _, policy := range policies {
		row, err := qtx.CreateIAMRolePolicyItem(ctx, db.CreateIAMRolePolicyItemParams{
			RoleID:           role.ID,
			Kind:             policy.Kind,
			ScopeType:        policy.ScopeType,
			ScopeTenantID:    tenantID,
			ResourcePublicID: iamRolePGUUID(policy.ResourcePublicID),
			RoleCode:         policy.RoleCode,
			ExpiresAt:        timestamptzFromPtr(policy.ExpiresAt),
			ConditionsJson:   iamPolicyConditionsJSON(*policy.Conditions),
		})
		if err != nil {
			return IAMRoleDetail{}, fmt.Errorf("create iam role policy item: %w", err)
		}
		createdPolicies = append(createdPolicies, row)
	}

	assignments := make([]db.IamRoleGroupAssignment, 0, len(groups))
	for _, group := range groups {
		assignment, err := qtx.CreateIAMRoleGroupAssignment(ctx, db.CreateIAMRoleGroupAssignmentParams{
			RoleID:          role.ID,
			GroupID:         group.ID,
			CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		})
		if err != nil {
			return IAMRoleDetail{}, fmt.Errorf("create iam role group assignment: %w", err)
		}
		assignments = append(assignments, assignment)
	}

	if err := tx.Commit(ctx); err != nil {
		return IAMRoleDetail{}, fmt.Errorf("commit iam role transaction: %w", err)
	}

	if err := s.materializeRole(ctx, actorUserID, role.ID, groups, assignments, createdPolicies, auditCtx); err != nil {
		return IAMRoleDetail{}, err
	}
	s.recordRoleAudit(ctx, auditCtx, tenantID, actorUserID, "iam_role.create", role.PublicID.String(), map[string]any{
		"name":       role.Name,
		"policies":   len(createdPolicies),
		"groupCount": len(groups),
	})
	return s.roleDetail(ctx, iamRoleFromDB(role))
}

func (s *IAMRoleService) UpdateRole(ctx context.Context, actorUserID, tenantID int64, rolePublicID string, input IAMRoleInput, auditCtx AuditContext) (IAMRoleDetail, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMRoleDetail{}, err
	}
	normalized, err := normalizeIAMRoleInput(input, false)
	if err != nil {
		return IAMRoleDetail{}, err
	}
	role, err := s.getRole(ctx, tenantID, rolePublicID)
	if err != nil {
		return IAMRoleDetail{}, err
	}
	updated, err := s.queries.UpdateIAMRole(ctx, db.UpdateIAMRoleParams{
		Name:        normalized.Name,
		Description: normalized.Description,
		ID:          role.ID,
	})
	if isIAMRoleUniqueViolation(err) {
		return IAMRoleDetail{}, ErrIAMRoleDuplicate
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMRoleDetail{}, ErrIAMRoleNotFound
	}
	if err != nil {
		return IAMRoleDetail{}, fmt.Errorf("update iam role: %w", err)
	}
	s.recordRoleAudit(ctx, auditCtx, tenantID, actorUserID, "iam_role.update", updated.PublicID.String(), map[string]any{"name": updated.Name})
	return s.roleDetail(ctx, iamRoleFromDB(updated))
}

func (s *IAMRoleService) ArchiveRole(ctx context.Context, actorUserID, tenantID int64, rolePublicID string, auditCtx AuditContext) error {
	if err := s.ensureConfigured(true); err != nil {
		return err
	}
	role, err := s.getRole(ctx, tenantID, rolePublicID)
	if err != nil {
		return err
	}
	materialized, err := s.queries.ListActiveIAMRoleMaterializedBindings(ctx, role.ID)
	if err != nil {
		return fmt.Errorf("list iam role materialized bindings: %w", err)
	}
	for _, binding := range materialized {
		groupPublicID := binding.GroupPublicID.String()
		bindingPublicID := binding.BindingPublicID.String()
		switch binding.ScopeType {
		case IAMGroupScopeTenant:
			if _, err := s.queries.RevokeIAMGroupBindingByID(ctx, db.RevokeIAMGroupBindingByIDParams{RevokedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true}, ID: binding.BindingID}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("revoke role tenant binding: %w", err)
			}
		case IAMGroupScopeDriveWorkspace, IAMGroupScopeDriveFolder, IAMGroupScopeDriveFile:
			if _, err := s.iamGroups.RevokeDriveBinding(ctx, actorUserID, groupPublicID, bindingPublicID, auditCtx); err != nil && !errors.Is(err, ErrIAMGroupNotFound) {
				return err
			}
		case IAMGroupScopeDataScope, IAMGroupScopeDataset, IAMGroupScopeWorkTable, IAMGroupScopeDataPipeline:
			if _, err := s.iamGroups.RevokeDataAccessBinding(ctx, actorUserID, groupPublicID, bindingPublicID, auditCtx); err != nil && !errors.Is(err, ErrIAMGroupNotFound) {
				return err
			}
		}
	}
	if _, err := s.queries.RevokeIAMRoleMaterializedBindings(ctx, role.ID); err != nil {
		return fmt.Errorf("revoke iam role materialized bindings: %w", err)
	}
	if _, err := s.queries.RevokeIAMRoleGroupAssignments(ctx, db.RevokeIAMRoleGroupAssignmentsParams{RevokedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true}, RoleID: role.ID}); err != nil {
		return fmt.Errorf("revoke iam role group assignments: %w", err)
	}
	if _, err := s.queries.ArchiveIAMRole(ctx, db.ArchiveIAMRoleParams{ArchivedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true}, ID: role.ID}); err != nil {
		return fmt.Errorf("archive iam role: %w", err)
	}
	s.recordRoleAudit(ctx, auditCtx, tenantID, actorUserID, "iam_role.archive", role.PublicID, map[string]any{"name": role.Name})
	return nil
}

func (s *IAMRoleService) materializeRole(ctx context.Context, actorUserID, roleID int64, groups []IAMGroup, assignments []db.IamRoleGroupAssignment, policies []db.IamRolePolicyItem, auditCtx AuditContext) error {
	assignmentByGroupID := make(map[int64]db.IamRoleGroupAssignment, len(assignments))
	for _, assignment := range assignments {
		assignmentByGroupID[assignment.GroupID] = assignment
	}
	for _, group := range groups {
		assignment := assignmentByGroupID[group.ID]
		for _, policy := range policies {
			bindingID, owned, err := s.materializePolicy(ctx, actorUserID, group, policy, auditCtx)
			if err != nil {
				return err
			}
			if !owned {
				continue
			}
			if _, err := s.queries.CreateIAMRoleMaterializedBinding(ctx, db.CreateIAMRoleMaterializedBindingParams{
				RoleID:       roleID,
				AssignmentID: assignment.ID,
				PolicyItemID: policy.ID,
				BindingID:    bindingID,
			}); err != nil {
				return fmt.Errorf("record iam role materialized binding: %w", err)
			}
		}
	}
	return nil
}

func (s *IAMRoleService) materializePolicy(ctx context.Context, actorUserID int64, group IAMGroup, policy db.IamRolePolicyItem, auditCtx AuditContext) (int64, bool, error) {
	switch policy.Kind {
	case IAMRolePolicyTenantRole:
		existing, err := s.queries.ListActiveIAMGroupBindingsForGroupTenant(ctx, db.ListActiveIAMGroupBindingsForGroupTenantParams{
			GroupID:       group.ID,
			ScopeTenantID: policy.ScopeTenantID,
		})
		if err != nil {
			return 0, false, fmt.Errorf("list existing role tenant bindings: %w", err)
		}
		for _, binding := range existing {
			if binding.RoleCode == policy.RoleCode {
				return binding.ID, false, nil
			}
		}
		row, err := s.queries.CreateIAMGroupBinding(ctx, db.CreateIAMGroupBindingParams{
			GroupID:         group.ID,
			ScopeTenantID:   policy.ScopeTenantID,
			RoleCode:        policy.RoleCode,
			ExpiresAt:       policy.ExpiresAt,
			ConditionsJson:  policy.ConditionsJson,
			CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		})
		if err != nil {
			return 0, false, fmt.Errorf("materialize role tenant binding: %w", err)
		}
		return row.ID, true, nil
	case IAMRolePolicyDrive:
		exists, err := s.hasExistingDrivePolicy(ctx, group, policy)
		if err != nil {
			return 0, false, err
		}
		if exists {
			return 0, false, nil
		}
		binding, err := s.iamGroups.CreateDriveBinding(ctx, actorUserID, group.PublicID, policy.ScopeTenantID, IAMGroupDriveBindingInput{
			ScopeType:        policy.ScopeType,
			ResourcePublicID: iamRoleUUIDString(policy.ResourcePublicID),
			RoleCode:         policy.RoleCode,
			ExpiresAt:        timePtrFromTimestamptz(policy.ExpiresAt),
			Conditions:       iamPolicyConditionsPtr(iamPolicyConditionsFromDB(policy.ConditionsJson, timePtrFromTimestamptz(policy.ExpiresAt))),
		}, auditCtx)
		if err != nil {
			return 0, false, err
		}
		return binding.ID, true, nil
	case IAMRolePolicyDataAccess:
		exists, err := s.hasExistingDataAccessPolicy(ctx, group, policy)
		if err != nil {
			return 0, false, err
		}
		if exists {
			return 0, false, nil
		}
		binding, err := s.iamGroups.CreateDataAccessBinding(ctx, actorUserID, group.PublicID, policy.ScopeTenantID, IAMGroupDataAccessBindingInput{
			ScopeType:        policy.ScopeType,
			ResourcePublicID: iamRoleUUIDString(policy.ResourcePublicID),
			RoleCode:         policy.RoleCode,
			ExpiresAt:        timePtrFromTimestamptz(policy.ExpiresAt),
			Conditions:       iamPolicyConditionsPtr(iamPolicyConditionsFromDB(policy.ConditionsJson, timePtrFromTimestamptz(policy.ExpiresAt))),
		}, auditCtx)
		if err != nil {
			return 0, false, err
		}
		return binding.ID, true, nil
	default:
		return 0, false, ErrIAMRoleInvalidInput
	}
}

func (s *IAMRoleService) hasExistingDrivePolicy(ctx context.Context, group IAMGroup, policy db.IamRolePolicyItem) (bool, error) {
	_, bindings, err := s.iamGroups.ListDriveBindings(ctx, group.PublicID)
	if err != nil {
		return false, fmt.Errorf("list existing role drive bindings: %w", err)
	}
	resourcePublicID := iamRoleUUIDString(policy.ResourcePublicID)
	for _, binding := range bindings {
		if binding.Status != IAMGroupBindingStatusActive && binding.Status != IAMGroupBindingStatusPendingSync {
			continue
		}
		if binding.ScopeTenantID == policy.ScopeTenantID &&
			binding.ScopeType == policy.ScopeType &&
			binding.ScopeResourcePublicID == resourcePublicID &&
			binding.RoleCode == policy.RoleCode {
			return true, nil
		}
	}
	return false, nil
}

func (s *IAMRoleService) hasExistingDataAccessPolicy(ctx context.Context, group IAMGroup, policy db.IamRolePolicyItem) (bool, error) {
	_, bindings, err := s.iamGroups.ListDataAccessBindings(ctx, group.PublicID)
	if err != nil {
		return false, fmt.Errorf("list existing role data access bindings: %w", err)
	}
	resourcePublicID := iamRoleUUIDString(policy.ResourcePublicID)
	for _, binding := range bindings {
		if binding.Status != IAMGroupBindingStatusActive && binding.Status != IAMGroupBindingStatusPendingSync {
			continue
		}
		if binding.ScopeTenantID == policy.ScopeTenantID &&
			binding.ScopeType == policy.ScopeType &&
			binding.ScopeResourcePublicID == resourcePublicID &&
			binding.RoleCode == policy.RoleCode {
			return true, nil
		}
	}
	return false, nil
}

func (s *IAMRoleService) loadTenantGroups(ctx context.Context, tenantID int64, publicIDs []string) ([]IAMGroup, error) {
	groups := make([]IAMGroup, 0, len(publicIDs))
	seen := make(map[string]struct{}, len(publicIDs))
	for _, publicID := range publicIDs {
		key := strings.TrimSpace(publicID)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		group, err := s.iamGroups.getGroupByPublicID(ctx, key)
		if err != nil {
			return nil, err
		}
		if !iamRoleGroupBelongsToTenant(group, tenantID) {
			return nil, ErrIAMGroupTenantPolicy
		}
		if err := s.iamGroups.ensureSCIMGroupTenantAllowed(ctx, group, tenantID); err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, nil
}

func (s *IAMRoleService) normalizePolicyInputs(ctx context.Context, tenantID int64, inputs []IAMRolePolicyInput) ([]IAMRolePolicyInput, error) {
	items := make([]IAMRolePolicyInput, 0, len(inputs))
	for _, input := range inputs {
		policy := IAMRolePolicyInput{
			Kind:             strings.TrimSpace(input.Kind),
			ScopeType:        strings.TrimSpace(input.ScopeType),
			ResourcePublicID: strings.TrimSpace(input.ResourcePublicID),
			RoleCode:         strings.ToLower(strings.TrimSpace(input.RoleCode)),
			ExpiresAt:        input.ExpiresAt,
			Conditions:       input.Conditions,
		}
		switch policy.Kind {
		case IAMRolePolicyTenantRole:
			normalized, err := normalizeIAMGroupBindingInputs([]IAMGroupBindingInput{{RoleCode: policy.RoleCode, ExpiresAt: policy.ExpiresAt, Conditions: policy.Conditions}})
			if err != nil {
				return nil, ErrIAMRoleInvalidInput
			}
			policy.ScopeType = IAMGroupScopeTenant
			policy.RoleCode = normalized[0].RoleCode
			policy.ExpiresAt = normalized[0].ExpiresAt
			policy.Conditions = normalized[0].Conditions
			policy.ResourcePublicID = ""
		case IAMRolePolicyDrive:
			normalized, err := normalizeIAMGroupDriveBindingInput(IAMGroupDriveBindingInput{ScopeType: policy.ScopeType, ResourcePublicID: policy.ResourcePublicID, RoleCode: policy.RoleCode, ExpiresAt: policy.ExpiresAt, Conditions: policy.Conditions})
			if err != nil {
				return nil, ErrIAMRoleInvalidInput
			}
			if _, err := s.iamGroups.resolveDriveBindingResource(ctx, tenantID, normalized.ScopeType, normalized.ResourcePublicID); err != nil {
				return nil, err
			}
			policy.ScopeType = normalized.ScopeType
			policy.RoleCode = normalized.RoleCode
			policy.ExpiresAt = normalized.ExpiresAt
			policy.Conditions = normalized.Conditions
			policy.ResourcePublicID = normalized.ResourcePublicID
		case IAMRolePolicyDataAccess:
			normalized, err := normalizeIAMGroupDataAccessBindingInput(IAMGroupDataAccessBindingInput{ScopeType: policy.ScopeType, ResourcePublicID: policy.ResourcePublicID, RoleCode: policy.RoleCode, ExpiresAt: policy.ExpiresAt, Conditions: policy.Conditions})
			if err != nil {
				return nil, ErrIAMRoleInvalidInput
			}
			if normalized.ScopeType != IAMGroupScopeDataScope {
				if _, err := s.iamGroups.resolveDataAccessBindingResource(ctx, tenantID, normalized.ScopeType, normalized.ResourcePublicID); err != nil {
					return nil, err
				}
			}
			policy.ScopeType = normalized.ScopeType
			policy.RoleCode = normalized.RoleCode
			policy.ExpiresAt = normalized.ExpiresAt
			policy.Conditions = normalized.Conditions
			policy.ResourcePublicID = normalized.ResourcePublicID
		default:
			return nil, ErrIAMRoleInvalidInput
		}
		items = append(items, policy)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%w: at least one policy is required", ErrIAMRoleInvalidInput)
	}
	return items, nil
}

func (s *IAMRoleService) getRole(ctx context.Context, tenantID int64, rolePublicID string) (IAMRole, error) {
	id, err := uuid.Parse(strings.TrimSpace(rolePublicID))
	if err != nil {
		return IAMRole{}, ErrIAMRoleNotFound
	}
	row, err := s.queries.GetIAMRoleByPublicIDForTenant(ctx, db.GetIAMRoleByPublicIDForTenantParams{TenantID: tenantID, PublicID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMRole{}, ErrIAMRoleNotFound
	}
	if err != nil {
		return IAMRole{}, fmt.Errorf("get iam role: %w", err)
	}
	return iamRoleFromDB(row), nil
}

func (s *IAMRoleService) roleDetail(ctx context.Context, role IAMRole) (IAMRoleDetail, error) {
	policies, err := s.queries.ListIAMRolePolicyItems(ctx, role.ID)
	if err != nil {
		return IAMRoleDetail{}, fmt.Errorf("list iam role policies: %w", err)
	}
	assignments, err := s.queries.ListIAMRoleGroupAssignments(ctx, role.ID)
	if err != nil {
		return IAMRoleDetail{}, fmt.Errorf("list iam role assignments: %w", err)
	}
	return IAMRoleDetail{
		Role:        role,
		Policies:    iamRolePolicyItemsFromDB(policies),
		Assignments: iamRoleAssignmentsFromDB(assignments),
	}, nil
}

func (s *IAMRoleService) ensureConfigured(mutating bool) error {
	if s == nil || s.queries == nil || s.iamGroups == nil {
		return fmt.Errorf("iam role service is not configured")
	}
	if mutating && s.pool == nil {
		return fmt.Errorf("iam role service database pool is not configured")
	}
	return nil
}

func (s *IAMRoleService) recordRoleAudit(ctx context.Context, auditCtx AuditContext, tenantID, actorUserID int64, action, targetID string, metadata map[string]any) {
	if s == nil || s.audit == nil {
		return
	}
	auditCtx.TenantID = &tenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       action,
		TargetType:   "iam_role",
		TargetID:     targetID,
		Metadata:     metadata,
	})
}

func normalizeIAMRoleInput(input IAMRoleInput, requirePolicies bool) (IAMRoleInput, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > maxIAMRoleNameLength {
		return IAMRoleInput{}, fmt.Errorf("%w: role name must be 1-%d characters", ErrIAMRoleInvalidInput, maxIAMRoleNameLength)
	}
	description := strings.TrimSpace(input.Description)
	if len([]rune(description)) > maxIAMRoleDescriptionLength {
		return IAMRoleInput{}, fmt.Errorf("%w: role description must be at most %d characters", ErrIAMRoleInvalidInput, maxIAMRoleDescriptionLength)
	}
	if requirePolicies && len(input.PolicyItems) == 0 {
		return IAMRoleInput{}, fmt.Errorf("%w: at least one policy is required", ErrIAMRoleInvalidInput)
	}
	return IAMRoleInput{
		Name:           name,
		Description:    description,
		PolicyItems:    input.PolicyItems,
		GroupPublicIDs: input.GroupPublicIDs,
	}, nil
}

func iamRoleGroupBelongsToTenant(group IAMGroup, tenantID int64) bool {
	return group.ScopeType == IAMGroupScopeTenant && group.TenantID != nil && *group.TenantID == tenantID && group.Status == IAMGroupStatusActive
}

func iamRoleFromDB(row db.IamRole) IAMRole {
	return IAMRole{
		ID:                row.ID,
		PublicID:          row.PublicID.String(),
		TenantID:          row.TenantID,
		Name:              row.Name,
		Description:       row.Description,
		TrustedEntityType: row.TrustedEntityType,
		Status:            row.Status,
		CreatedByUserID:   int64PtrFromInt8(row.CreatedByUserID),
		ArchivedByUserID:  int64PtrFromInt8(row.ArchivedByUserID),
		ArchivedAt:        timePtrFromTimestamptz(row.ArchivedAt),
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
}

func iamRoleFromListRow(row db.ListIAMRolesForTenantRow) IAMRole {
	role := IAMRole{
		ID:                row.ID,
		PublicID:          row.PublicID.String(),
		TenantID:          row.TenantID,
		Name:              row.Name,
		Description:       row.Description,
		TrustedEntityType: row.TrustedEntityType,
		Status:            row.Status,
		CreatedByUserID:   int64PtrFromInt8(row.CreatedByUserID),
		ArchivedByUserID:  int64PtrFromInt8(row.ArchivedByUserID),
		ArchivedAt:        timePtrFromTimestamptz(row.ArchivedAt),
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
		PolicyCount:       row.PolicyCount,
		GroupCount:        row.GroupCount,
	}
	return role
}

func iamRolePolicyItemsFromDB(rows []db.IamRolePolicyItem) []IAMRolePolicyItem {
	items := make([]IAMRolePolicyItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, IAMRolePolicyItem{
			ID:               row.ID,
			Kind:             row.Kind,
			ScopeType:        row.ScopeType,
			ScopeTenantID:    row.ScopeTenantID,
			ResourcePublicID: iamRoleUUIDString(row.ResourcePublicID),
			RoleCode:         row.RoleCode,
			ExpiresAt:        timePtrFromTimestamptz(row.ExpiresAt),
			Conditions:       iamPolicyConditionsFromDB(row.ConditionsJson, timePtrFromTimestamptz(row.ExpiresAt)),
			CreatedAt:        row.CreatedAt,
		})
	}
	return items
}

func iamRoleAssignmentsFromDB(rows []db.ListIAMRoleGroupAssignmentsRow) []IAMRoleGroupAssignment {
	items := make([]IAMRoleGroupAssignment, 0, len(rows))
	for _, row := range rows {
		items = append(items, IAMRoleGroupAssignment{
			ID:               row.ID,
			GroupID:          row.GroupID,
			GroupPublicID:    row.GroupPublicID.String(),
			GroupName:        row.GroupName,
			GroupDisplayName: row.GroupDisplayName,
			Status:           row.Status,
			CreatedByUserID:  int64PtrFromInt8(row.CreatedByUserID),
			RevokedByUserID:  int64PtrFromInt8(row.RevokedByUserID),
			RevokedAt:        timePtrFromTimestamptz(row.RevokedAt),
			CreatedAt:        row.CreatedAt,
			UpdatedAt:        row.UpdatedAt,
		})
	}
	return items
}

func iamRolePGUUID(value string) pgtype.UUID {
	if strings.TrimSpace(value) == "" {
		return pgtype.UUID{}
	}
	parsed, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: parsed, Valid: true}
}

func iamRoleUUIDString(value pgtype.UUID) string {
	if !value.Valid {
		return ""
	}
	return uuid.UUID(value.Bytes).String()
}

func isIAMRoleUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
