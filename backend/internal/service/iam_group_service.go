package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	db "example.com/haohao/backend/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	IAMGroupScopePlatform = "platform"
	IAMGroupScopeTenant   = "tenant"

	IAMGroupScopeDriveWorkspace = "drive_workspace"
	IAMGroupScopeDriveFolder    = "drive_folder"
	IAMGroupScopeDriveFile      = "drive_file"

	IAMGroupScopeDataScope    = "data_scope"
	IAMGroupScopeDataset      = "dataset"
	IAMGroupScopeWorkTable    = "work_table"
	IAMGroupScopeDataPipeline = "data_pipeline"

	IAMGroupTypeOrg           = "org"
	IAMGroupTypeAccess        = "access"
	IAMGroupTypeCollaboration = "collaboration"
	IAMGroupTypeEnforcement   = "enforcement"
	IAMGroupTypeSystem        = "system"

	IAMGroupSourceLocal   = "local"
	IAMGroupSourceSCIM    = "scim"
	IAMGroupSourceSystem  = "system"
	IAMGroupSourceZitadel = "zitadel"

	IAMGroupStatusActive   = "active"
	IAMGroupStatusArchived = "archived"

	IAMGroupBindingStatusPendingSync = "pending_sync"
	IAMGroupBindingStatusActive      = "active"
	IAMGroupBindingStatusRevoked     = "revoked"

	IAMGroupJoinRequestStatusPending   = "pending"
	IAMGroupJoinRequestStatusApproved  = "approved"
	IAMGroupJoinRequestStatusRejected  = "rejected"
	IAMGroupJoinRequestStatusCancelled = "cancelled"

	maxIAMGroupNameLength         = 160
	maxIAMGroupDisplayNameLength  = 200
	maxIAMGroupDescriptionLength  = 2000
	maxIAMGroupJoinReasonLength   = 2000
	maxIAMGroupDecisionNoteLength = 2000
)

var (
	ErrIAMGroupInvalidInput          = errors.New("invalid iam group input")
	ErrIAMGroupNotFound              = errors.New("iam group not found")
	ErrIAMGroupDuplicate             = errors.New("iam group already exists")
	ErrIAMGroupUserNotFound          = errors.New("iam group user not found")
	ErrIAMGroupUserInactive          = errors.New("iam group user inactive")
	ErrIAMGroupTenantUser            = errors.New("iam group user is not an active tenant member")
	ErrIAMGroupSystem                = errors.New("system iam group cannot be modified")
	ErrIAMGroupExternal              = errors.New("externally managed iam group cannot be modified locally")
	ErrIAMGroupTenantPolicy          = errors.New("iam group tenant policy does not allow this tenant")
	ErrIAMGroupLastOwner             = errors.New("cannot remove the last iam group owner")
	ErrIAMGroupBindingRole           = errors.New("unsupported iam group binding role")
	ErrIAMGroupBindingScope          = errors.New("invalid iam group binding scope")
	ErrIAMGroupDriveResource         = errors.New("iam group drive resource not found")
	ErrIAMGroupDataResource          = errors.New("iam group data access resource not found")
	ErrIAMGroupBindingSync           = errors.New("iam group binding sync failed")
	ErrIAMGroupJoinRequestNotFound   = errors.New("iam group join request not found")
	ErrIAMGroupJoinRequestDuplicate  = errors.New("iam group join request already exists")
	ErrIAMGroupJoinRequestNotPending = errors.New("iam group join request is not pending")
	ErrIAMGroupAlreadyMember         = errors.New("user is already an iam group member")
)

type IAMGroup struct {
	ID              int64
	PublicID        string
	TenantID        *int64
	ScopeType       string
	GroupType       string
	Name            string
	DisplayName     string
	Description     string
	Source          string
	ExternalID      string
	Status          string
	CreatedByUserID *int64
	CreatedAt       pgtype.Timestamptz
	UpdatedAt       pgtype.Timestamptz
}

type IAMGroupPrincipal struct {
	UserID        int64
	UserPublicID  string
	Email         string
	DisplayName   string
	AddedByUserID *int64
	ExpiresAt     *time.Time
	CreatedAt     pgtype.Timestamptz
}

type IAMGroupBinding struct {
	ID                     int64
	PublicID               string
	GroupID                int64
	ScopeType              string
	ScopeTenantID          int64
	ScopeTenantSlug        string
	ScopeTenantDisplayName string
	RoleCode               string
	Status                 string
	ExpiresAt              *time.Time
	Conditions             IAMPolicyConditions
	CreatedByUserID        *int64
	RevokedByUserID        *int64
	RevokedAt              *time.Time
	CreatedAt              pgtype.Timestamptz
	UpdatedAt              pgtype.Timestamptz
}

type IAMGroupBindingInput struct {
	RoleCode   string
	ExpiresAt  *time.Time
	Conditions *IAMPolicyConditions
}

type IAMGroupTenantPolicy struct {
	ID                int64
	PublicID          string
	GroupID           int64
	TenantID          int64
	TenantSlug        string
	TenantDisplayName string
	Status            string
	CreatedByUserID   *int64
	RevokedByUserID   *int64
	RevokedAt         *time.Time
	CreatedAt         pgtype.Timestamptz
	UpdatedAt         pgtype.Timestamptz
}

type IAMGroupDriveBinding struct {
	ID                     int64
	PublicID               string
	GroupID                int64
	ScopeType              string
	ScopeTenantID          int64
	ScopeTenantSlug        string
	ScopeTenantDisplayName string
	ScopeResourceID        int64
	ScopeResourcePublicID  string
	ScopeResourceName      string
	RoleCode               string
	Status                 string
	ExpiresAt              *time.Time
	Conditions             IAMPolicyConditions
	SyncError              string
	SyncedAt               *time.Time
	CreatedByUserID        *int64
	RevokedByUserID        *int64
	RevokedAt              *time.Time
	CreatedAt              pgtype.Timestamptz
	UpdatedAt              pgtype.Timestamptz
}

type IAMGroupDriveBindingInput struct {
	ScopeType        string
	ResourcePublicID string
	RoleCode         string
	ExpiresAt        *time.Time
	Conditions       *IAMPolicyConditions
}

type IAMGroupDataAccessBinding struct {
	ID                     int64
	PublicID               string
	GroupID                int64
	ScopeType              string
	ScopeTenantID          int64
	ScopeTenantSlug        string
	ScopeTenantDisplayName string
	ScopeResourceID        *int64
	ScopeResourcePublicID  string
	ScopeResourceName      string
	RoleCode               string
	Status                 string
	ExpiresAt              *time.Time
	Conditions             IAMPolicyConditions
	SyncError              string
	SyncedAt               *time.Time
	CreatedByUserID        *int64
	RevokedByUserID        *int64
	RevokedAt              *time.Time
	CreatedAt              pgtype.Timestamptz
	UpdatedAt              pgtype.Timestamptz
}

type IAMGroupDataAccessBindingInput struct {
	ScopeType        string
	ResourcePublicID string
	RoleCode         string
	ExpiresAt        *time.Time
	Conditions       *IAMPolicyConditions
}

type IAMGroupJoinRequest struct {
	ID                    int64
	PublicID              string
	TenantID              int64
	GroupID               int64
	GroupPublicID         string
	GroupName             string
	GroupDisplayName      string
	RequesterUserID       int64
	RequesterUserPublicID string
	RequesterEmail        string
	RequesterDisplayName  string
	Reason                string
	RequestedExpiresAt    *time.Time
	Status                string
	DecidedByUserID       *int64
	DecidedAt             *time.Time
	DecisionNote          string
	CreatedAt             pgtype.Timestamptz
	UpdatedAt             pgtype.Timestamptz
}

type IAMGroupJoinRequestInput struct {
	Reason             string
	RequestedExpiresAt *time.Time
}

type IAMGroupJoinRequestDecisionInput struct {
	DecisionNote      string
	ApprovedExpiresAt *time.Time
}

type IAMGroupInput struct {
	TenantID    *int64
	ScopeType   string
	GroupType   string
	Name        string
	DisplayName string
	Description string
	Source      string
	ExternalID  string
}

type IAMGroupService struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	audit   AuditRecorder
	openfga OpenFGAClient
	data    *DatasetAuthorizationService
}

func NewIAMGroupService(pool *pgxpool.Pool, queries *db.Queries, audit AuditRecorder) *IAMGroupService {
	return &IAMGroupService{pool: pool, queries: queries, audit: audit}
}

func (s *IAMGroupService) SetOpenFGAClient(client OpenFGAClient) {
	if s == nil {
		return
	}
	s.openfga = client
}

func (s *IAMGroupService) SetDatasetAuthorizationService(data *DatasetAuthorizationService) {
	if s == nil {
		return
	}
	s.data = data
}

func (s *IAMGroupService) ListPlatformGroups(ctx context.Context, limit int32) ([]IAMGroup, error) {
	if err := s.ensureConfigured(false); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.queries.ListPlatformIAMGroups(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list platform iam groups: %w", err)
	}
	return iamGroupsFromDB(rows), nil
}

func (s *IAMGroupService) ListTenantGroups(ctx context.Context, tenantID int64, limit int32) ([]IAMGroup, error) {
	if err := s.ensureConfigured(false); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.queries.ListTenantIAMGroups(ctx, db.ListTenantIAMGroupsParams{
		TenantID:   pgtype.Int8{Int64: tenantID, Valid: true},
		LimitCount: limit,
	})
	if err != nil {
		return nil, fmt.Errorf("list tenant iam groups: %w", err)
	}
	return iamGroupsFromDB(rows), nil
}

func (s *IAMGroupService) GetGroup(ctx context.Context, groupPublicID string) (IAMGroup, []IAMGroupPrincipal, []IAMGroupPrincipal, error) {
	if err := s.ensureConfigured(false); err != nil {
		return IAMGroup{}, nil, nil, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroup{}, nil, nil, err
	}
	members, err := s.listMembers(ctx, group.ID)
	if err != nil {
		return IAMGroup{}, nil, nil, err
	}
	owners, err := s.listOwners(ctx, group.ID)
	if err != nil {
		return IAMGroup{}, nil, nil, err
	}
	return group, members, owners, nil
}

func (s *IAMGroupService) CreateGroup(ctx context.Context, actorUserID int64, input IAMGroupInput, auditCtx AuditContext) (IAMGroup, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroup{}, err
	}
	normalized, err := normalizeIAMGroupInput(input, true)
	if err != nil {
		return IAMGroup{}, err
	}
	if err := s.validateGroupUser(ctx, normalized.TenantID, actorUserID); err != nil {
		return IAMGroup{}, err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return IAMGroup{}, fmt.Errorf("begin iam group create transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()
	qtx := s.queries.WithTx(tx)

	row, err := qtx.CreateIAMGroup(ctx, db.CreateIAMGroupParams{
		TenantID:        int8FromPtr(normalized.TenantID),
		ScopeType:       normalized.ScopeType,
		GroupType:       normalized.GroupType,
		Name:            normalized.Name,
		DisplayName:     normalized.DisplayName,
		Description:     normalized.Description,
		Source:          normalized.Source,
		ExternalID:      textFromString(normalized.ExternalID),
		CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
	})
	if isUniqueViolation(err) {
		return IAMGroup{}, ErrIAMGroupDuplicate
	}
	if err != nil {
		return IAMGroup{}, fmt.Errorf("create iam group: %w", err)
	}
	if _, err := qtx.AddIAMGroupOwner(ctx, db.AddIAMGroupOwnerParams{
		GroupID:       row.ID,
		UserID:        actorUserID,
		AddedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
	}); err != nil {
		return IAMGroup{}, fmt.Errorf("add iam group creator owner: %w", err)
	}

	group := iamGroupFromDB(row)
	auditCtx.TenantID = group.TenantID
	if err := s.audit.RecordWithQueries(ctx, qtx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group.create",
		TargetType:   "iam_group",
		TargetID:     group.PublicID,
		Metadata:     iamGroupAuditMetadata(group),
	}); err != nil {
		return IAMGroup{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return IAMGroup{}, fmt.Errorf("commit iam group create transaction: %w", err)
	}
	return group, nil
}

func (s *IAMGroupService) UpdateGroup(ctx context.Context, actorUserID int64, groupPublicID string, input IAMGroupInput, auditCtx AuditContext) (IAMGroup, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroup{}, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroup{}, err
	}
	if err := ensureIAMGroupMutable(group); err != nil {
		s.recordIAMGroupBlockedLocalMutation(ctx, group, "update", err, auditCtx)
		return IAMGroup{}, err
	}
	input.ScopeType = group.ScopeType
	input.TenantID = group.TenantID
	input.Source = group.Source
	normalized, err := normalizeIAMGroupInput(input, false)
	if err != nil {
		return IAMGroup{}, err
	}

	row, err := s.queries.UpdateIAMGroup(ctx, db.UpdateIAMGroupParams{
		GroupType:   normalized.GroupType,
		Name:        normalized.Name,
		DisplayName: normalized.DisplayName,
		Description: normalized.Description,
		ID:          group.ID,
	})
	if isUniqueViolation(err) {
		return IAMGroup{}, ErrIAMGroupDuplicate
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMGroup{}, ErrIAMGroupNotFound
	}
	if err != nil {
		return IAMGroup{}, fmt.Errorf("update iam group: %w", err)
	}
	updated := iamGroupFromDB(row)
	auditCtx.TenantID = updated.TenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group.update",
		TargetType:   "iam_group",
		TargetID:     updated.PublicID,
		Metadata:     iamGroupAuditMetadata(updated),
	})
	return updated, nil
}

func (s *IAMGroupService) ArchiveGroup(ctx context.Context, actorUserID int64, groupPublicID string, auditCtx AuditContext) error {
	if err := s.ensureConfigured(true); err != nil {
		return err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return err
	}
	if err := ensureIAMGroupMutable(group); err != nil {
		s.recordIAMGroupBlockedLocalMutation(ctx, group, "archive", err, auditCtx)
		return err
	}
	row, err := s.queries.ArchiveIAMGroup(ctx, group.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrIAMGroupNotFound
	}
	if err != nil {
		return fmt.Errorf("archive iam group: %w", err)
	}
	archived := iamGroupFromDB(row)
	auditCtx.TenantID = archived.TenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group.archive",
		TargetType:   "iam_group",
		TargetID:     archived.PublicID,
		Metadata:     iamGroupAuditMetadata(archived),
	})
	return nil
}

func (s *IAMGroupService) AddMember(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, expiresAt *time.Time, auditCtx AuditContext) error {
	return s.addPrincipal(ctx, actorUserID, groupPublicID, userPublicID, expiresAt, false, auditCtx)
}

func (s *IAMGroupService) RemoveMember(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, auditCtx AuditContext) error {
	return s.removePrincipal(ctx, actorUserID, groupPublicID, userPublicID, false, auditCtx)
}

func (s *IAMGroupService) CreateJoinRequest(ctx context.Context, requesterUserID, tenantID int64, groupPublicID string, input IAMGroupJoinRequestInput, auditCtx AuditContext) (IAMGroupJoinRequest, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroupJoinRequest{}, err
	}
	normalized, err := normalizeIAMGroupJoinRequestInput(input)
	if err != nil {
		return IAMGroupJoinRequest{}, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroupJoinRequest{}, err
	}
	if !iamGroupInTenant(group, tenantID) || group.Status != IAMGroupStatusActive {
		return IAMGroupJoinRequest{}, ErrIAMGroupNotFound
	}
	if err := ensureIAMGroupMutable(group); err != nil {
		return IAMGroupJoinRequest{}, err
	}
	if err := s.validateGroupUser(ctx, group.TenantID, requesterUserID); err != nil {
		return IAMGroupJoinRequest{}, err
	}
	member, err := s.queries.UserIsActiveIAMGroupMember(ctx, db.UserIsActiveIAMGroupMemberParams{GroupID: group.ID, UserID: requesterUserID})
	if err != nil {
		return IAMGroupJoinRequest{}, fmt.Errorf("check iam group member: %w", err)
	}
	if member {
		return IAMGroupJoinRequest{}, ErrIAMGroupAlreadyMember
	}
	row, err := s.queries.CreateIAMGroupJoinRequest(ctx, db.CreateIAMGroupJoinRequestParams{
		TenantID:           tenantID,
		GroupID:            group.ID,
		RequesterUserID:    requesterUserID,
		Reason:             normalized.Reason,
		RequestedExpiresAt: timestamptzFromPtr(normalized.RequestedExpiresAt),
	})
	if isUniqueViolation(err) {
		return IAMGroupJoinRequest{}, ErrIAMGroupJoinRequestDuplicate
	}
	if err != nil {
		return IAMGroupJoinRequest{}, fmt.Errorf("create iam group join request: %w", err)
	}
	out, err := s.iamGroupJoinRequestFromDB(ctx, row, group)
	if err != nil {
		return IAMGroupJoinRequest{}, err
	}
	auditCtx.TenantID = &tenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group_join_request.create",
		TargetType:   "iam_group",
		TargetID:     group.PublicID,
		Metadata: map[string]any{
			"requestPublicId": out.PublicID,
			"expiresAt":       normalized.RequestedExpiresAt,
		},
	})
	return out, nil
}

func (s *IAMGroupService) ListJoinRequestsForRequester(ctx context.Context, requesterUserID, tenantID int64, status string, limit int32) ([]IAMGroupJoinRequest, error) {
	if err := s.ensureConfigured(false); err != nil {
		return nil, err
	}
	status, err := normalizeIAMGroupJoinRequestStatusFilter(status)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.queries.ListIAMGroupJoinRequestsForRequester(ctx, db.ListIAMGroupJoinRequestsForRequesterParams{
		TenantID:        tenantID,
		RequesterUserID: requesterUserID,
		Status:          status,
		LimitCount:      limit,
	})
	if err != nil {
		return nil, fmt.Errorf("list iam group join requests for requester: %w", err)
	}
	return iamGroupJoinRequestsFromRequesterRows(rows), nil
}

func (s *IAMGroupService) ListJoinRequestsForGroup(ctx context.Context, tenantID int64, groupPublicID, status string, limit int32) ([]IAMGroupJoinRequest, error) {
	if err := s.ensureConfigured(false); err != nil {
		return nil, err
	}
	status, err := normalizeIAMGroupJoinRequestStatusFilter(status)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return nil, err
	}
	if !iamGroupInTenant(group, tenantID) {
		return nil, ErrIAMGroupNotFound
	}
	rows, err := s.queries.ListIAMGroupJoinRequestsForGroup(ctx, db.ListIAMGroupJoinRequestsForGroupParams{
		TenantID:   tenantID,
		GroupID:    group.ID,
		Status:     status,
		LimitCount: limit,
	})
	if err != nil {
		return nil, fmt.Errorf("list iam group join requests for group: %w", err)
	}
	return iamGroupJoinRequestsFromGroupRows(rows), nil
}

func (s *IAMGroupService) ApproveJoinRequest(ctx context.Context, actorUserID, tenantID int64, groupPublicID, requestPublicID string, input IAMGroupJoinRequestDecisionInput, auditCtx AuditContext) (IAMGroupJoinRequest, error) {
	return s.decideJoinRequest(ctx, actorUserID, tenantID, groupPublicID, requestPublicID, IAMGroupJoinRequestStatusApproved, input, auditCtx)
}

func (s *IAMGroupService) RejectJoinRequest(ctx context.Context, actorUserID, tenantID int64, groupPublicID, requestPublicID string, input IAMGroupJoinRequestDecisionInput, auditCtx AuditContext) (IAMGroupJoinRequest, error) {
	return s.decideJoinRequest(ctx, actorUserID, tenantID, groupPublicID, requestPublicID, IAMGroupJoinRequestStatusRejected, input, auditCtx)
}

func (s *IAMGroupService) CancelJoinRequest(ctx context.Context, actorUserID, tenantID int64, groupPublicID, requestPublicID string, auditCtx AuditContext) (IAMGroupJoinRequest, error) {
	return s.decideJoinRequest(ctx, actorUserID, tenantID, groupPublicID, requestPublicID, IAMGroupJoinRequestStatusCancelled, IAMGroupJoinRequestDecisionInput{}, auditCtx)
}

func (s *IAMGroupService) UpdateMemberExpiry(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, expiresAt *time.Time, auditCtx AuditContext) (IAMGroupPrincipal, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroupPrincipal{}, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroupPrincipal{}, err
	}
	if err := ensureIAMGroupMutable(group); err != nil {
		s.recordIAMGroupBlockedLocalMutation(ctx, group, "member_expiry_update", err, auditCtx)
		return IAMGroupPrincipal{}, err
	}
	if group.Status != IAMGroupStatusActive {
		return IAMGroupPrincipal{}, ErrIAMGroupNotFound
	}
	userID, err := s.userIDForPublicID(ctx, group.TenantID, userPublicID)
	if err != nil {
		return IAMGroupPrincipal{}, err
	}
	row, err := s.queries.UpdateIAMGroupMemberExpiry(ctx, db.UpdateIAMGroupMemberExpiryParams{
		GroupID:   group.ID,
		UserID:    userID,
		ExpiresAt: timestamptzFromPtr(expiresAt),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMGroupPrincipal{}, ErrIAMGroupNotFound
	}
	if err != nil {
		return IAMGroupPrincipal{}, fmt.Errorf("update iam group member expiry: %w", err)
	}
	if err := s.resyncMemberRuntimePermissions(ctx, actorUserID, group, userPublicID, expiresAt); err != nil {
		return IAMGroupPrincipal{}, err
	}
	auditCtx.TenantID = group.TenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group_member.expiry_update",
		TargetType:   "iam_group",
		TargetID:     group.PublicID,
		Metadata: map[string]any{
			"userPublicId": userPublicID,
			"expiresAt":    expiresAt,
		},
	})
	return s.principalFromMemberRow(ctx, row, userPublicID, expiresAt)
}

func (s *IAMGroupService) AddOwner(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, auditCtx AuditContext) error {
	return s.addPrincipal(ctx, actorUserID, groupPublicID, userPublicID, nil, true, auditCtx)
}

func (s *IAMGroupService) RemoveOwner(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, auditCtx AuditContext) error {
	return s.removePrincipal(ctx, actorUserID, groupPublicID, userPublicID, true, auditCtx)
}

func (s *IAMGroupService) ListBindings(ctx context.Context, groupPublicID string) (IAMGroup, []IAMGroupBinding, error) {
	if err := s.ensureConfigured(false); err != nil {
		return IAMGroup{}, nil, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroup{}, nil, err
	}
	rows, err := s.queries.ListIAMGroupBindingsForGroup(ctx, group.ID)
	if err != nil {
		return IAMGroup{}, nil, fmt.Errorf("list iam group bindings: %w", err)
	}
	items := make([]IAMGroupBinding, 0, len(rows))
	for _, row := range rows {
		items = append(items, iamGroupBindingFromListRow(row))
	}
	return group, items, nil
}

func (s *IAMGroupService) ReplaceTenantRoleBindings(ctx context.Context, actorUserID int64, groupPublicID string, scopeTenantID int64, inputs []IAMGroupBindingInput, auditCtx AuditContext) ([]IAMGroupBinding, error) {
	if err := s.ensureConfigured(true); err != nil {
		return nil, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return nil, err
	}
	if err := validateIAMGroupTenantBindingScope(group, scopeTenantID); err != nil {
		return nil, err
	}
	normalized, err := normalizeIAMGroupBindingInputs(inputs)
	if err != nil {
		return nil, err
	}
	if len(normalized) > 0 {
		if err := s.ensureSCIMGroupTenantAllowed(ctx, group, scopeTenantID); err != nil {
			return nil, err
		}
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin iam group binding transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()
	qtx := s.queries.WithTx(tx)

	roleCodes := make([]string, 0, len(normalized))
	for _, input := range normalized {
		roleCodes = append(roleCodes, input.RoleCode)
		if _, err := qtx.CreateIAMGroupBinding(ctx, db.CreateIAMGroupBindingParams{
			GroupID:         group.ID,
			ScopeTenantID:   scopeTenantID,
			RoleCode:        input.RoleCode,
			ExpiresAt:       timestamptzFromPtr(input.ExpiresAt),
			ConditionsJson:  iamPolicyConditionsJSON(*input.Conditions),
			CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		}); err != nil {
			return nil, fmt.Errorf("upsert iam group binding: %w", err)
		}
	}
	if _, err := qtx.RevokeIAMGroupBindingsForGroupTenantExceptRoles(ctx, db.RevokeIAMGroupBindingsForGroupTenantExceptRolesParams{
		RevokedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		GroupID:         group.ID,
		ScopeTenantID:   scopeTenantID,
		RoleCodes:       roleCodes,
	}); err != nil {
		return nil, fmt.Errorf("revoke stale iam group bindings: %w", err)
	}

	rows, err := qtx.ListIAMGroupBindingsForGroup(ctx, group.ID)
	if err != nil {
		return nil, fmt.Errorf("list updated iam group bindings: %w", err)
	}
	bindings := make([]IAMGroupBinding, 0, len(rows))
	for _, row := range rows {
		if row.ScopeTenantID == scopeTenantID {
			bindings = append(bindings, iamGroupBindingFromListRow(row))
		}
	}
	auditCtx.TenantID = &scopeTenantID
	if err := s.audit.RecordWithQueries(ctx, qtx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group_binding.upsert",
		TargetType:   "iam_group",
		TargetID:     group.PublicID,
		Metadata: map[string]any{
			"groupScopeType": group.ScopeType,
			"scopeTenantId":  scopeTenantID,
			"roleCodes":      roleCodes,
		},
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit iam group binding transaction: %w", err)
	}
	return bindings, nil
}

func (s *IAMGroupService) CreateTenantRoleBinding(ctx context.Context, actorUserID int64, groupPublicID string, scopeTenantID int64, input IAMGroupBindingInput, auditCtx AuditContext) (IAMGroupBinding, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroupBinding{}, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroupBinding{}, err
	}
	if err := validateIAMGroupTenantBindingScope(group, scopeTenantID); err != nil {
		return IAMGroupBinding{}, err
	}
	normalized, err := normalizeIAMGroupBindingInputs([]IAMGroupBindingInput{input})
	if err != nil {
		return IAMGroupBinding{}, err
	}
	if len(normalized) != 1 {
		return IAMGroupBinding{}, ErrIAMGroupBindingRole
	}
	if err := s.ensureSCIMGroupTenantAllowed(ctx, group, scopeTenantID); err != nil {
		return IAMGroupBinding{}, err
	}
	row, err := s.queries.CreateIAMGroupBinding(ctx, db.CreateIAMGroupBindingParams{
		GroupID:         group.ID,
		ScopeTenantID:   scopeTenantID,
		RoleCode:        normalized[0].RoleCode,
		ExpiresAt:       timestamptzFromPtr(normalized[0].ExpiresAt),
		ConditionsJson:  iamPolicyConditionsJSON(*normalized[0].Conditions),
		CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
	})
	if err != nil {
		return IAMGroupBinding{}, fmt.Errorf("create iam group binding: %w", err)
	}
	binding := iamGroupBindingFromDB(row)
	auditCtx.TenantID = &scopeTenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group_binding.create",
		TargetType:   "iam_group_binding",
		TargetID:     binding.PublicID,
		Metadata: map[string]any{
			"groupPublicId": group.PublicID,
			"scopeTenantId": scopeTenantID,
			"roleCode":      binding.RoleCode,
		},
	})
	return binding, nil
}

func (s *IAMGroupService) RevokeBinding(ctx context.Context, actorUserID int64, groupPublicID, bindingPublicID string, auditCtx AuditContext) (IAMGroupBinding, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroupBinding{}, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroupBinding{}, err
	}
	bindingID, err := uuid.Parse(strings.TrimSpace(bindingPublicID))
	if err != nil {
		return IAMGroupBinding{}, ErrIAMGroupNotFound
	}
	row, err := s.queries.RevokeIAMGroupBinding(ctx, db.RevokeIAMGroupBindingParams{
		RevokedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		PublicID:        bindingID,
		GroupID:         group.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMGroupBinding{}, ErrIAMGroupNotFound
	}
	if err != nil {
		return IAMGroupBinding{}, fmt.Errorf("revoke iam group binding: %w", err)
	}
	binding := iamGroupBindingFromDB(row)
	auditCtx.TenantID = &binding.ScopeTenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group_binding.revoke",
		TargetType:   "iam_group_binding",
		TargetID:     binding.PublicID,
		Metadata: map[string]any{
			"groupPublicId": group.PublicID,
			"scopeTenantId": binding.ScopeTenantID,
			"roleCode":      binding.RoleCode,
		},
	})
	return binding, nil
}

func (s *IAMGroupService) ListDriveBindings(ctx context.Context, groupPublicID string) (IAMGroup, []IAMGroupDriveBinding, error) {
	if err := s.ensureConfigured(false); err != nil {
		return IAMGroup{}, nil, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroup{}, nil, err
	}
	rows, err := s.queries.ListIAMGroupDriveBindingsForGroup(ctx, group.ID)
	if err != nil {
		return IAMGroup{}, nil, fmt.Errorf("list iam group drive bindings: %w", err)
	}
	items := make([]IAMGroupDriveBinding, 0, len(rows))
	for _, row := range rows {
		items = append(items, iamGroupDriveBindingFromListRow(row))
	}
	return group, items, nil
}

func (s *IAMGroupService) CreateDriveBinding(ctx context.Context, actorUserID int64, groupPublicID string, scopeTenantID int64, input IAMGroupDriveBindingInput, auditCtx AuditContext) (IAMGroupDriveBinding, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroupDriveBinding{}, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroupDriveBinding{}, err
	}
	if err := validateIAMGroupDriveBindingScope(group, scopeTenantID); err != nil {
		return IAMGroupDriveBinding{}, err
	}
	if err := s.ensureSCIMGroupTenantAllowed(ctx, group, scopeTenantID); err != nil {
		return IAMGroupDriveBinding{}, err
	}
	normalized, err := normalizeIAMGroupDriveBindingInput(input)
	if err != nil {
		return IAMGroupDriveBinding{}, err
	}
	resource, err := s.resolveDriveBindingResource(ctx, scopeTenantID, normalized.ScopeType, normalized.ResourcePublicID)
	if err != nil {
		return IAMGroupDriveBinding{}, err
	}

	row, err := s.queries.CreateIAMGroupDriveBinding(ctx, db.CreateIAMGroupDriveBindingParams{
		GroupID:         group.ID,
		ScopeType:       normalized.ScopeType,
		ScopeTenantID:   scopeTenantID,
		ScopeResourceID: pgtype.Int8{Int64: resource.ID, Valid: true},
		RoleCode:        normalized.RoleCode,
		ExpiresAt:       timestamptzFromPtr(normalized.ExpiresAt),
		ConditionsJson:  iamPolicyConditionsJSON(*normalized.Conditions),
		CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
	})
	if err != nil {
		return IAMGroupDriveBinding{}, fmt.Errorf("create iam group drive binding: %w", err)
	}
	binding := iamGroupDriveBindingFromDB(row, resource.PublicID.String(), resource.Name)
	if err := s.deleteDriveBindingTuples(ctx, group, binding); err != nil {
		synced := s.markDriveBindingSyncError(ctx, binding, err)
		return synced, nil
	}
	if err := s.writeDriveBindingTuples(ctx, group, binding); err != nil {
		synced := s.markDriveBindingSyncError(ctx, binding, err)
		auditCtx.TenantID = &scopeTenantID
		s.audit.RecordBestEffort(ctx, AuditEventInput{
			AuditContext: auditCtx,
			Action:       "iam_group_drive_binding.sync_failed",
			TargetType:   "iam_group_binding",
			TargetID:     binding.PublicID,
			Metadata: map[string]any{
				"groupPublicId":      group.PublicID,
				"scopeType":          binding.ScopeType,
				"scopeResourceId":    binding.ScopeResourcePublicID,
				"roleCode":           binding.RoleCode,
				"expiresAt":          binding.ExpiresAt,
				"syncErrorTruncated": synced.SyncError,
			},
		})
		return synced, nil
	}
	active, err := s.queries.MarkIAMGroupBindingActive(ctx, binding.ID)
	if err != nil {
		_ = s.deleteDriveBindingTuples(context.Background(), group, binding)
		return IAMGroupDriveBinding{}, fmt.Errorf("mark iam group drive binding active: %w", err)
	}
	binding = iamGroupDriveBindingFromDB(active, resource.PublicID.String(), resource.Name)
	auditCtx.TenantID = &scopeTenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group_drive_binding.create",
		TargetType:   "iam_group_binding",
		TargetID:     binding.PublicID,
		Metadata: map[string]any{
			"groupPublicId":   group.PublicID,
			"scopeType":       binding.ScopeType,
			"scopeResourceId": binding.ScopeResourcePublicID,
			"roleCode":        binding.RoleCode,
			"expiresAt":       binding.ExpiresAt,
		},
	})
	return binding, nil
}

func (s *IAMGroupService) RevokeDriveBinding(ctx context.Context, actorUserID int64, groupPublicID, bindingPublicID string, auditCtx AuditContext) (IAMGroupDriveBinding, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroupDriveBinding{}, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroupDriveBinding{}, err
	}
	bindingID, err := uuid.Parse(strings.TrimSpace(bindingPublicID))
	if err != nil {
		return IAMGroupDriveBinding{}, ErrIAMGroupNotFound
	}
	row, err := s.queries.GetIAMGroupDriveBindingByPublicIDForGroup(ctx, db.GetIAMGroupDriveBindingByPublicIDForGroupParams{
		PublicID: bindingID,
		GroupID:  group.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMGroupDriveBinding{}, ErrIAMGroupNotFound
	}
	if err != nil {
		return IAMGroupDriveBinding{}, fmt.Errorf("get iam group drive binding: %w", err)
	}
	binding := iamGroupDriveBindingFromGetRow(row)
	if binding.Status == IAMGroupBindingStatusActive {
		if err := s.deleteDriveBindingTuples(ctx, group, binding); err != nil {
			return IAMGroupDriveBinding{}, err
		}
	}
	revoked, err := s.queries.RevokeIAMGroupDriveBindingByID(ctx, db.RevokeIAMGroupDriveBindingByIDParams{
		RevokedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		ID:              binding.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMGroupDriveBinding{}, ErrIAMGroupNotFound
	}
	if err != nil {
		return IAMGroupDriveBinding{}, fmt.Errorf("revoke iam group drive binding: %w", err)
	}
	if err := s.syncRuntimeBindingMembersIfNeeded(ctx, actorUserID, group); err != nil {
		return IAMGroupDriveBinding{}, err
	}
	binding.Status = revoked.Status
	binding.RevokedByUserID = int64PtrFromInt8(revoked.RevokedByUserID)
	binding.RevokedAt = timePtrFromTimestamptz(revoked.RevokedAt)
	binding.UpdatedAt = revoked.UpdatedAt
	auditCtx.TenantID = &binding.ScopeTenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group_drive_binding.revoke",
		TargetType:   "iam_group_binding",
		TargetID:     binding.PublicID,
		Metadata: map[string]any{
			"groupPublicId":   group.PublicID,
			"scopeType":       binding.ScopeType,
			"scopeResourceId": binding.ScopeResourcePublicID,
			"roleCode":        binding.RoleCode,
		},
	})
	return binding, nil
}

func (s *IAMGroupService) ListDataAccessBindings(ctx context.Context, groupPublicID string) (IAMGroup, []IAMGroupDataAccessBinding, error) {
	if err := s.ensureConfigured(false); err != nil {
		return IAMGroup{}, nil, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroup{}, nil, err
	}
	rows, err := s.queries.ListIAMGroupDataAccessBindingsForGroup(ctx, group.ID)
	if err != nil {
		return IAMGroup{}, nil, fmt.Errorf("list iam group data access bindings: %w", err)
	}
	items := make([]IAMGroupDataAccessBinding, 0, len(rows))
	for _, row := range rows {
		items = append(items, iamGroupDataAccessBindingFromListRow(row))
	}
	return group, items, nil
}

func (s *IAMGroupService) CreateDataAccessBinding(ctx context.Context, actorUserID int64, groupPublicID string, scopeTenantID int64, input IAMGroupDataAccessBindingInput, auditCtx AuditContext) (IAMGroupDataAccessBinding, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroupDataAccessBinding{}, err
	}
	if s.data == nil {
		return IAMGroupDataAccessBinding{}, fmt.Errorf("%w: dataset authorization service is not configured", ErrIAMGroupBindingSync)
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroupDataAccessBinding{}, err
	}
	if err := validateIAMGroupDataAccessBindingScope(group, scopeTenantID); err != nil {
		return IAMGroupDataAccessBinding{}, err
	}
	if err := s.ensureSCIMGroupTenantAllowed(ctx, group, scopeTenantID); err != nil {
		return IAMGroupDataAccessBinding{}, err
	}
	normalized, err := normalizeIAMGroupDataAccessBindingInput(input)
	if err != nil {
		return IAMGroupDataAccessBinding{}, err
	}
	var resource db.ResolveIAMGroupDataAccessResourceRow
	if normalized.ScopeType != IAMGroupScopeDataScope {
		resource, err = s.resolveDataAccessBindingResource(ctx, scopeTenantID, normalized.ScopeType, normalized.ResourcePublicID)
		if err != nil {
			return IAMGroupDataAccessBinding{}, err
		}
	}
	var row db.IamGroupBinding
	if normalized.ScopeType == IAMGroupScopeDataScope {
		row, err = s.queries.CreateIAMGroupDataScopeBinding(ctx, db.CreateIAMGroupDataScopeBindingParams{
			GroupID:         group.ID,
			ScopeTenantID:   scopeTenantID,
			RoleCode:        normalized.RoleCode,
			ExpiresAt:       timestamptzFromPtr(normalized.ExpiresAt),
			ConditionsJson:  iamPolicyConditionsJSON(*normalized.Conditions),
			CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		})
	} else {
		row, err = s.queries.CreateIAMGroupDataResourceBinding(ctx, db.CreateIAMGroupDataResourceBindingParams{
			GroupID:         group.ID,
			ScopeType:       normalized.ScopeType,
			ScopeTenantID:   scopeTenantID,
			ScopeResourceID: pgtype.Int8{Int64: resource.ID, Valid: true},
			RoleCode:        normalized.RoleCode,
			ExpiresAt:       timestamptzFromPtr(normalized.ExpiresAt),
			ConditionsJson:  iamPolicyConditionsJSON(*normalized.Conditions),
			CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		})
	}
	if err != nil {
		return IAMGroupDataAccessBinding{}, fmt.Errorf("create iam group data access binding: %w", err)
	}
	binding := iamGroupDataAccessBindingFromDB(row, resource.PublicID.String(), resource.Name)
	if err := s.deleteDataAccessBinding(ctx, group, binding); err != nil {
		synced := s.markDataAccessBindingSyncError(ctx, binding, err)
		return synced, nil
	}
	if err := s.writeDataAccessBinding(ctx, group, binding); err != nil {
		synced := s.markDataAccessBindingSyncError(ctx, binding, err)
		auditCtx.TenantID = &scopeTenantID
		s.audit.RecordBestEffort(ctx, AuditEventInput{
			AuditContext: auditCtx,
			Action:       "iam_group_data_access_binding.sync_failed",
			TargetType:   "iam_group_binding",
			TargetID:     binding.PublicID,
			Metadata: map[string]any{
				"groupPublicId":      group.PublicID,
				"scopeType":          binding.ScopeType,
				"scopeResourceId":    binding.ScopeResourcePublicID,
				"roleCode":           binding.RoleCode,
				"expiresAt":          binding.ExpiresAt,
				"syncErrorTruncated": synced.SyncError,
			},
		})
		return synced, nil
	}
	if err := s.syncRuntimeBindingMembersIfNeeded(ctx, actorUserID, group); err != nil {
		synced := s.markDataAccessBindingSyncError(ctx, binding, err)
		_ = s.deleteDataAccessBinding(context.Background(), group, binding)
		return synced, nil
	}
	active, err := s.queries.MarkIAMGroupBindingActive(ctx, binding.ID)
	if err != nil {
		_ = s.deleteDataAccessBinding(context.Background(), group, binding)
		return IAMGroupDataAccessBinding{}, fmt.Errorf("mark iam group data access binding active: %w", err)
	}
	binding = iamGroupDataAccessBindingFromDB(active, resource.PublicID.String(), resource.Name)
	auditCtx.TenantID = &scopeTenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group_data_access_binding.create",
		TargetType:   "iam_group_binding",
		TargetID:     binding.PublicID,
		Metadata: map[string]any{
			"groupPublicId":   group.PublicID,
			"scopeType":       binding.ScopeType,
			"scopeResourceId": binding.ScopeResourcePublicID,
			"roleCode":        binding.RoleCode,
			"expiresAt":       binding.ExpiresAt,
		},
	})
	return binding, nil
}

func (s *IAMGroupService) RevokeDataAccessBinding(ctx context.Context, actorUserID int64, groupPublicID, bindingPublicID string, auditCtx AuditContext) (IAMGroupDataAccessBinding, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroupDataAccessBinding{}, err
	}
	if s.data == nil {
		return IAMGroupDataAccessBinding{}, fmt.Errorf("%w: dataset authorization service is not configured", ErrIAMGroupBindingSync)
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroupDataAccessBinding{}, err
	}
	bindingID, err := uuid.Parse(strings.TrimSpace(bindingPublicID))
	if err != nil {
		return IAMGroupDataAccessBinding{}, ErrIAMGroupNotFound
	}
	row, err := s.queries.GetIAMGroupDataAccessBindingByPublicIDForGroup(ctx, db.GetIAMGroupDataAccessBindingByPublicIDForGroupParams{
		PublicID: bindingID,
		GroupID:  group.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMGroupDataAccessBinding{}, ErrIAMGroupNotFound
	}
	if err != nil {
		return IAMGroupDataAccessBinding{}, fmt.Errorf("get iam group data access binding: %w", err)
	}
	binding := iamGroupDataAccessBindingFromGetRow(row)
	if binding.Status == IAMGroupBindingStatusActive {
		if err := s.deleteDataAccessBinding(ctx, group, binding); err != nil {
			return IAMGroupDataAccessBinding{}, err
		}
	}
	revoked, err := s.queries.RevokeIAMGroupDataAccessBindingByID(ctx, db.RevokeIAMGroupDataAccessBindingByIDParams{
		RevokedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		ID:              binding.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMGroupDataAccessBinding{}, ErrIAMGroupNotFound
	}
	if err != nil {
		return IAMGroupDataAccessBinding{}, fmt.Errorf("revoke iam group data access binding: %w", err)
	}
	if err := s.syncRuntimeBindingMembersIfNeeded(ctx, actorUserID, group); err != nil {
		return IAMGroupDataAccessBinding{}, err
	}
	binding.Status = revoked.Status
	binding.RevokedByUserID = int64PtrFromInt8(revoked.RevokedByUserID)
	binding.RevokedAt = timePtrFromTimestamptz(revoked.RevokedAt)
	binding.UpdatedAt = revoked.UpdatedAt
	auditCtx.TenantID = &binding.ScopeTenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group_data_access_binding.revoke",
		TargetType:   "iam_group_binding",
		TargetID:     binding.PublicID,
		Metadata: map[string]any{
			"groupPublicId":   group.PublicID,
			"scopeType":       binding.ScopeType,
			"scopeResourceId": binding.ScopeResourcePublicID,
			"roleCode":        binding.RoleCode,
		},
	})
	return binding, nil
}

func (s *IAMGroupService) ListSCIMGroupTenantPolicies(ctx context.Context, groupPublicID string) (IAMGroup, []IAMGroupTenantPolicy, error) {
	if err := s.ensureConfigured(false); err != nil {
		return IAMGroup{}, nil, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroup{}, nil, err
	}
	if !iamGroupUsesTenantPolicy(group) {
		return IAMGroup{}, nil, ErrIAMGroupInvalidInput
	}
	rows, err := s.queries.ListIAMGroupTenantPolicies(ctx, group.ID)
	if err != nil {
		return IAMGroup{}, nil, fmt.Errorf("list iam group tenant policies: %w", err)
	}
	return group, iamGroupTenantPoliciesFromRows(rows), nil
}

func (s *IAMGroupService) ReplaceSCIMGroupTenantPolicies(ctx context.Context, actorUserID int64, groupPublicID string, tenantIDs []int64, auditCtx AuditContext) ([]IAMGroupTenantPolicy, error) {
	if err := s.ensureConfigured(true); err != nil {
		return nil, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return nil, err
	}
	if !iamGroupUsesTenantPolicy(group) {
		return nil, ErrIAMGroupInvalidInput
	}
	tenantIDs = normalizeInt64Set(tenantIDs)

	before, err := s.queries.ListIAMGroupTenantPolicies(ctx, group.ID)
	if err != nil {
		return nil, fmt.Errorf("list existing iam group tenant policies: %w", err)
	}
	next := make(map[int64]struct{}, len(tenantIDs))
	for _, tenantID := range tenantIDs {
		next[tenantID] = struct{}{}
		if _, err := s.queries.UpsertIAMGroupTenantPolicy(ctx, db.UpsertIAMGroupTenantPolicyParams{
			GroupID:         group.ID,
			TenantID:        tenantID,
			CreatedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		}); err != nil {
			return nil, fmt.Errorf("upsert iam group tenant policy: %w", err)
		}
	}
	if _, err := s.queries.RevokeIAMGroupTenantPoliciesExcept(ctx, db.RevokeIAMGroupTenantPoliciesExceptParams{
		RevokedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		GroupID:         group.ID,
		TenantIds:       tenantIDs,
	}); err != nil {
		return nil, fmt.Errorf("revoke stale iam group tenant policies: %w", err)
	}
	for _, row := range before {
		if _, ok := next[row.TenantID]; ok {
			continue
		}
		if err := s.cleanupExternallyManagedGroupBindingsForTenant(ctx, group, row.TenantID); err != nil {
			return nil, err
		}
	}

	rows, err := s.queries.ListIAMGroupTenantPolicies(ctx, group.ID)
	if err != nil {
		return nil, fmt.Errorf("list updated iam group tenant policies: %w", err)
	}
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group_tenant_policy.replace",
		TargetType:   "iam_group",
		TargetID:     group.PublicID,
		Metadata: map[string]any{
			"tenantIds": tenantIDs,
		},
	})
	return iamGroupTenantPoliciesFromRows(rows), nil
}

func (s *IAMGroupService) CleanupExternallyManagedGroupBindings(ctx context.Context, groupPublicID string) error {
	if err := s.ensureConfigured(true); err != nil {
		return err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return err
	}
	if group.Source != IAMGroupSourceSCIM && group.Source != IAMGroupSourceZitadel {
		return ErrIAMGroupInvalidInput
	}

	driveBindings, err := s.queries.ListIAMGroupDriveBindingsForGroup(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("list iam group drive bindings for cleanup: %w", err)
	}
	deleteMemberTuples := false
	for _, row := range driveBindings {
		binding := iamGroupDriveBindingFromListRow(row)
		if !iamGroupBindingRevocable(binding.Status) {
			continue
		}
		if binding.Status == IAMGroupBindingStatusActive {
			if err := s.deleteDriveBindingTuples(ctx, group, binding); err != nil {
				return err
			}
			deleteMemberTuples = true
		}
		if _, err := s.queries.RevokeIAMGroupDriveBindingByID(ctx, db.RevokeIAMGroupDriveBindingByIDParams{
			RevokedByUserID: pgtype.Int8{},
			ID:              binding.ID,
		}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("revoke iam group drive binding for cleanup: %w", err)
		}
	}
	dataBindings, err := s.queries.ListIAMGroupDataAccessBindingsForGroup(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("list iam group data access bindings for cleanup: %w", err)
	}
	for _, row := range dataBindings {
		binding := iamGroupDataAccessBindingFromListRow(row)
		if !iamGroupBindingRevocable(binding.Status) {
			continue
		}
		if binding.Status == IAMGroupBindingStatusActive {
			if s.data == nil {
				return fmt.Errorf("%w: dataset authorization service is not configured", ErrIAMGroupBindingSync)
			}
			if err := s.deleteDataAccessBinding(ctx, group, binding); err != nil {
				return err
			}
		}
		if _, err := s.queries.RevokeIAMGroupDataAccessBindingByID(ctx, db.RevokeIAMGroupDataAccessBindingByIDParams{
			RevokedByUserID: pgtype.Int8{},
			ID:              binding.ID,
		}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("revoke iam group data access binding for cleanup: %w", err)
		}
	}
	if deleteMemberTuples || len(dataBindings) > 0 {
		if err := s.syncRuntimeBindingMembersIfNeeded(ctx, 0, group); err != nil {
			return err
		}
	}

	tenantBindings, err := s.queries.ListIAMGroupBindingsForGroup(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("list iam group tenant bindings for cleanup: %w", err)
	}
	for _, row := range tenantBindings {
		binding := iamGroupBindingFromListRow(row)
		if binding.ScopeType != IAMGroupScopeTenant {
			continue
		}
		if !iamGroupBindingRevocable(binding.Status) {
			continue
		}
		bindingID, err := uuid.Parse(binding.PublicID)
		if err != nil {
			return fmt.Errorf("parse iam group binding public id for cleanup: %w", err)
		}
		if _, err := s.queries.RevokeIAMGroupBinding(ctx, db.RevokeIAMGroupBindingParams{
			RevokedByUserID: pgtype.Int8{},
			PublicID:        bindingID,
			GroupID:         group.ID,
		}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("revoke iam group tenant binding for cleanup: %w", err)
		}
	}
	return nil
}

func (s *IAMGroupService) ReplaceExternallyManagedGroupMembers(ctx context.Context, actorUserID int64, groupPublicID string, userIDs []int64) error {
	if err := s.ensureConfigured(true); err != nil {
		return err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return err
	}
	if group.Source != IAMGroupSourceSCIM && group.Source != IAMGroupSourceZitadel {
		return ErrIAMGroupExternal
	}
	oldMembers, err := s.queries.ListIAMGroupMembers(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("list externally managed iam group members: %w", err)
	}
	if err := s.queries.ReplaceIAMGroupMembers(ctx, db.ReplaceIAMGroupMembersParams{
		GroupID:       group.ID,
		UserIds:       uniqueInt64s(userIDs),
		AddedByUserID: int8FromPositiveInt64(actorUserID),
	}); err != nil {
		return fmt.Errorf("replace externally managed iam group members: %w", err)
	}
	for _, member := range oldMembers {
		if err := s.deleteRuntimeBindingMemberTupleIfNeeded(ctx, group, member.UserPublicID.String()); err != nil {
			return err
		}
	}
	currentMembers, err := s.queries.ListIAMGroupMembers(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("list refreshed externally managed iam group members: %w", err)
	}
	for _, member := range currentMembers {
		if err := s.writeRuntimeBindingMemberTupleIfNeeded(ctx, group, member.UserPublicID.String(), timePtrFromTimestamptz(member.ExpiresAt)); err != nil {
			return err
		}
	}
	return s.syncRuntimeBindingMembersIfNeeded(ctx, actorUserID, group)
}

func uniqueInt64s(values []int64) []int64 {
	seen := make(map[int64]struct{}, len(values))
	out := make([]int64, 0, len(values))
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func (s *IAMGroupService) ensureSCIMGroupTenantAllowed(ctx context.Context, group IAMGroup, tenantID int64) error {
	if !iamGroupUsesTenantPolicy(group) {
		return nil
	}
	allowed, err := s.queries.IAMGroupTenantPolicyAllows(ctx, db.IAMGroupTenantPolicyAllowsParams{
		GroupID:  group.ID,
		TenantID: tenantID,
	})
	if err != nil {
		return fmt.Errorf("check iam group tenant policy: %w", err)
	}
	if !allowed {
		return ErrIAMGroupTenantPolicy
	}
	return nil
}

func iamGroupUsesTenantPolicy(group IAMGroup) bool {
	return group.Source == IAMGroupSourceSCIM || group.Source == IAMGroupSourceZitadel
}

func (s *IAMGroupService) cleanupExternallyManagedGroupBindingsForTenant(ctx context.Context, group IAMGroup, tenantID int64) error {
	driveBindings, err := s.queries.ListIAMGroupDriveBindingsForGroup(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("list iam group drive bindings for tenant cleanup: %w", err)
	}
	for _, row := range driveBindings {
		binding := iamGroupDriveBindingFromListRow(row)
		if binding.ScopeTenantID != tenantID || !iamGroupBindingRevocable(binding.Status) {
			continue
		}
		if binding.Status == IAMGroupBindingStatusActive {
			if err := s.deleteDriveBindingTuples(ctx, group, binding); err != nil {
				return err
			}
		}
		if _, err := s.queries.RevokeIAMGroupDriveBindingByID(ctx, db.RevokeIAMGroupDriveBindingByIDParams{
			RevokedByUserID: pgtype.Int8{},
			ID:              binding.ID,
		}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("revoke iam group drive binding for tenant cleanup: %w", err)
		}
	}
	dataBindings, err := s.queries.ListIAMGroupDataAccessBindingsForGroup(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("list iam group data access bindings for tenant cleanup: %w", err)
	}
	for _, row := range dataBindings {
		binding := iamGroupDataAccessBindingFromListRow(row)
		if binding.ScopeTenantID != tenantID || !iamGroupBindingRevocable(binding.Status) {
			continue
		}
		if binding.Status == IAMGroupBindingStatusActive {
			if s.data == nil {
				return fmt.Errorf("%w: dataset authorization service is not configured", ErrIAMGroupBindingSync)
			}
			if err := s.deleteDataAccessBinding(ctx, group, binding); err != nil {
				return err
			}
		}
		if _, err := s.queries.RevokeIAMGroupDataAccessBindingByID(ctx, db.RevokeIAMGroupDataAccessBindingByIDParams{
			RevokedByUserID: pgtype.Int8{},
			ID:              binding.ID,
		}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("revoke iam group data access binding for tenant cleanup: %w", err)
		}
	}
	if err := s.syncRuntimeBindingMembersIfNeeded(ctx, 0, group); err != nil {
		return err
	}

	tenantBindings, err := s.queries.ListIAMGroupBindingsForGroup(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("list iam group tenant bindings for tenant cleanup: %w", err)
	}
	for _, row := range tenantBindings {
		binding := iamGroupBindingFromListRow(row)
		if binding.ScopeType != IAMGroupScopeTenant || binding.ScopeTenantID != tenantID || !iamGroupBindingRevocable(binding.Status) {
			continue
		}
		bindingID, err := uuid.Parse(binding.PublicID)
		if err != nil {
			return fmt.Errorf("parse iam group binding public id for tenant cleanup: %w", err)
		}
		if _, err := s.queries.RevokeIAMGroupBinding(ctx, db.RevokeIAMGroupBindingParams{
			RevokedByUserID: pgtype.Int8{},
			PublicID:        bindingID,
			GroupID:         group.ID,
		}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("revoke iam group tenant binding for tenant cleanup: %w", err)
		}
	}
	return nil
}

func (s *IAMGroupService) IsOwner(ctx context.Context, groupPublicID string, userID int64) (bool, error) {
	if err := s.ensureConfigured(false); err != nil {
		return false, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return false, err
	}
	return s.queries.UserIsIAMGroupOwner(ctx, db.UserIsIAMGroupOwnerParams{GroupID: group.ID, UserID: userID})
}

func (s *IAMGroupService) addPrincipal(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, expiresAt *time.Time, owner bool, auditCtx AuditContext) error {
	if err := s.ensureConfigured(true); err != nil {
		return err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return err
	}
	if err := ensureIAMGroupMutable(group); err != nil {
		if owner {
			s.recordIAMGroupBlockedLocalMutation(ctx, group, "owner_add", err, auditCtx)
		} else {
			s.recordIAMGroupBlockedLocalMutation(ctx, group, "member_add", err, auditCtx)
		}
		return err
	}
	if group.Status != IAMGroupStatusActive {
		return ErrIAMGroupNotFound
	}
	userID, err := s.userIDForPublicID(ctx, group.TenantID, userPublicID)
	if err != nil {
		return err
	}
	auditCtx.TenantID = group.TenantID
	action := "iam_group_member.add"
	if owner {
		action = "iam_group_owner.add"
		_, err = s.queries.AddIAMGroupOwner(ctx, db.AddIAMGroupOwnerParams{
			GroupID:       group.ID,
			UserID:        userID,
			AddedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		})
	} else {
		_, err = s.queries.AddIAMGroupMember(ctx, db.AddIAMGroupMemberParams{
			GroupID:       group.ID,
			UserID:        userID,
			AddedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
			ExpiresAt:     timestamptzFromPtr(expiresAt),
		})
	}
	if isUniqueViolation(err) {
		return ErrIAMGroupDuplicate
	}
	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	if !owner {
		if err := s.writeRuntimeBindingMemberTupleIfNeeded(ctx, group, userPublicID, expiresAt); err != nil {
			_, _ = s.queries.RemoveIAMGroupMember(context.Background(), db.RemoveIAMGroupMemberParams{GroupID: group.ID, UserID: userID})
			return err
		}
		if err := s.syncRuntimeBindingMembersIfNeeded(ctx, actorUserID, group); err != nil {
			_, _ = s.queries.RemoveIAMGroupMember(context.Background(), db.RemoveIAMGroupMemberParams{GroupID: group.ID, UserID: userID})
			return err
		}
	}
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       action,
		TargetType:   "iam_group",
		TargetID:     group.PublicID,
		Metadata: map[string]any{
			"userPublicId": userPublicID,
			"expiresAt":    expiresAt,
		},
	})
	return nil
}

func (s *IAMGroupService) removePrincipal(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, owner bool, auditCtx AuditContext) error {
	if err := s.ensureConfigured(true); err != nil {
		return err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return err
	}
	if err := ensureIAMGroupMutable(group); err != nil {
		if owner {
			s.recordIAMGroupBlockedLocalMutation(ctx, group, "owner_remove", err, auditCtx)
		} else {
			s.recordIAMGroupBlockedLocalMutation(ctx, group, "member_remove", err, auditCtx)
		}
		return err
	}
	userID, err := s.userIDForPublicID(ctx, group.TenantID, userPublicID)
	if err != nil {
		return err
	}
	if owner {
		count, err := s.queries.CountIAMGroupOwners(ctx, group.ID)
		if err != nil {
			return fmt.Errorf("count iam group owners: %w", err)
		}
		if count <= 1 {
			return ErrIAMGroupLastOwner
		}
	}
	action := "iam_group_member.remove"
	if owner {
		action = "iam_group_owner.remove"
		_, err = s.queries.RemoveIAMGroupOwner(ctx, db.RemoveIAMGroupOwnerParams{GroupID: group.ID, UserID: userID})
	} else {
		if err := s.deleteRuntimeBindingMemberTupleIfNeeded(ctx, group, userPublicID); err != nil {
			return err
		}
		_, err = s.queries.RemoveIAMGroupMember(ctx, db.RemoveIAMGroupMemberParams{GroupID: group.ID, UserID: userID})
		if err == nil {
			err = s.syncRuntimeBindingMembersIfNeeded(ctx, actorUserID, group)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrIAMGroupNotFound
	}
	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	auditCtx.TenantID = group.TenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       action,
		TargetType:   "iam_group",
		TargetID:     group.PublicID,
		Metadata: map[string]any{
			"userPublicId": userPublicID,
		},
	})
	return nil
}

func (s *IAMGroupService) decideJoinRequest(ctx context.Context, actorUserID, tenantID int64, groupPublicID, requestPublicID, status string, input IAMGroupJoinRequestDecisionInput, auditCtx AuditContext) (IAMGroupJoinRequest, error) {
	if err := s.ensureConfigured(true); err != nil {
		return IAMGroupJoinRequest{}, err
	}
	note, err := normalizeIAMGroupDecisionNote(input.DecisionNote)
	if err != nil {
		return IAMGroupJoinRequest{}, err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
		return IAMGroupJoinRequest{}, err
	}
	if !iamGroupInTenant(group, tenantID) || group.Status != IAMGroupStatusActive {
		return IAMGroupJoinRequest{}, ErrIAMGroupNotFound
	}
	if err := ensureIAMGroupMutable(group); err != nil {
		return IAMGroupJoinRequest{}, err
	}
	requestID, err := uuid.Parse(strings.TrimSpace(requestPublicID))
	if err != nil {
		return IAMGroupJoinRequest{}, ErrIAMGroupJoinRequestNotFound
	}
	request, err := s.queries.GetIAMGroupJoinRequestByPublicIDForGroup(ctx, db.GetIAMGroupJoinRequestByPublicIDForGroupParams{
		PublicID: requestID,
		GroupID:  group.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMGroupJoinRequest{}, ErrIAMGroupJoinRequestNotFound
	}
	if err != nil {
		return IAMGroupJoinRequest{}, fmt.Errorf("get iam group join request: %w", err)
	}
	if request.TenantID != tenantID {
		return IAMGroupJoinRequest{}, ErrIAMGroupJoinRequestNotFound
	}
	if request.Status != IAMGroupJoinRequestStatusPending {
		return IAMGroupJoinRequest{}, ErrIAMGroupJoinRequestNotPending
	}
	if status == IAMGroupJoinRequestStatusCancelled && request.RequesterUserID != actorUserID {
		return IAMGroupJoinRequest{}, ErrIAMGroupJoinRequestNotFound
	}
	if status == IAMGroupJoinRequestStatusApproved {
		user, err := s.queries.GetUserByID(ctx, request.RequesterUserID)
		if errors.Is(err, pgx.ErrNoRows) {
			return IAMGroupJoinRequest{}, ErrIAMGroupUserNotFound
		}
		if err != nil {
			return IAMGroupJoinRequest{}, fmt.Errorf("get iam group join request requester: %w", err)
		}
		expiresAt := timePtrFromTimestamptz(request.RequestedExpiresAt)
		if input.ApprovedExpiresAt != nil {
			expiresAt = input.ApprovedExpiresAt
		}
		if err := s.AddMember(ctx, actorUserID, groupPublicID, user.PublicID.String(), expiresAt, auditCtx); err != nil {
			if errors.Is(err, ErrIAMGroupDuplicate) {
				return IAMGroupJoinRequest{}, ErrIAMGroupAlreadyMember
			}
			return IAMGroupJoinRequest{}, err
		}
	}
	decided, err := s.queries.DecideIAMGroupJoinRequest(ctx, db.DecideIAMGroupJoinRequestParams{
		Status:          status,
		DecidedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
		DecisionNote:    note,
		ID:              request.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMGroupJoinRequest{}, ErrIAMGroupJoinRequestNotPending
	}
	if err != nil {
		return IAMGroupJoinRequest{}, fmt.Errorf("decide iam group join request: %w", err)
	}
	out, err := s.iamGroupJoinRequestFromDB(ctx, decided, group)
	if err != nil {
		return IAMGroupJoinRequest{}, err
	}
	auditCtx.TenantID = &tenantID
	action := "iam_group_join_request." + status
	if status == IAMGroupJoinRequestStatusApproved {
		action = "iam_group_join_request.approve"
	}
	if status == IAMGroupJoinRequestStatusRejected {
		action = "iam_group_join_request.reject"
	}
	if status == IAMGroupJoinRequestStatusCancelled {
		action = "iam_group_join_request.cancel"
	}
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       action,
		TargetType:   "iam_group",
		TargetID:     group.PublicID,
		Metadata: map[string]any{
			"requestPublicId": out.PublicID,
			"requesterUserId": out.RequesterUserPublicID,
		},
	})
	return out, nil
}

func (s *IAMGroupService) getGroupByPublicID(ctx context.Context, groupPublicID string) (IAMGroup, error) {
	id, err := uuid.Parse(strings.TrimSpace(groupPublicID))
	if err != nil {
		return IAMGroup{}, ErrIAMGroupNotFound
	}
	row, err := s.queries.GetIAMGroupByPublicID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMGroup{}, ErrIAMGroupNotFound
	}
	if err != nil {
		return IAMGroup{}, fmt.Errorf("get iam group: %w", err)
	}
	return iamGroupFromDB(row), nil
}

func (s *IAMGroupService) listMembers(ctx context.Context, groupID int64) ([]IAMGroupPrincipal, error) {
	rows, err := s.queries.ListIAMGroupMembers(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("list iam group members: %w", err)
	}
	items := make([]IAMGroupPrincipal, 0, len(rows))
	for _, row := range rows {
		items = append(items, IAMGroupPrincipal{
			UserID:        row.UserID,
			UserPublicID:  row.UserPublicID.String(),
			Email:         row.Email,
			DisplayName:   row.DisplayName,
			AddedByUserID: int64PtrFromInt8(row.AddedByUserID),
			ExpiresAt:     timePtrFromTimestamptz(row.ExpiresAt),
			CreatedAt:     row.CreatedAt,
		})
	}
	return items, nil
}

func (s *IAMGroupService) listOwners(ctx context.Context, groupID int64) ([]IAMGroupPrincipal, error) {
	rows, err := s.queries.ListIAMGroupOwners(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("list iam group owners: %w", err)
	}
	items := make([]IAMGroupPrincipal, 0, len(rows))
	for _, row := range rows {
		items = append(items, IAMGroupPrincipal{
			UserID:        row.UserID,
			UserPublicID:  row.UserPublicID.String(),
			Email:         row.Email,
			DisplayName:   row.DisplayName,
			AddedByUserID: int64PtrFromInt8(row.AddedByUserID),
			CreatedAt:     row.CreatedAt,
		})
	}
	return items, nil
}

func (s *IAMGroupService) userIDForPublicID(ctx context.Context, tenantID *int64, userPublicID string) (int64, error) {
	id, err := uuid.Parse(strings.TrimSpace(userPublicID))
	if err != nil {
		return 0, ErrIAMGroupUserNotFound
	}
	user, err := s.queries.GetUserByPublicID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrIAMGroupUserNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("get iam group user: %w", err)
	}
	if user.DeactivatedAt.Valid {
		return 0, ErrIAMGroupUserInactive
	}
	if tenantID != nil {
		ok, err := s.queries.UserHasActiveTenant(ctx, db.UserHasActiveTenantParams{
			UserID: user.ID,
			ID:     *tenantID,
		})
		if err != nil {
			return 0, fmt.Errorf("check iam group tenant user: %w", err)
		}
		if !ok {
			return 0, ErrIAMGroupTenantUser
		}
	}
	return user.ID, nil
}

func (s *IAMGroupService) validateGroupUser(ctx context.Context, tenantID *int64, userID int64) error {
	user, err := s.queries.GetUserByID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrIAMGroupUserNotFound
	}
	if err != nil {
		return fmt.Errorf("get iam group actor: %w", err)
	}
	if user.DeactivatedAt.Valid {
		return ErrIAMGroupUserInactive
	}
	if tenantID == nil {
		return nil
	}
	ok, err := s.queries.UserHasActiveTenant(ctx, db.UserHasActiveTenantParams{UserID: userID, ID: *tenantID})
	if err != nil {
		return fmt.Errorf("check iam group actor tenant: %w", err)
	}
	if !ok {
		return ErrIAMGroupTenantUser
	}
	return nil
}

func (s *IAMGroupService) resolveDriveBindingResource(ctx context.Context, tenantID int64, scopeType, resourcePublicID string) (db.ResolveIAMGroupDriveResourceRow, error) {
	id, err := uuid.Parse(strings.TrimSpace(resourcePublicID))
	if err != nil {
		return db.ResolveIAMGroupDriveResourceRow{}, ErrIAMGroupDriveResource
	}
	row, err := s.queries.ResolveIAMGroupDriveResource(ctx, db.ResolveIAMGroupDriveResourceParams{
		ScopeType: scopeType,
		TenantID:  tenantID,
		PublicID:  id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.ResolveIAMGroupDriveResourceRow{}, ErrIAMGroupDriveResource
	}
	if err != nil {
		return db.ResolveIAMGroupDriveResourceRow{}, fmt.Errorf("resolve iam group drive resource: %w", err)
	}
	return row, nil
}

func (s *IAMGroupService) resolveDataAccessBindingResource(ctx context.Context, tenantID int64, scopeType, resourcePublicID string) (db.ResolveIAMGroupDataAccessResourceRow, error) {
	id, err := uuid.Parse(strings.TrimSpace(resourcePublicID))
	if err != nil {
		return db.ResolveIAMGroupDataAccessResourceRow{}, ErrIAMGroupDataResource
	}
	row, err := s.queries.ResolveIAMGroupDataAccessResource(ctx, db.ResolveIAMGroupDataAccessResourceParams{
		ScopeType: scopeType,
		TenantID:  tenantID,
		PublicID:  id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.ResolveIAMGroupDataAccessResourceRow{}, ErrIAMGroupDataResource
	}
	if err != nil {
		return db.ResolveIAMGroupDataAccessResourceRow{}, fmt.Errorf("resolve iam group data access resource: %w", err)
	}
	return row, nil
}

func (s *IAMGroupService) writeDriveBindingTuples(ctx context.Context, group IAMGroup, binding IAMGroupDriveBinding) error {
	tuples := []OpenFGATuple{iamGroupDriveBindingTuple(group, binding)}
	members, err := s.queries.ListIAMGroupActiveMembers(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("list iam group active members for drive sync: %w", err)
	}
	for _, member := range members {
		tuples = append(tuples, iamGroupMemberTuple(group, member.UserPublicID.String(), timePtrFromTimestamptz(member.ExpiresAt)))
	}
	return s.writeOpenFGATuples(ctx, tuples)
}

func (s *IAMGroupService) deleteDriveBindingTuples(ctx context.Context, group IAMGroup, binding IAMGroupDriveBinding) error {
	return s.deleteOpenFGATuples(ctx, []OpenFGATuple{iamGroupDriveBindingTuple(group, binding)})
}

func (s *IAMGroupService) writeRuntimeBindingMemberTupleIfNeeded(ctx context.Context, group IAMGroup, userPublicID string, expiresAt *time.Time) error {
	if expiresAt != nil && !expiresAt.After(time.Now()) {
		return nil
	}
	count, err := s.queries.CountActiveOrPendingIAMGroupRuntimeBindingsForGroup(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("count active iam group runtime bindings: %w", err)
	}
	if count == 0 {
		return nil
	}
	return s.writeOpenFGATuples(ctx, []OpenFGATuple{iamGroupMemberTuple(group, userPublicID, expiresAt)})
}

func (s *IAMGroupService) resyncMemberRuntimePermissions(ctx context.Context, actorUserID int64, group IAMGroup, userPublicID string, expiresAt *time.Time) error {
	if err := s.deleteRuntimeBindingMemberTupleIfNeeded(ctx, group, userPublicID); err != nil {
		return err
	}
	if err := s.writeRuntimeBindingMemberTupleIfNeeded(ctx, group, userPublicID, expiresAt); err != nil {
		return err
	}
	return s.syncRuntimeBindingMembersIfNeeded(ctx, actorUserID, group)
}

func (s *IAMGroupService) principalFromMemberRow(ctx context.Context, row db.IamGroupMember, userPublicID string, expiresAt *time.Time) (IAMGroupPrincipal, error) {
	user, err := s.queries.GetUserByID(ctx, row.UserID)
	if err != nil {
		return IAMGroupPrincipal{}, fmt.Errorf("get iam group member user: %w", err)
	}
	if userPublicID == "" {
		userPublicID = user.PublicID.String()
	}
	return IAMGroupPrincipal{
		UserID:        row.UserID,
		UserPublicID:  userPublicID,
		Email:         user.Email,
		DisplayName:   user.DisplayName,
		AddedByUserID: int64PtrFromInt8(row.AddedByUserID),
		ExpiresAt:     expiresAt,
		CreatedAt:     row.CreatedAt,
	}, nil
}

func (s *IAMGroupService) deleteRuntimeBindingMemberTupleIfNeeded(ctx context.Context, group IAMGroup, userPublicID string) error {
	return s.deleteOpenFGATuples(ctx, []OpenFGATuple{iamGroupMemberTuple(group, userPublicID, nil)})
}

func (s *IAMGroupService) syncRuntimeBindingMembersIfNeeded(ctx context.Context, actorUserID int64, group IAMGroup) error {
	count, err := s.queries.CountActiveOrPendingIAMGroupRuntimeBindingsForGroup(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("count active iam group runtime bindings: %w", err)
	}
	members, err := s.queries.ListIAMGroupActiveMembers(ctx, group.ID)
	if err != nil {
		return fmt.Errorf("list iam group active members for runtime sync: %w", err)
	}
	tuples := make([]OpenFGATuple, 0, len(members))
	for _, member := range members {
		tuples = append(tuples, iamGroupMemberTuple(group, member.UserPublicID.String(), nil))
	}
	if count == 0 {
		return s.deleteOpenFGATuples(ctx, tuples)
	}
	tuples = tuples[:0]
	for _, member := range members {
		expiresAt := timePtrFromTimestamptz(member.ExpiresAt)
		if expiresAt != nil && !expiresAt.After(time.Now()) {
			continue
		}
		tuples = append(tuples, iamGroupMemberTuple(group, member.UserPublicID.String(), expiresAt))
	}
	return s.writeOpenFGATuples(ctx, tuples)
}

func (s *IAMGroupService) writeDataAccessBinding(ctx context.Context, group IAMGroup, binding IAMGroupDataAccessBinding) error {
	return s.data.GrantGroupPermission(ctx, binding.ScopeTenantID, group.PublicID, dataAccessResourceType(binding.ScopeType), binding.ScopeResourcePublicID, binding.RoleCode, binding.ExpiresAt)
}

func (s *IAMGroupService) deleteDataAccessBinding(ctx context.Context, group IAMGroup, binding IAMGroupDataAccessBinding) error {
	return s.data.RevokeGroupPermission(ctx, binding.ScopeTenantID, group.PublicID, dataAccessResourceType(binding.ScopeType), binding.ScopeResourcePublicID, binding.RoleCode)
}

func (s *IAMGroupService) writeOpenFGATuples(ctx context.Context, tuples []OpenFGATuple) error {
	if len(tuples) == 0 {
		return nil
	}
	if s.openfga == nil {
		return fmt.Errorf("%w: openfga client is not configured", ErrIAMGroupBindingSync)
	}
	if err := s.openfga.WriteTuples(ctx, tuples); err != nil {
		return fmt.Errorf("%w: %v", ErrIAMGroupBindingSync, err)
	}
	return nil
}

func (s *IAMGroupService) deleteOpenFGATuples(ctx context.Context, tuples []OpenFGATuple) error {
	if len(tuples) == 0 {
		return nil
	}
	if s.openfga == nil {
		return fmt.Errorf("%w: openfga client is not configured", ErrIAMGroupBindingSync)
	}
	if err := s.openfga.DeleteTuples(ctx, tuples); err != nil {
		return fmt.Errorf("%w: %v", ErrIAMGroupBindingSync, err)
	}
	return nil
}

func (s *IAMGroupService) markDriveBindingSyncError(ctx context.Context, binding IAMGroupDriveBinding, syncErr error) IAMGroupDriveBinding {
	msg := strings.TrimSpace(syncErr.Error())
	if len(msg) > 2000 {
		msg = msg[:2000]
	}
	row, err := s.queries.MarkIAMGroupBindingSyncError(ctx, db.MarkIAMGroupBindingSyncErrorParams{ID: binding.ID, SyncError: msg})
	if err != nil {
		binding.SyncError = msg
		return binding
	}
	binding.Status = row.Status
	binding.SyncError = row.SyncError
	binding.UpdatedAt = row.UpdatedAt
	return binding
}

func (s *IAMGroupService) markDataAccessBindingSyncError(ctx context.Context, binding IAMGroupDataAccessBinding, syncErr error) IAMGroupDataAccessBinding {
	msg := strings.TrimSpace(syncErr.Error())
	if len(msg) > 2000 {
		msg = msg[:2000]
	}
	row, err := s.queries.MarkIAMGroupBindingSyncError(ctx, db.MarkIAMGroupBindingSyncErrorParams{ID: binding.ID, SyncError: msg})
	if err != nil {
		binding.SyncError = msg
		return binding
	}
	binding.Status = row.Status
	binding.SyncError = row.SyncError
	binding.UpdatedAt = row.UpdatedAt
	return binding
}

func (s *IAMGroupService) ensureConfigured(write bool) error {
	if s == nil || s.queries == nil {
		return fmt.Errorf("iam group service is not configured")
	}
	if write && s.pool == nil {
		return fmt.Errorf("iam group service write dependencies are not configured")
	}
	if write && s.audit == nil {
		return fmt.Errorf("audit recorder is not configured")
	}
	return nil
}

func normalizeIAMGroupInput(input IAMGroupInput, create bool) (IAMGroupInput, error) {
	input.ScopeType = strings.ToLower(strings.TrimSpace(input.ScopeType))
	input.GroupType = strings.ToLower(strings.TrimSpace(input.GroupType))
	input.Name = strings.ToLower(strings.TrimSpace(input.Name))
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	input.Description = strings.TrimSpace(input.Description)
	input.Source = strings.ToLower(strings.TrimSpace(input.Source))
	input.ExternalID = strings.TrimSpace(input.ExternalID)
	if input.Source == "" {
		input.Source = IAMGroupSourceLocal
	}
	if input.DisplayName == "" {
		input.DisplayName = input.Name
	}
	if input.ScopeType != IAMGroupScopePlatform && input.ScopeType != IAMGroupScopeTenant {
		return IAMGroupInput{}, fmt.Errorf("%w: unsupported scope type", ErrIAMGroupInvalidInput)
	}
	if input.ScopeType == IAMGroupScopePlatform && input.TenantID != nil {
		return IAMGroupInput{}, fmt.Errorf("%w: platform group cannot have tenant", ErrIAMGroupInvalidInput)
	}
	if input.ScopeType == IAMGroupScopeTenant && input.TenantID == nil {
		return IAMGroupInput{}, fmt.Errorf("%w: tenant group requires tenant", ErrIAMGroupInvalidInput)
	}
	if !validIAMGroupType(input.GroupType) || !validIAMGroupSource(input.Source) {
		return IAMGroupInput{}, fmt.Errorf("%w: unsupported group type or source", ErrIAMGroupInvalidInput)
	}
	if input.Name == "" || len([]rune(input.Name)) > maxIAMGroupNameLength {
		return IAMGroupInput{}, fmt.Errorf("%w: invalid name", ErrIAMGroupInvalidInput)
	}
	if len([]rune(input.DisplayName)) > maxIAMGroupDisplayNameLength || len([]rune(input.Description)) > maxIAMGroupDescriptionLength {
		return IAMGroupInput{}, fmt.Errorf("%w: invalid display name or description", ErrIAMGroupInvalidInput)
	}
	if input.Source == IAMGroupSourceSystem || input.GroupType == IAMGroupTypeSystem {
		return IAMGroupInput{}, ErrIAMGroupSystem
	}
	if input.Source == IAMGroupSourceZitadel {
		return IAMGroupInput{}, ErrIAMGroupExternal
	}
	return input, nil
}

func validIAMGroupType(value string) bool {
	switch value {
	case IAMGroupTypeOrg, IAMGroupTypeAccess, IAMGroupTypeCollaboration, IAMGroupTypeEnforcement, IAMGroupTypeSystem:
		return true
	default:
		return false
	}
}

func validIAMGroupSource(value string) bool {
	switch value {
	case IAMGroupSourceLocal, IAMGroupSourceSCIM, IAMGroupSourceSystem, IAMGroupSourceZitadel:
		return true
	default:
		return false
	}
}

func normalizeIAMGroupJoinRequestInput(input IAMGroupJoinRequestInput) (IAMGroupJoinRequestInput, error) {
	input.Reason = strings.TrimSpace(input.Reason)
	if len([]rune(input.Reason)) > maxIAMGroupJoinReasonLength {
		return IAMGroupJoinRequestInput{}, fmt.Errorf("%w: invalid join request reason", ErrIAMGroupInvalidInput)
	}
	if input.RequestedExpiresAt != nil && !input.RequestedExpiresAt.After(time.Now()) {
		return IAMGroupJoinRequestInput{}, fmt.Errorf("%w: join request expiry must be in the future", ErrIAMGroupInvalidInput)
	}
	return input, nil
}

func normalizeIAMGroupDecisionNote(value string) (string, error) {
	value = strings.TrimSpace(value)
	if len([]rune(value)) > maxIAMGroupDecisionNoteLength {
		return "", fmt.Errorf("%w: invalid join request decision note", ErrIAMGroupInvalidInput)
	}
	return value, nil
}

func normalizeIAMGroupJoinRequestStatusFilter(status string) (string, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "" || status == "all" {
		return "", nil
	}
	if validIAMGroupJoinRequestStatus(status) {
		return status, nil
	}
	return "", fmt.Errorf("%w: unsupported join request status", ErrIAMGroupInvalidInput)
}

func validIAMGroupJoinRequestStatus(status string) bool {
	switch status {
	case IAMGroupJoinRequestStatusPending, IAMGroupJoinRequestStatusApproved, IAMGroupJoinRequestStatusRejected, IAMGroupJoinRequestStatusCancelled:
		return true
	default:
		return false
	}
}

func ensureIAMGroupMutable(group IAMGroup) error {
	if group.Source == IAMGroupSourceSystem || group.GroupType == IAMGroupTypeSystem {
		return ErrIAMGroupSystem
	}
	if group.Source == IAMGroupSourceSCIM || group.Source == IAMGroupSourceZitadel {
		return ErrIAMGroupExternal
	}
	return nil
}

func iamGroupBindingRevocable(status string) bool {
	return status == IAMGroupBindingStatusActive || status == IAMGroupBindingStatusPendingSync
}

func iamGroupInTenant(group IAMGroup, tenantID int64) bool {
	return group.ScopeType == IAMGroupScopeTenant && group.TenantID != nil && *group.TenantID == tenantID
}

func validateIAMGroupTenantBindingScope(group IAMGroup, scopeTenantID int64) error {
	if group.Status != IAMGroupStatusActive {
		return ErrIAMGroupNotFound
	}
	switch group.ScopeType {
	case IAMGroupScopePlatform:
		return nil
	case IAMGroupScopeTenant:
		if group.TenantID == nil || *group.TenantID != scopeTenantID {
			return ErrIAMGroupBindingScope
		}
		return nil
	default:
		return ErrIAMGroupBindingScope
	}
}

func validateIAMGroupDriveBindingScope(group IAMGroup, scopeTenantID int64) error {
	if group.Status != IAMGroupStatusActive {
		return ErrIAMGroupNotFound
	}
	switch group.ScopeType {
	case IAMGroupScopePlatform:
		return nil
	case IAMGroupScopeTenant:
		if group.TenantID == nil || *group.TenantID != scopeTenantID {
			return ErrIAMGroupBindingScope
		}
		return nil
	default:
		return ErrIAMGroupBindingScope
	}
}

func validateIAMGroupDataAccessBindingScope(group IAMGroup, scopeTenantID int64) error {
	if group.Status != IAMGroupStatusActive {
		return ErrIAMGroupNotFound
	}
	switch group.ScopeType {
	case IAMGroupScopePlatform:
		return nil
	case IAMGroupScopeTenant:
		if group.TenantID == nil || *group.TenantID != scopeTenantID {
			return ErrIAMGroupBindingScope
		}
		return nil
	default:
		return ErrIAMGroupBindingScope
	}
}

func normalizeIAMGroupBindingInputs(inputs []IAMGroupBindingInput) ([]IAMGroupBindingInput, error) {
	byRole := make(map[string]IAMGroupBindingInput, len(inputs))
	for _, input := range inputs {
		role := strings.ToLower(strings.TrimSpace(input.RoleCode))
		if role == "" {
			return nil, fmt.Errorf("%w: role code is required", ErrIAMGroupInvalidInput)
		}
		if !IsSupportedTenantRole(role) {
			return nil, ErrIAMGroupBindingRole
		}
		conditions, err := normalizeIAMPolicyConditions(input.ExpiresAt, input.Conditions)
		if err != nil {
			return nil, err
		}
		input.RoleCode = role
		input.Conditions = &conditions
		input.ExpiresAt = iamPolicyConditionsExpiresAt(input.ExpiresAt, conditions)
		byRole[role] = input
	}
	out := make([]IAMGroupBindingInput, 0, len(byRole))
	for _, input := range byRole {
		out = append(out, input)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RoleCode < out[j].RoleCode
	})
	return out, nil
}

func normalizeInt64Set(values []int64) []int64 {
	seen := make(map[int64]struct{}, len(values))
	out := make([]int64, 0, len(values))
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func normalizeIAMGroupDriveBindingInput(input IAMGroupDriveBindingInput) (IAMGroupDriveBindingInput, error) {
	input.ScopeType = strings.ToLower(strings.TrimSpace(input.ScopeType))
	input.ResourcePublicID = strings.TrimSpace(input.ResourcePublicID)
	input.RoleCode = strings.ToLower(strings.TrimSpace(input.RoleCode))
	switch input.ScopeType {
	case IAMGroupScopeDriveWorkspace, IAMGroupScopeDriveFolder, IAMGroupScopeDriveFile:
	default:
		return IAMGroupDriveBindingInput{}, ErrIAMGroupBindingScope
	}
	switch input.RoleCode {
	case string(DriveRoleOwner), string(DriveRoleEditor), string(DriveRoleViewer):
	default:
		return IAMGroupDriveBindingInput{}, ErrIAMGroupBindingRole
	}
	if input.ResourcePublicID == "" {
		return IAMGroupDriveBindingInput{}, ErrIAMGroupDriveResource
	}
	conditions, err := normalizeIAMPolicyConditions(input.ExpiresAt, input.Conditions)
	if err != nil {
		return IAMGroupDriveBindingInput{}, err
	}
	input.Conditions = &conditions
	input.ExpiresAt = iamPolicyConditionsExpiresAt(input.ExpiresAt, conditions)
	return input, nil
}

func normalizeIAMGroupDataAccessBindingInput(input IAMGroupDataAccessBindingInput) (IAMGroupDataAccessBindingInput, error) {
	input.ScopeType = strings.ToLower(strings.TrimSpace(input.ScopeType))
	input.ResourcePublicID = strings.TrimSpace(input.ResourcePublicID)
	input.RoleCode = strings.ToLower(strings.TrimSpace(input.RoleCode))
	if input.RoleCode == "can_manage" {
		input.RoleCode = DataActionManagePermissions
	}
	switch input.ScopeType {
	case IAMGroupScopeDataScope:
		if input.ResourcePublicID != "" {
			return IAMGroupDataAccessBindingInput{}, ErrIAMGroupDataResource
		}
		switch input.RoleCode {
		case DataActionView, DataActionCreateDataset, DataActionCreateWorkTable, DataActionCreatePipeline:
		default:
			return IAMGroupDataAccessBindingInput{}, ErrIAMGroupBindingRole
		}
	case IAMGroupScopeDataset, IAMGroupScopeWorkTable:
		switch input.RoleCode {
		case DataActionView, DataActionQuery, DataActionExport:
		default:
			return IAMGroupDataAccessBindingInput{}, ErrIAMGroupBindingRole
		}
		if input.ResourcePublicID == "" {
			return IAMGroupDataAccessBindingInput{}, ErrIAMGroupDataResource
		}
	case IAMGroupScopeDataPipeline:
		switch input.RoleCode {
		case DataActionView, DataActionRun, DataActionManagePermissions:
		default:
			return IAMGroupDataAccessBindingInput{}, ErrIAMGroupBindingRole
		}
		if input.ResourcePublicID == "" {
			return IAMGroupDataAccessBindingInput{}, ErrIAMGroupDataResource
		}
	default:
		return IAMGroupDataAccessBindingInput{}, ErrIAMGroupBindingScope
	}
	conditions, err := normalizeIAMPolicyConditions(input.ExpiresAt, input.Conditions)
	if err != nil {
		return IAMGroupDataAccessBindingInput{}, err
	}
	input.Conditions = &conditions
	input.ExpiresAt = iamPolicyConditionsExpiresAt(input.ExpiresAt, conditions)
	return input, nil
}

func dataAccessResourceType(scopeType string) string {
	switch scopeType {
	case IAMGroupScopeDataScope:
		return DataResourceScope
	case IAMGroupScopeDataset:
		return DataResourceDataset
	case IAMGroupScopeWorkTable:
		return DataResourceWorkTable
	case IAMGroupScopeDataPipeline:
		return DataResourceDataPipeline
	default:
		return scopeType
	}
}

func iamGroupMemberTuple(group IAMGroup, userPublicID string, expiresAt *time.Time) OpenFGATuple {
	tuple := OpenFGATuple{
		User:     openFGAUser(userPublicID),
		Relation: "member",
		Object:   openFGAGroup(group.PublicID),
	}
	return tupleWithExpiry(tuple, expiresAt)
}

func iamGroupDriveBindingTuple(group IAMGroup, binding IAMGroupDriveBinding) OpenFGATuple {
	tuple := OpenFGATuple{
		User:     openFGAGroupMember(group.PublicID),
		Relation: binding.RoleCode,
		Object:   iamGroupDriveBindingObject(binding),
	}
	return tupleWithExpiry(tuple, binding.ExpiresAt)
}

func iamGroupDriveBindingObject(binding IAMGroupDriveBinding) string {
	switch binding.ScopeType {
	case IAMGroupScopeDriveWorkspace:
		return openFGAWorkspace(binding.ScopeResourcePublicID)
	case IAMGroupScopeDriveFolder:
		return openFGAFolder(binding.ScopeResourcePublicID)
	case IAMGroupScopeDriveFile:
		return openFGAFile(binding.ScopeResourcePublicID)
	default:
		return openFGAObject(binding.ScopeType, binding.ScopeResourcePublicID)
	}
}

func tupleWithExpiry(tuple OpenFGATuple, expiresAt *time.Time) OpenFGATuple {
	if expiresAt == nil {
		return tuple
	}
	tuple.Condition = &OpenFGACondition{
		Name: "not_expired",
		Context: map[string]any{
			"expires_at": expiresAt.UTC(),
		},
	}
	return tuple
}

func iamGroupsFromDB(rows []db.IamGroup) []IAMGroup {
	items := make([]IAMGroup, 0, len(rows))
	for _, row := range rows {
		items = append(items, iamGroupFromDB(row))
	}
	return items
}

func iamGroupFromDB(row db.IamGroup) IAMGroup {
	return IAMGroup{
		ID:              row.ID,
		PublicID:        row.PublicID.String(),
		TenantID:        int64PtrFromInt8(row.TenantID),
		ScopeType:       row.ScopeType,
		GroupType:       row.GroupType,
		Name:            row.Name,
		DisplayName:     row.DisplayName,
		Description:     row.Description,
		Source:          row.Source,
		ExternalID:      stringFromText(row.ExternalID),
		Status:          row.Status,
		CreatedByUserID: int64PtrFromInt8(row.CreatedByUserID),
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func (s *IAMGroupService) iamGroupJoinRequestFromDB(ctx context.Context, row db.IamGroupJoinRequest, group IAMGroup) (IAMGroupJoinRequest, error) {
	user, err := s.queries.GetUserByID(ctx, row.RequesterUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return IAMGroupJoinRequest{}, ErrIAMGroupUserNotFound
	}
	if err != nil {
		return IAMGroupJoinRequest{}, fmt.Errorf("get iam group join request requester: %w", err)
	}
	return IAMGroupJoinRequest{
		ID:                    row.ID,
		PublicID:              row.PublicID.String(),
		TenantID:              row.TenantID,
		GroupID:               row.GroupID,
		GroupPublicID:         group.PublicID,
		GroupName:             group.Name,
		GroupDisplayName:      group.DisplayName,
		RequesterUserID:       row.RequesterUserID,
		RequesterUserPublicID: user.PublicID.String(),
		RequesterEmail:        user.Email,
		RequesterDisplayName:  user.DisplayName,
		Reason:                row.Reason,
		RequestedExpiresAt:    timePtrFromTimestamptz(row.RequestedExpiresAt),
		Status:                row.Status,
		DecidedByUserID:       int64PtrFromInt8(row.DecidedByUserID),
		DecidedAt:             timePtrFromTimestamptz(row.DecidedAt),
		DecisionNote:          row.DecisionNote,
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
	}, nil
}

func iamGroupJoinRequestsFromRequesterRows(rows []db.ListIAMGroupJoinRequestsForRequesterRow) []IAMGroupJoinRequest {
	items := make([]IAMGroupJoinRequest, 0, len(rows))
	for _, row := range rows {
		items = append(items, IAMGroupJoinRequest{
			ID:                    row.ID,
			PublicID:              row.PublicID.String(),
			TenantID:              row.TenantID,
			GroupID:               row.GroupID,
			GroupPublicID:         row.GroupPublicID.String(),
			GroupName:             row.GroupName,
			GroupDisplayName:      row.GroupDisplayName,
			RequesterUserID:       row.RequesterUserID,
			RequesterUserPublicID: row.RequesterUserPublicID.String(),
			RequesterEmail:        row.RequesterEmail,
			RequesterDisplayName:  row.RequesterDisplayName,
			Reason:                row.Reason,
			RequestedExpiresAt:    timePtrFromTimestamptz(row.RequestedExpiresAt),
			Status:                row.Status,
			DecidedByUserID:       int64PtrFromInt8(row.DecidedByUserID),
			DecidedAt:             timePtrFromTimestamptz(row.DecidedAt),
			DecisionNote:          row.DecisionNote,
			CreatedAt:             row.CreatedAt,
			UpdatedAt:             row.UpdatedAt,
		})
	}
	return items
}

func iamGroupJoinRequestsFromGroupRows(rows []db.ListIAMGroupJoinRequestsForGroupRow) []IAMGroupJoinRequest {
	items := make([]IAMGroupJoinRequest, 0, len(rows))
	for _, row := range rows {
		items = append(items, IAMGroupJoinRequest{
			ID:                    row.ID,
			PublicID:              row.PublicID.String(),
			TenantID:              row.TenantID,
			GroupID:               row.GroupID,
			GroupPublicID:         row.GroupPublicID.String(),
			GroupName:             row.GroupName,
			GroupDisplayName:      row.GroupDisplayName,
			RequesterUserID:       row.RequesterUserID,
			RequesterUserPublicID: row.RequesterUserPublicID.String(),
			RequesterEmail:        row.RequesterEmail,
			RequesterDisplayName:  row.RequesterDisplayName,
			Reason:                row.Reason,
			RequestedExpiresAt:    timePtrFromTimestamptz(row.RequestedExpiresAt),
			Status:                row.Status,
			DecidedByUserID:       int64PtrFromInt8(row.DecidedByUserID),
			DecidedAt:             timePtrFromTimestamptz(row.DecidedAt),
			DecisionNote:          row.DecisionNote,
			CreatedAt:             row.CreatedAt,
			UpdatedAt:             row.UpdatedAt,
		})
	}
	return items
}

func iamGroupBindingFromDB(row db.IamGroupBinding) IAMGroupBinding {
	return IAMGroupBinding{
		ID:              row.ID,
		PublicID:        row.PublicID.String(),
		GroupID:         row.GroupID,
		ScopeType:       row.ScopeType,
		ScopeTenantID:   row.ScopeTenantID,
		RoleCode:        row.RoleCode,
		Status:          row.Status,
		ExpiresAt:       timePtrFromTimestamptz(row.ExpiresAt),
		Conditions:      iamPolicyConditionsFromDB(row.ConditionsJson, timePtrFromTimestamptz(row.ExpiresAt)),
		CreatedByUserID: int64PtrFromInt8(row.CreatedByUserID),
		RevokedByUserID: int64PtrFromInt8(row.RevokedByUserID),
		RevokedAt:       timePtrFromTimestamptz(row.RevokedAt),
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func iamGroupBindingFromListRow(row db.ListIAMGroupBindingsForGroupRow) IAMGroupBinding {
	return IAMGroupBinding{
		ID:                     row.ID,
		PublicID:               row.PublicID.String(),
		GroupID:                row.GroupID,
		ScopeType:              row.ScopeType,
		ScopeTenantID:          row.ScopeTenantID,
		ScopeTenantSlug:        row.ScopeTenantSlug,
		ScopeTenantDisplayName: row.ScopeTenantDisplayName,
		RoleCode:               row.RoleCode,
		Status:                 row.Status,
		ExpiresAt:              timePtrFromTimestamptz(row.ExpiresAt),
		Conditions:             iamPolicyConditionsFromDB(row.ConditionsJson, timePtrFromTimestamptz(row.ExpiresAt)),
		CreatedByUserID:        int64PtrFromInt8(row.CreatedByUserID),
		RevokedByUserID:        int64PtrFromInt8(row.RevokedByUserID),
		RevokedAt:              timePtrFromTimestamptz(row.RevokedAt),
		CreatedAt:              row.CreatedAt,
		UpdatedAt:              row.UpdatedAt,
	}
}

func iamGroupTenantPoliciesFromRows(rows []db.ListIAMGroupTenantPoliciesRow) []IAMGroupTenantPolicy {
	items := make([]IAMGroupTenantPolicy, 0, len(rows))
	for _, row := range rows {
		items = append(items, IAMGroupTenantPolicy{
			ID:                row.ID,
			PublicID:          row.PublicID.String(),
			GroupID:           row.GroupID,
			TenantID:          row.TenantID,
			TenantSlug:        row.TenantSlug,
			TenantDisplayName: row.TenantDisplayName,
			Status:            row.Status,
			CreatedByUserID:   int64PtrFromInt8(row.CreatedByUserID),
			RevokedByUserID:   int64PtrFromInt8(row.RevokedByUserID),
			RevokedAt:         timePtrFromTimestamptz(row.RevokedAt),
			CreatedAt:         row.CreatedAt,
			UpdatedAt:         row.UpdatedAt,
		})
	}
	return items
}

func iamGroupDriveBindingFromDB(row db.IamGroupBinding, resourcePublicID, resourceName string) IAMGroupDriveBinding {
	return IAMGroupDriveBinding{
		ID:                    row.ID,
		PublicID:              row.PublicID.String(),
		GroupID:               row.GroupID,
		ScopeType:             row.ScopeType,
		ScopeTenantID:         row.ScopeTenantID,
		ScopeResourceID:       int8Value(row.ScopeResourceID),
		ScopeResourcePublicID: resourcePublicID,
		ScopeResourceName:     resourceName,
		RoleCode:              row.RoleCode,
		Status:                row.Status,
		ExpiresAt:             timePtrFromTimestamptz(row.ExpiresAt),
		Conditions:            iamPolicyConditionsFromDB(row.ConditionsJson, timePtrFromTimestamptz(row.ExpiresAt)),
		SyncError:             row.SyncError,
		SyncedAt:              timePtrFromTimestamptz(row.SyncedAt),
		CreatedByUserID:       int64PtrFromInt8(row.CreatedByUserID),
		RevokedByUserID:       int64PtrFromInt8(row.RevokedByUserID),
		RevokedAt:             timePtrFromTimestamptz(row.RevokedAt),
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
	}
}

func iamGroupDriveBindingFromListRow(row db.ListIAMGroupDriveBindingsForGroupRow) IAMGroupDriveBinding {
	return IAMGroupDriveBinding{
		ID:                     row.ID,
		PublicID:               row.PublicID.String(),
		GroupID:                row.GroupID,
		ScopeType:              row.ScopeType,
		ScopeTenantID:          row.ScopeTenantID,
		ScopeTenantSlug:        row.ScopeTenantSlug,
		ScopeTenantDisplayName: row.ScopeTenantDisplayName,
		ScopeResourceID:        int8Value(row.ScopeResourceID),
		ScopeResourcePublicID:  row.ScopeResourcePublicID.String(),
		ScopeResourceName:      row.ScopeResourceName,
		RoleCode:               row.RoleCode,
		Status:                 row.Status,
		ExpiresAt:              timePtrFromTimestamptz(row.ExpiresAt),
		Conditions:             iamPolicyConditionsFromDB(row.ConditionsJson, timePtrFromTimestamptz(row.ExpiresAt)),
		SyncError:              row.SyncError,
		SyncedAt:               timePtrFromTimestamptz(row.SyncedAt),
		CreatedByUserID:        int64PtrFromInt8(row.CreatedByUserID),
		RevokedByUserID:        int64PtrFromInt8(row.RevokedByUserID),
		RevokedAt:              timePtrFromTimestamptz(row.RevokedAt),
		CreatedAt:              row.CreatedAt,
		UpdatedAt:              row.UpdatedAt,
	}
}

func iamGroupDriveBindingFromGetRow(row db.GetIAMGroupDriveBindingByPublicIDForGroupRow) IAMGroupDriveBinding {
	return IAMGroupDriveBinding{
		ID:                     row.ID,
		PublicID:               row.PublicID.String(),
		GroupID:                row.GroupID,
		ScopeType:              row.ScopeType,
		ScopeTenantID:          row.ScopeTenantID,
		ScopeTenantSlug:        row.ScopeTenantSlug,
		ScopeTenantDisplayName: row.ScopeTenantDisplayName,
		ScopeResourceID:        int8Value(row.ScopeResourceID),
		ScopeResourcePublicID:  row.ScopeResourcePublicID.String(),
		ScopeResourceName:      row.ScopeResourceName,
		RoleCode:               row.RoleCode,
		Status:                 row.Status,
		ExpiresAt:              timePtrFromTimestamptz(row.ExpiresAt),
		Conditions:             iamPolicyConditionsFromDB(row.ConditionsJson, timePtrFromTimestamptz(row.ExpiresAt)),
		SyncError:              row.SyncError,
		SyncedAt:               timePtrFromTimestamptz(row.SyncedAt),
		CreatedByUserID:        int64PtrFromInt8(row.CreatedByUserID),
		RevokedByUserID:        int64PtrFromInt8(row.RevokedByUserID),
		RevokedAt:              timePtrFromTimestamptz(row.RevokedAt),
		CreatedAt:              row.CreatedAt,
		UpdatedAt:              row.UpdatedAt,
	}
}

func iamGroupDataAccessBindingFromDB(row db.IamGroupBinding, resourcePublicID, resourceName string) IAMGroupDataAccessBinding {
	if row.ScopeType == IAMGroupScopeDataScope {
		resourcePublicID = ""
		resourceName = "Tenant data scope"
	}
	return IAMGroupDataAccessBinding{
		ID:                    row.ID,
		PublicID:              row.PublicID.String(),
		GroupID:               row.GroupID,
		ScopeType:             row.ScopeType,
		ScopeTenantID:         row.ScopeTenantID,
		ScopeResourceID:       int64PtrFromInt8(row.ScopeResourceID),
		ScopeResourcePublicID: resourcePublicID,
		ScopeResourceName:     resourceName,
		RoleCode:              row.RoleCode,
		Status:                row.Status,
		ExpiresAt:             timePtrFromTimestamptz(row.ExpiresAt),
		Conditions:            iamPolicyConditionsFromDB(row.ConditionsJson, timePtrFromTimestamptz(row.ExpiresAt)),
		SyncError:             row.SyncError,
		SyncedAt:              timePtrFromTimestamptz(row.SyncedAt),
		CreatedByUserID:       int64PtrFromInt8(row.CreatedByUserID),
		RevokedByUserID:       int64PtrFromInt8(row.RevokedByUserID),
		RevokedAt:             timePtrFromTimestamptz(row.RevokedAt),
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
	}
}

func iamGroupDataAccessBindingFromListRow(row db.ListIAMGroupDataAccessBindingsForGroupRow) IAMGroupDataAccessBinding {
	return IAMGroupDataAccessBinding{
		ID:                     row.ID,
		PublicID:               row.PublicID.String(),
		GroupID:                row.GroupID,
		ScopeType:              row.ScopeType,
		ScopeTenantID:          row.ScopeTenantID,
		ScopeTenantSlug:        row.ScopeTenantSlug,
		ScopeTenantDisplayName: row.ScopeTenantDisplayName,
		ScopeResourceID:        int64PtrFromInt8(row.ScopeResourceID),
		ScopeResourcePublicID:  googleUUIDString(row.ScopeResourcePublicID),
		ScopeResourceName:      fmt.Sprint(row.ScopeResourceName),
		RoleCode:               row.RoleCode,
		Status:                 row.Status,
		ExpiresAt:              timePtrFromTimestamptz(row.ExpiresAt),
		Conditions:             iamPolicyConditionsFromDB(row.ConditionsJson, timePtrFromTimestamptz(row.ExpiresAt)),
		SyncError:              row.SyncError,
		SyncedAt:               timePtrFromTimestamptz(row.SyncedAt),
		CreatedByUserID:        int64PtrFromInt8(row.CreatedByUserID),
		RevokedByUserID:        int64PtrFromInt8(row.RevokedByUserID),
		RevokedAt:              timePtrFromTimestamptz(row.RevokedAt),
		CreatedAt:              row.CreatedAt,
		UpdatedAt:              row.UpdatedAt,
	}
}

func iamGroupDataAccessBindingFromGetRow(row db.GetIAMGroupDataAccessBindingByPublicIDForGroupRow) IAMGroupDataAccessBinding {
	return IAMGroupDataAccessBinding{
		ID:                     row.ID,
		PublicID:               row.PublicID.String(),
		GroupID:                row.GroupID,
		ScopeType:              row.ScopeType,
		ScopeTenantID:          row.ScopeTenantID,
		ScopeTenantSlug:        row.ScopeTenantSlug,
		ScopeTenantDisplayName: row.ScopeTenantDisplayName,
		ScopeResourceID:        int64PtrFromInt8(row.ScopeResourceID),
		ScopeResourcePublicID:  googleUUIDString(row.ScopeResourcePublicID),
		ScopeResourceName:      fmt.Sprint(row.ScopeResourceName),
		RoleCode:               row.RoleCode,
		Status:                 row.Status,
		ExpiresAt:              timePtrFromTimestamptz(row.ExpiresAt),
		Conditions:             iamPolicyConditionsFromDB(row.ConditionsJson, timePtrFromTimestamptz(row.ExpiresAt)),
		SyncError:              row.SyncError,
		SyncedAt:               timePtrFromTimestamptz(row.SyncedAt),
		CreatedByUserID:        int64PtrFromInt8(row.CreatedByUserID),
		RevokedByUserID:        int64PtrFromInt8(row.RevokedByUserID),
		RevokedAt:              timePtrFromTimestamptz(row.RevokedAt),
		CreatedAt:              row.CreatedAt,
		UpdatedAt:              row.UpdatedAt,
	}
}

func iamGroupAuditMetadata(group IAMGroup) map[string]any {
	return map[string]any{
		"scopeType": group.ScopeType,
		"groupType": group.GroupType,
		"name":      group.Name,
		"source":    group.Source,
		"status":    group.Status,
	}
}

func (s *IAMGroupService) recordIAMGroupBlockedLocalMutation(ctx context.Context, group IAMGroup, operation string, reason error, auditCtx AuditContext) {
	if s == nil || s.audit == nil {
		return
	}
	auditCtx.TenantID = group.TenantID
	metadata := iamGroupAuditMetadata(group)
	metadata["operation"] = operation
	metadata["reason"] = reason.Error()
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_group.local_mutation_blocked",
		TargetType:   "iam_group",
		TargetID:     group.PublicID,
		Metadata:     metadata,
	})
}

func int8FromPtr(value *int64) pgtype.Int8 {
	if value == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: *value, Valid: true}
}

func int64PtrFromInt8(value pgtype.Int8) *int64 {
	if !value.Valid {
		return nil
	}
	out := value.Int64
	return &out
}

func int8Value(value pgtype.Int8) int64 {
	if !value.Valid {
		return 0
	}
	return value.Int64
}

func googleUUIDString(value uuid.UUID) string {
	if value == uuid.Nil {
		return ""
	}
	return value.String()
}

func textFromString(value string) pgtype.Text {
	value = strings.TrimSpace(value)
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}

func stringFromText(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func timestamptzFromPtr(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func timePtrFromTimestamptz(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	out := value.Time
	return &out
}
