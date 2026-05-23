package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	db "example.com/haohao/backend/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const scimIdentityProvider = "scim"

var ErrInvalidSCIMUser = errors.New("invalid scim user")

type ProvisionedUserInput struct {
	ExternalID  string
	UserName    string
	DisplayName string
	Active      bool
	Groups      []string
}

type ProvisionedUser struct {
	ID          int64
	PublicID    string
	ExternalID  string
	UserName    string
	DisplayName string
	Active      bool
}

type ProvisionedGroupInput struct {
	ExternalID  string
	DisplayName string
	Members     []string
}

type ProvisionedGroup struct {
	ID          int64
	PublicID    string
	ExternalID  string
	DisplayName string
	Active      bool
	Members     []ProvisionedGroupMember
}

type ProvisionedGroupMember struct {
	UserID       int64
	UserPublicID string
	DisplayName  string
}

type ProvisioningService struct {
	pool              *pgxpool.Pool
	queries           *db.Queries
	sessionService    *SessionService
	delegationService *DelegationService
	authzService      *AuthzService
	iamGroupService   *IAMGroupService
}

func NewProvisioningService(pool *pgxpool.Pool, queries *db.Queries, sessionService *SessionService, delegationService *DelegationService, authzService *AuthzService) *ProvisioningService {
	return &ProvisioningService{
		pool:              pool,
		queries:           queries,
		sessionService:    sessionService,
		delegationService: delegationService,
		authzService:      authzService,
	}
}

func (s *ProvisioningService) SetIAMGroupService(iamGroups *IAMGroupService) {
	if s == nil {
		return
	}
	s.iamGroupService = iamGroups
}

func (s *ProvisioningService) UpsertUser(ctx context.Context, input ProvisionedUserInput) (ProvisionedUser, error) {
	normalized, err := normalizeProvisionedUser(input)
	if err != nil {
		return ProvisionedUser{}, err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ProvisionedUser{}, fmt.Errorf("begin provisioning transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	qtx := s.queries.WithTx(tx)
	user, err := qtx.GetProvisionedUserByExternalID(ctx, db.GetProvisionedUserByExternalIDParams{
		Provider:   scimIdentityProvider,
		ExternalID: pgtype.Text{String: normalized.ExternalID, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		created, err := s.createProvisionedUser(ctx, qtx, normalized)
		if err != nil {
			return ProvisionedUser{}, err
		}
		user = created
	} else if err != nil {
		return ProvisionedUser{}, fmt.Errorf("lookup provisioned user by external id: %w", err)
	} else {
		if err := s.updateProvisionedUser(ctx, qtx, user.ID, normalized); err != nil {
			return ProvisionedUser{}, err
		}
		user.Email = normalized.UserName
		user.DisplayName = normalized.DisplayName
		user.DeactivatedAt = deactivatedAtForActive(normalized.Active)
	}

	if err := tx.Commit(ctx); err != nil {
		return ProvisionedUser{}, fmt.Errorf("commit provisioning transaction: %w", err)
	}

	if s.authzService != nil && normalized.Groups != nil {
		if _, err := s.authzService.SyncTenantMemberships(ctx, user.ID, "scim", normalized.Groups); err != nil {
			return ProvisionedUser{}, err
		}
	}
	if !normalized.Active {
		if err := s.deactivateSideEffects(ctx, user.ID); err != nil {
			return ProvisionedUser{}, err
		}
	}

	return provisionedUserFromRow(user), nil
}

func (s *ProvisioningService) GetUser(ctx context.Context, publicID string) (ProvisionedUser, error) {
	id, err := uuid.Parse(strings.TrimSpace(publicID))
	if err != nil {
		return ProvisionedUser{}, ErrInvalidSCIMUser
	}

	user, err := s.queries.GetProvisionedUserByPublicID(ctx, db.GetProvisionedUserByPublicIDParams{
		Provider: scimIdentityProvider,
		PublicID: id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ProvisionedUser{}, ErrUnauthorized
	}
	if err != nil {
		return ProvisionedUser{}, fmt.Errorf("load provisioned user: %w", err)
	}
	return provisionedUserFromPublicIDRow(user), nil
}

func (s *ProvisioningService) GetUserByExternalID(ctx context.Context, externalID string) (ProvisionedUser, error) {
	user, err := s.queries.GetProvisionedUserByExternalID(ctx, db.GetProvisionedUserByExternalIDParams{
		Provider:   scimIdentityProvider,
		ExternalID: pgtype.Text{String: strings.TrimSpace(externalID), Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ProvisionedUser{}, ErrUnauthorized
	}
	if err != nil {
		return ProvisionedUser{}, fmt.Errorf("load provisioned user by external id: %w", err)
	}
	return provisionedUserFromRow(user), nil
}

func (s *ProvisioningService) ListUsers(ctx context.Context, startIndex, count int32) ([]ProvisionedUser, error) {
	if startIndex < 1 {
		startIndex = 1
	}
	if count <= 0 || count > 100 {
		count = 100
	}

	rows, err := s.queries.ListProvisionedUsers(ctx, db.ListProvisionedUsersParams{
		Provider: scimIdentityProvider,
		Limit:    count,
		Offset:   startIndex - 1,
	})
	if err != nil {
		return nil, fmt.Errorf("list provisioned users: %w", err)
	}

	users := make([]ProvisionedUser, 0, len(rows))
	for _, row := range rows {
		users = append(users, provisionedUserFromListRow(row))
	}
	return users, nil
}

func (s *ProvisioningService) DeactivateUser(ctx context.Context, publicID string) (ProvisionedUser, error) {
	user, err := s.GetUser(ctx, publicID)
	if err != nil {
		return ProvisionedUser{}, err
	}

	updated, err := s.queries.SetUserDeactivatedAt(ctx, db.SetUserDeactivatedAtParams{
		ID:            user.ID,
		DeactivatedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	})
	if err != nil {
		return ProvisionedUser{}, fmt.Errorf("deactivate provisioned user: %w", err)
	}
	if err := s.deactivateSideEffects(ctx, user.ID); err != nil {
		return ProvisionedUser{}, err
	}

	return ProvisionedUser{
		ID:          updated.ID,
		PublicID:    updated.PublicID.String(),
		ExternalID:  user.ExternalID,
		UserName:    updated.Email,
		DisplayName: updated.DisplayName,
		Active:      false,
	}, nil
}

func (s *ProvisioningService) UpsertGroup(ctx context.Context, input ProvisionedGroupInput) (ProvisionedGroup, error) {
	normalized, err := normalizeProvisionedGroup(input)
	if err != nil {
		return ProvisionedGroup{}, err
	}
	userIDs, err := s.resolveSCIMGroupMemberIDs(ctx, normalized.Members)
	if err != nil {
		return ProvisionedGroup{}, err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ProvisionedGroup{}, fmt.Errorf("begin scim group transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()
	qtx := s.queries.WithTx(tx)
	group, err := qtx.UpsertSCIMPlatformIAMGroup(ctx, db.UpsertSCIMPlatformIAMGroupParams{
		Name:        scimGroupName(normalized.ExternalID),
		DisplayName: normalized.DisplayName,
		Description: "SCIM managed group",
		ExternalID:  pgtype.Text{String: normalized.ExternalID, Valid: true},
	})
	if err != nil {
		return ProvisionedGroup{}, fmt.Errorf("upsert scim iam group: %w", err)
	}
	if err := qtx.ReplaceIAMGroupMembers(ctx, db.ReplaceIAMGroupMembersParams{
		GroupID:       group.ID,
		UserIds:       userIDs,
		AddedByUserID: pgtype.Int8{},
	}); err != nil {
		return ProvisionedGroup{}, fmt.Errorf("replace scim iam group members: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ProvisionedGroup{}, fmt.Errorf("commit scim group transaction: %w", err)
	}
	return s.GetGroup(ctx, group.PublicID.String())
}

func (s *ProvisioningService) GetGroup(ctx context.Context, publicID string) (ProvisionedGroup, error) {
	id, err := uuid.Parse(strings.TrimSpace(publicID))
	if err != nil {
		return ProvisionedGroup{}, ErrInvalidSCIMUser
	}
	group, err := s.queries.GetSCIMIAMGroupByPublicID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProvisionedGroup{}, ErrUnauthorized
	}
	if err != nil {
		return ProvisionedGroup{}, fmt.Errorf("load scim group: %w", err)
	}
	return s.provisionedGroupFromRow(ctx, group)
}

func (s *ProvisioningService) GetGroupByExternalID(ctx context.Context, externalID string) (ProvisionedGroup, error) {
	group, err := s.queries.GetSCIMIAMGroupByExternalID(ctx, pgtype.Text{String: strings.TrimSpace(externalID), Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return ProvisionedGroup{}, ErrUnauthorized
	}
	if err != nil {
		return ProvisionedGroup{}, fmt.Errorf("load scim group by external id: %w", err)
	}
	return s.provisionedGroupFromRow(ctx, group)
}

func (s *ProvisioningService) ListGroups(ctx context.Context, startIndex, count int32) ([]ProvisionedGroup, error) {
	if startIndex < 1 {
		startIndex = 1
	}
	if count <= 0 || count > 100 {
		count = 100
	}
	rows, err := s.queries.ListSCIMIAMGroups(ctx, db.ListSCIMIAMGroupsParams{
		LimitCount:  count,
		OffsetCount: startIndex - 1,
	})
	if err != nil {
		return nil, fmt.Errorf("list scim groups: %w", err)
	}
	groups := make([]ProvisionedGroup, 0, len(rows))
	for _, row := range rows {
		group, err := s.provisionedGroupFromRow(ctx, row)
		if err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, nil
}

func (s *ProvisioningService) DeactivateGroup(ctx context.Context, publicID string) (ProvisionedGroup, error) {
	id, err := uuid.Parse(strings.TrimSpace(publicID))
	if err != nil {
		return ProvisionedGroup{}, ErrInvalidSCIMUser
	}
	group, err := s.queries.GetSCIMIAMGroupByPublicID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProvisionedGroup{}, ErrUnauthorized
	}
	if err != nil {
		return ProvisionedGroup{}, fmt.Errorf("load scim group before archive: %w", err)
	}
	if s.iamGroupService != nil {
		if err := s.iamGroupService.CleanupExternallyManagedGroupBindings(ctx, group.PublicID.String()); err != nil {
			return ProvisionedGroup{}, err
		}
	}
	archived, err := s.queries.ArchiveIAMGroup(ctx, group.ID)
	if err != nil {
		return ProvisionedGroup{}, fmt.Errorf("archive scim group: %w", err)
	}
	out, err := s.provisionedGroupFromRow(ctx, archived)
	if err != nil {
		return ProvisionedGroup{}, err
	}
	out.Active = false
	return out, nil
}

func (s *ProvisioningService) createProvisionedUser(ctx context.Context, qtx *db.Queries, input ProvisionedUserInput) (db.GetProvisionedUserByExternalIDRow, error) {
	existing, err := qtx.GetUserByEmail(ctx, input.UserName)
	if err == nil {
		if err := qtx.CreateProvisionedUserIdentity(ctx, db.CreateProvisionedUserIdentityParams{
			UserID:             existing.ID,
			Provider:           scimIdentityProvider,
			Subject:            input.ExternalID,
			Email:              input.UserName,
			EmailVerified:      true,
			ExternalID:         pgtype.Text{String: input.ExternalID, Valid: true},
			ProvisioningSource: pgtype.Text{String: "scim", Valid: true},
		}); err != nil {
			return db.GetProvisionedUserByExternalIDRow{}, fmt.Errorf("create provisioned identity: %w", err)
		}
		if err := s.updateProvisionedUser(ctx, qtx, existing.ID, input); err != nil {
			return db.GetProvisionedUserByExternalIDRow{}, err
		}
		return rowFromUser(existing.ID, existing.PublicID.String(), input.UserName, input.DisplayName, deactivatedAtForActive(input.Active), existing.DefaultTenantID, input.ExternalID), nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return db.GetProvisionedUserByExternalIDRow{}, fmt.Errorf("lookup user by email: %w", err)
	}

	created, err := qtx.CreateOIDCUser(ctx, db.CreateOIDCUserParams{
		Email:       input.UserName,
		DisplayName: input.DisplayName,
	})
	if err != nil {
		return db.GetProvisionedUserByExternalIDRow{}, fmt.Errorf("create provisioned user: %w", err)
	}
	if err := qtx.CreateProvisionedUserIdentity(ctx, db.CreateProvisionedUserIdentityParams{
		UserID:             created.ID,
		Provider:           scimIdentityProvider,
		Subject:            input.ExternalID,
		Email:              input.UserName,
		EmailVerified:      true,
		ExternalID:         pgtype.Text{String: input.ExternalID, Valid: true},
		ProvisioningSource: pgtype.Text{String: "scim", Valid: true},
	}); err != nil {
		return db.GetProvisionedUserByExternalIDRow{}, fmt.Errorf("create provisioned identity: %w", err)
	}
	if !input.Active {
		if _, err := qtx.SetUserDeactivatedAt(ctx, db.SetUserDeactivatedAtParams{
			ID:            created.ID,
			DeactivatedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		}); err != nil {
			return db.GetProvisionedUserByExternalIDRow{}, fmt.Errorf("deactivate created provisioned user: %w", err)
		}
	}

	return rowFromUser(created.ID, created.PublicID.String(), input.UserName, input.DisplayName, deactivatedAtForActive(input.Active), created.DefaultTenantID, input.ExternalID), nil
}

func (s *ProvisioningService) updateProvisionedUser(ctx context.Context, qtx *db.Queries, userID int64, input ProvisionedUserInput) error {
	if _, err := qtx.UpdateUserProfile(ctx, db.UpdateUserProfileParams{
		ID:          userID,
		Email:       input.UserName,
		DisplayName: input.DisplayName,
	}); err != nil {
		return fmt.Errorf("update provisioned user profile: %w", err)
	}
	if _, err := qtx.SetUserDeactivatedAt(ctx, db.SetUserDeactivatedAtParams{
		ID:            userID,
		DeactivatedAt: deactivatedAtForActive(input.Active),
	}); err != nil {
		return fmt.Errorf("update provisioned user active state: %w", err)
	}
	if err := qtx.UpdateUserIdentityProvisioningProfile(ctx, db.UpdateUserIdentityProvisioningProfileParams{
		Provider:           scimIdentityProvider,
		Subject:            input.ExternalID,
		Email:              input.UserName,
		EmailVerified:      true,
		ExternalID:         pgtype.Text{String: input.ExternalID, Valid: true},
		ProvisioningSource: pgtype.Text{String: "scim", Valid: true},
	}); err != nil {
		return fmt.Errorf("update provisioned identity profile: %w", err)
	}
	return nil
}

func (s *ProvisioningService) deactivateSideEffects(ctx context.Context, userID int64) error {
	if _, err := s.queries.RemoveUserIAMGroupMemberships(ctx, userID); err != nil {
		return fmt.Errorf("remove deactivated user iam group memberships: %w", err)
	}
	if s.sessionService != nil {
		if err := s.sessionService.DeleteUserSessions(ctx, userID); err != nil {
			return err
		}
	}
	if s.delegationService != nil {
		if err := s.delegationService.DeleteAllGrantsForUser(ctx, userID); err != nil {
			return err
		}
	}
	if err := s.queries.DeleteOAuthUserGrantsByUserID(ctx, userID); err != nil {
		return fmt.Errorf("delete deactivated user grants: %w", err)
	}
	return nil
}

func normalizeProvisionedUser(input ProvisionedUserInput) (ProvisionedUserInput, error) {
	externalID := strings.TrimSpace(input.ExternalID)
	userName := strings.ToLower(strings.TrimSpace(input.UserName))
	displayName := strings.TrimSpace(input.DisplayName)
	if externalID == "" || userName == "" {
		return ProvisionedUserInput{}, ErrInvalidSCIMUser
	}
	if displayName == "" {
		displayName = fallbackDisplayName(userName, externalID)
	}
	return ProvisionedUserInput{
		ExternalID:  externalID,
		UserName:    userName,
		DisplayName: displayName,
		Active:      input.Active,
		Groups:      input.Groups,
	}, nil
}

func normalizeProvisionedGroup(input ProvisionedGroupInput) (ProvisionedGroupInput, error) {
	externalID := strings.TrimSpace(input.ExternalID)
	displayName := strings.TrimSpace(input.DisplayName)
	if externalID == "" || displayName == "" {
		return ProvisionedGroupInput{}, ErrInvalidSCIMUser
	}
	members := make([]string, 0, len(input.Members))
	seen := make(map[string]struct{}, len(input.Members))
	for _, member := range input.Members {
		member = strings.TrimSpace(member)
		if member == "" {
			continue
		}
		if _, ok := seen[member]; ok {
			continue
		}
		seen[member] = struct{}{}
		members = append(members, member)
	}
	return ProvisionedGroupInput{ExternalID: externalID, DisplayName: displayName, Members: members}, nil
}

func (s *ProvisioningService) resolveSCIMGroupMemberIDs(ctx context.Context, publicIDs []string) ([]int64, error) {
	userIDs := make([]int64, 0, len(publicIDs))
	for _, publicID := range publicIDs {
		parsed, err := uuid.Parse(strings.TrimSpace(publicID))
		if err != nil {
			return nil, ErrInvalidSCIMUser
		}
		user, err := s.queries.GetUserByPublicID(ctx, parsed)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidSCIMUser
		}
		if err != nil {
			return nil, fmt.Errorf("load scim group member: %w", err)
		}
		if user.DeactivatedAt.Valid {
			return nil, ErrInvalidSCIMUser
		}
		userIDs = append(userIDs, user.ID)
	}
	return userIDs, nil
}

func (s *ProvisioningService) provisionedGroupFromRow(ctx context.Context, row db.IamGroup) (ProvisionedGroup, error) {
	members, err := s.queries.ListIAMGroupMembers(ctx, row.ID)
	if err != nil {
		return ProvisionedGroup{}, fmt.Errorf("list scim group members: %w", err)
	}
	out := ProvisionedGroup{
		ID:          row.ID,
		PublicID:    row.PublicID.String(),
		DisplayName: row.DisplayName,
		Active:      row.Status == IAMGroupStatusActive && !row.DeletedAt.Valid,
		Members:     make([]ProvisionedGroupMember, 0, len(members)),
	}
	if row.ExternalID.Valid {
		out.ExternalID = row.ExternalID.String
	}
	for _, member := range members {
		out.Members = append(out.Members, ProvisionedGroupMember{
			UserID:       member.UserID,
			UserPublicID: member.UserPublicID.String(),
			DisplayName:  member.DisplayName,
		})
	}
	return out, nil
}

func scimGroupName(externalID string) string {
	normalized := strings.ToLower(strings.TrimSpace(externalID))
	var b strings.Builder
	for _, r := range normalized {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
			continue
		}
		b.WriteByte('-')
	}
	name := strings.Trim(b.String(), "-._")
	if name == "" {
		name = "group"
	}
	const prefix = "scim-"
	sum := sha256.Sum256([]byte(normalized))
	suffix := "-" + hex.EncodeToString(sum[:4])
	limit := maxIAMGroupNameLength - len(prefix) - len(suffix)
	if len(name) > limit {
		name = name[:limit]
	}
	return prefix + name + suffix
}

func deactivatedAtForActive(active bool) pgtype.Timestamptz {
	if active {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
}

func rowFromUser(id int64, publicID, email, displayName string, deactivatedAt pgtype.Timestamptz, defaultTenantID pgtype.Int8, externalID string) db.GetProvisionedUserByExternalIDRow {
	parsed, _ := uuid.Parse(publicID)
	return db.GetProvisionedUserByExternalIDRow{
		ID:                 id,
		PublicID:           parsed,
		Email:              email,
		DisplayName:        displayName,
		DeactivatedAt:      deactivatedAt,
		DefaultTenantID:    defaultTenantID,
		Provider:           scimIdentityProvider,
		Subject:            externalID,
		ExternalID:         pgtype.Text{String: externalID, Valid: true},
		ProvisioningSource: pgtype.Text{String: "scim", Valid: true},
	}
}

func provisionedUserFromRow(row db.GetProvisionedUserByExternalIDRow) ProvisionedUser {
	externalID := ""
	if row.ExternalID.Valid {
		externalID = row.ExternalID.String
	}
	return ProvisionedUser{
		ID:          row.ID,
		PublicID:    row.PublicID.String(),
		ExternalID:  externalID,
		UserName:    row.Email,
		DisplayName: row.DisplayName,
		Active:      !row.DeactivatedAt.Valid,
	}
}

func provisionedUserFromPublicIDRow(row db.GetProvisionedUserByPublicIDRow) ProvisionedUser {
	return provisionedUserFromRow(db.GetProvisionedUserByExternalIDRow(row))
}

func provisionedUserFromListRow(row db.ListProvisionedUsersRow) ProvisionedUser {
	return provisionedUserFromRow(db.GetProvisionedUserByExternalIDRow(row))
}
