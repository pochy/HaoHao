package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	db "example.com/haohao/backend/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	IAMGroupScopePlatform = "platform"
	IAMGroupScopeTenant   = "tenant"

	IAMGroupTypeOrg           = "org"
	IAMGroupTypeAccess        = "access"
	IAMGroupTypeCollaboration = "collaboration"
	IAMGroupTypeEnforcement   = "enforcement"
	IAMGroupTypeSystem        = "system"

	IAMGroupSourceLocal         = "local"
	IAMGroupSourceSCIM          = "scim"
	IAMGroupSourceProviderClaim = "provider_claim"
	IAMGroupSourceSystem        = "system"

	IAMGroupStatusActive   = "active"
	IAMGroupStatusArchived = "archived"

	maxIAMGroupNameLength        = 160
	maxIAMGroupDisplayNameLength = 200
	maxIAMGroupDescriptionLength = 2000
)

var (
	ErrIAMGroupInvalidInput = errors.New("invalid iam group input")
	ErrIAMGroupNotFound     = errors.New("iam group not found")
	ErrIAMGroupDuplicate    = errors.New("iam group already exists")
	ErrIAMGroupUserNotFound = errors.New("iam group user not found")
	ErrIAMGroupUserInactive = errors.New("iam group user inactive")
	ErrIAMGroupTenantUser   = errors.New("iam group user is not an active tenant member")
	ErrIAMGroupSystem       = errors.New("system iam group cannot be modified")
	ErrIAMGroupLastOwner    = errors.New("cannot remove the last iam group owner")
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
	CreatedAt     pgtype.Timestamptz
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
}

func NewIAMGroupService(pool *pgxpool.Pool, queries *db.Queries, audit AuditRecorder) *IAMGroupService {
	return &IAMGroupService{pool: pool, queries: queries, audit: audit}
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

func (s *IAMGroupService) AddMember(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, auditCtx AuditContext) error {
	return s.addPrincipal(ctx, actorUserID, groupPublicID, userPublicID, false, auditCtx)
}

func (s *IAMGroupService) RemoveMember(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, auditCtx AuditContext) error {
	return s.removePrincipal(ctx, actorUserID, groupPublicID, userPublicID, false, auditCtx)
}

func (s *IAMGroupService) AddOwner(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, auditCtx AuditContext) error {
	return s.addPrincipal(ctx, actorUserID, groupPublicID, userPublicID, true, auditCtx)
}

func (s *IAMGroupService) RemoveOwner(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, auditCtx AuditContext) error {
	return s.removePrincipal(ctx, actorUserID, groupPublicID, userPublicID, true, auditCtx)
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

func (s *IAMGroupService) addPrincipal(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, owner bool, auditCtx AuditContext) error {
	if err := s.ensureConfigured(true); err != nil {
		return err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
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
		})
	}
	if isUniqueViolation(err) {
		return ErrIAMGroupDuplicate
	}
	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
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

func (s *IAMGroupService) removePrincipal(ctx context.Context, actorUserID int64, groupPublicID, userPublicID string, owner bool, auditCtx AuditContext) error {
	if err := s.ensureConfigured(true); err != nil {
		return err
	}
	group, err := s.getGroupByPublicID(ctx, groupPublicID)
	if err != nil {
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
		_, err = s.queries.RemoveIAMGroupMember(ctx, db.RemoveIAMGroupMemberParams{GroupID: group.ID, UserID: userID})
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
	case IAMGroupSourceLocal, IAMGroupSourceSCIM, IAMGroupSourceProviderClaim, IAMGroupSourceSystem:
		return true
	default:
		return false
	}
}

func ensureIAMGroupMutable(group IAMGroup) error {
	if group.Source == IAMGroupSourceSystem || group.GroupType == IAMGroupTypeSystem {
		return ErrIAMGroupSystem
	}
	return nil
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

func iamGroupAuditMetadata(group IAMGroup) map[string]any {
	return map[string]any{
		"scopeType": group.ScopeType,
		"groupType": group.GroupType,
		"name":      group.Name,
		"source":    group.Source,
		"status":    group.Status,
	}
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
