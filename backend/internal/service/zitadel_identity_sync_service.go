package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	db "example.com/haohao/backend/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	ZitadelSyncTriggerManualSync    = "manual_sync"
	ZitadelSyncTriggerManualRepair  = "manual_repair"
	ZitadelSyncTriggerScheduledSync = "scheduled_sync"
	ZitadelSyncTriggerStartup       = "startup"
)

type ZitadelIdentitySyncConfig struct {
	Issuer          string
	ManagementToken string
	ProjectID       string
	HTTPClient      *http.Client
}

type ZitadelIdentitySyncService struct {
	pool      *pgxpool.Pool
	queries   *db.Queries
	iamGroups *IAMGroupService
	client    ZitadelDirectoryClient
	audit     AuditRecorder
	projectID string
}

type ZitadelDirectoryClient interface {
	ListGroups(ctx context.Context, orgID string) ([]ZitadelDirectoryGroup, error)
	ListGroupMembers(ctx context.Context, orgID, groupID string) ([]ZitadelDirectoryMember, error)
	ListRoleAssignments(ctx context.Context, orgID, projectID string) ([]ZitadelDirectoryRoleAssignment, error)
}

type ZitadelDirectoryGroup struct {
	ID          string
	Name        string
	DisplayName string
	Description string
}

type ZitadelDirectoryMember struct {
	UserID string
}

type ZitadelDirectoryRoleAssignment struct {
	ID        string
	UserID    string
	OrgID     string
	ProjectID string
	RoleKey   string
}

type ZitadelSyncInput struct {
	ActorUserID  int64
	Trigger      string
	Repair       bool
	AuditContext AuditContext
}

type ZitadelSyncResult struct {
	RunPublicID         string
	Status              string
	GroupCount          int32
	MemberCount         int32
	RoleAssignmentCount int32
	DriftCount          int32
	RepairedCount       int32
	SyncError           string
	Items               []ZitadelDriftItem
}

type ZitadelDriftItem struct {
	Kind          string `json:"kind"`
	ExternalOrgID string `json:"externalOrgId,omitempty"`
	ExternalID    string `json:"externalId,omitempty"`
	Subject       string `json:"subject,omitempty"`
	TargetScope   string `json:"targetScope,omitempty"`
	RoleCode      string `json:"roleCode,omitempty"`
	Message       string `json:"message"`
	Repairable    bool   `json:"repairable"`
}

func NewZitadelIdentitySyncService(pool *pgxpool.Pool, queries *db.Queries, iamGroups *IAMGroupService, client ZitadelDirectoryClient, audit AuditRecorder, projectID string) *ZitadelIdentitySyncService {
	return &ZitadelIdentitySyncService{
		pool:      pool,
		queries:   queries,
		iamGroups: iamGroups,
		client:    client,
		audit:     audit,
		projectID: strings.TrimSpace(projectID),
	}
}

func NewZitadelDirectoryHTTPClient(cfg ZitadelIdentitySyncConfig) *ZitadelDirectoryHTTPClient {
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &ZitadelDirectoryHTTPClient{
		baseURL:         strings.TrimRight(cfg.Issuer, "/"),
		managementToken: strings.TrimSpace(cfg.ManagementToken),
		httpClient:      httpClient,
	}
}

func (s *ZitadelIdentitySyncService) Drift(ctx context.Context) (ZitadelSyncResult, error) {
	return s.sync(ctx, ZitadelSyncInput{Trigger: ZitadelSyncTriggerManualSync})
}

func (s *ZitadelIdentitySyncService) Sync(ctx context.Context, input ZitadelSyncInput) (ZitadelSyncResult, error) {
	if strings.TrimSpace(input.Trigger) == "" {
		input.Trigger = ZitadelSyncTriggerManualSync
	}
	return s.sync(ctx, input)
}

func (s *ZitadelIdentitySyncService) sync(ctx context.Context, input ZitadelSyncInput) (ZitadelSyncResult, error) {
	if s == nil || s.pool == nil || s.queries == nil || s.client == nil {
		return ZitadelSyncResult{}, fmt.Errorf("zitadel identity sync service is not configured")
	}
	if input.Repair && s.iamGroups == nil {
		return ZitadelSyncResult{}, fmt.Errorf("iam group service is not configured")
	}

	var run db.ExternalIdentitySyncRun
	var runCreated bool
	if input.Repair || input.ActorUserID > 0 || input.Trigger == ZitadelSyncTriggerScheduledSync || input.Trigger == ZitadelSyncTriggerStartup {
		var err error
		run, err = s.queries.CreateExternalIdentitySyncRun(ctx, db.CreateExternalIdentitySyncRunParams{
			Provider:        ExternalIdentityProviderZitadel,
			Trigger:         input.Trigger,
			CreatedByUserID: int8FromPositiveInt64(input.ActorUserID),
		})
		if err != nil {
			return ZitadelSyncResult{}, fmt.Errorf("create zitadel sync run: %w", err)
		}
		runCreated = true
	}

	result, err := s.calculateAndMaybeRepair(ctx, input)
	if runCreated {
		status := "succeeded"
		syncError := ""
		if err != nil {
			status = "failed"
			syncError = err.Error()
		}
		completed, completeErr := s.queries.CompleteExternalIdentitySyncRun(ctx, db.CompleteExternalIdentitySyncRunParams{
			ID:                  run.ID,
			Status:              status,
			GroupCount:          result.GroupCount,
			MemberCount:         result.MemberCount,
			RoleAssignmentCount: result.RoleAssignmentCount,
			DriftCount:          int32(len(result.Items)),
			RepairedCount:       result.RepairedCount,
			SyncError:           syncError,
		})
		if completeErr != nil && err == nil {
			err = fmt.Errorf("complete zitadel sync run: %w", completeErr)
		}
		result.RunPublicID = completed.PublicID.String()
		result.Status = status
		result.SyncError = syncError
	}
	if err != nil {
		return result, err
	}
	result.DriftCount = int32(len(result.Items))
	if result.Status == "" {
		result.Status = "succeeded"
	}
	return result, nil
}

func (s *ZitadelIdentitySyncService) calculateAndMaybeRepair(ctx context.Context, input ZitadelSyncInput) (ZitadelSyncResult, error) {
	result := ZitadelSyncResult{}
	superadminCount, err := s.queries.CountUsersWithRoleCode(ctx, "platform_system_superadmin")
	if err != nil {
		return result, fmt.Errorf("count platform system superadmins: %w", err)
	}
	if superadminCount == 0 {
		result.Items = append(result.Items, ZitadelDriftItem{Kind: "missing_bootstrap_superadmin", Message: "No active platform_system_superadmin user exists", Repairable: false})
	}
	mappings, err := s.queries.ListActiveTenantIdentityMappings(ctx, ExternalIdentityProviderZitadel)
	if err != nil {
		return result, fmt.Errorf("list active tenant identity mappings: %w", err)
	}
	if len(mappings) == 0 {
		result.Items = append(result.Items, ZitadelDriftItem{Kind: "missing_tenant_mapping", Message: "No active Zitadel tenant identity mappings are configured", Repairable: false})
	}
	roleMappings, err := s.queries.ListActiveExternalRoleMappings(ctx, ExternalIdentityProviderZitadel)
	if err != nil {
		return result, fmt.Errorf("list active zitadel role mappings: %w", err)
	}
	roleMap := indexRoleMappings(roleMappings)

	activeGroups, err := s.queries.ListActiveZitadelIAMGroups(ctx)
	if err != nil {
		return result, fmt.Errorf("list active zitadel groups: %w", err)
	}
	localGroups := map[string]db.IamGroup{}
	for _, group := range activeGroups {
		if group.ExternalID.Valid {
			localGroups[group.ExternalID.String] = group
		}
	}
	localMembers, err := s.queries.ListZitadelGroupMembers(ctx)
	if err != nil {
		return result, fmt.Errorf("list zitadel group members: %w", err)
	}
	localMembersByGroup := map[string]map[int64]struct{}{}
	for _, member := range localMembers {
		if !member.ExternalGroupID.Valid {
			continue
		}
		if localMembersByGroup[member.ExternalGroupID.String] == nil {
			localMembersByGroup[member.ExternalGroupID.String] = map[int64]struct{}{}
		}
		localMembersByGroup[member.ExternalGroupID.String][member.UserID] = struct{}{}
	}
	activeRoleAssignments, err := s.queries.ListActiveExternalRoleAssignments(ctx, ExternalIdentityProviderZitadel)
	if err != nil {
		return result, fmt.Errorf("list active external role assignments: %w", err)
	}
	activeRoleAssignmentKeys := map[string]struct{}{}
	for _, assignment := range activeRoleAssignments {
		activeRoleAssignmentKeys[externalRoleAssignmentKey(assignment.ExternalProjectID, assignment.ExternalOrgID, assignment.ExternalUserID, assignment.ExternalRoleKey, assignment.TargetScope, assignment.TenantID.Int64, assignment.RoleID)] = struct{}{}
	}

	seenGroups := map[string]struct{}{}
	seenRoleAssignments := map[string]struct{}{}
	for _, mapping := range mappings {
		groups, err := s.client.ListGroups(ctx, mapping.ExternalOrgID)
		if err != nil {
			_ = s.queries.UpdateTenantIdentityMappingSyncState(ctx, db.UpdateTenantIdentityMappingSyncStateParams{ID: mapping.ID, SyncError: err.Error()})
			result.Items = append(result.Items, ZitadelDriftItem{Kind: "sync_error", ExternalOrgID: mapping.ExternalOrgID, Message: err.Error(), Repairable: false})
			continue
		}
		_ = s.queries.UpdateTenantIdentityMappingSyncState(ctx, db.UpdateTenantIdentityMappingSyncStateParams{ID: mapping.ID, SyncError: ""})
		for _, group := range groups {
			group = normalizeDirectoryGroup(group)
			if group.ID == "" {
				continue
			}
			seenGroups[group.ID] = struct{}{}
			result.GroupCount++
			local, ok := localGroups[group.ID]
			if !ok {
				result.Items = append(result.Items, ZitadelDriftItem{Kind: "missing_group", ExternalOrgID: mapping.ExternalOrgID, ExternalID: group.ID, Message: "Zitadel group is missing in HaoHao", Repairable: true})
			}
			if input.Repair {
				upserted, err := s.queries.UpsertZitadelPlatformIAMGroup(ctx, db.UpsertZitadelPlatformIAMGroupParams{
					Name:            zitadelGroupName(group.ID),
					DisplayName:     group.DisplayName,
					Description:     group.Description,
					ExternalID:      textFromString(group.ID),
					CreatedByUserID: int8FromPositiveInt64(input.ActorUserID),
				})
				if err != nil {
					return result, fmt.Errorf("upsert zitadel group %s: %w", group.ID, err)
				}
				local = upserted
				localGroups[group.ID] = upserted
			}

			members, err := s.client.ListGroupMembers(ctx, mapping.ExternalOrgID, group.ID)
			if err != nil {
				result.Items = append(result.Items, ZitadelDriftItem{Kind: "sync_error", ExternalOrgID: mapping.ExternalOrgID, ExternalID: group.ID, Message: err.Error(), Repairable: false})
				continue
			}
			memberExternalIDs := memberIDs(members)
			result.MemberCount += int32(len(memberExternalIDs))
			userByExternalID, err := s.resolveZitadelUsers(ctx, memberExternalIDs)
			if err != nil {
				return result, err
			}
			memberUserIDs := make([]int64, 0, len(memberExternalIDs))
			for _, memberID := range memberExternalIDs {
				userID, ok := userByExternalID[memberID]
				if !ok {
					result.Items = append(result.Items, ZitadelDriftItem{Kind: "missing_member", ExternalOrgID: mapping.ExternalOrgID, ExternalID: group.ID, Subject: memberID, Message: "Zitadel group member has no HaoHao user identity", Repairable: false})
					continue
				}
				memberUserIDs = append(memberUserIDs, userID)
			}
			if !input.Repair && ok {
				desired := map[int64]struct{}{}
				for _, userID := range memberUserIDs {
					desired[userID] = struct{}{}
					if _, exists := localMembersByGroup[group.ID][userID]; !exists {
						result.Items = append(result.Items, ZitadelDriftItem{Kind: "missing_member", ExternalOrgID: mapping.ExternalOrgID, ExternalID: group.ID, Message: "Zitadel group member is missing in HaoHao", Repairable: true})
					}
				}
				for userID := range localMembersByGroup[group.ID] {
					if _, exists := desired[userID]; !exists {
						result.Items = append(result.Items, ZitadelDriftItem{Kind: "stale_member", ExternalOrgID: mapping.ExternalOrgID, ExternalID: group.ID, Subject: fmt.Sprint(userID), Message: "HaoHao Zitadel group member is no longer present in Zitadel", Repairable: true})
					}
				}
			}
			if ok || input.Repair {
				if input.Repair {
					if err := s.iamGroups.ReplaceExternallyManagedGroupMembers(ctx, input.ActorUserID, local.PublicID.String(), memberUserIDs); err != nil {
						return result, fmt.Errorf("replace zitadel group members %s: %w", group.ID, err)
					}
					result.RepairedCount++
				}
			}
		}

		assignments, err := s.client.ListRoleAssignments(ctx, mapping.ExternalOrgID, s.projectID)
		if err != nil {
			result.Items = append(result.Items, ZitadelDriftItem{Kind: "sync_error", ExternalOrgID: mapping.ExternalOrgID, Message: err.Error(), Repairable: false})
			continue
		}
		for _, assignment := range assignments {
			assignment = normalizeDirectoryRoleAssignment(assignment, mapping.ExternalOrgID, s.projectID)
			if assignment.UserID == "" || assignment.RoleKey == "" {
				continue
			}
			result.RoleAssignmentCount++
			roleMapping, ok := roleMap[roleMappingKey(assignment.ProjectID, assignment.RoleKey)]
			if !ok {
				roleMapping, ok = roleMap[roleMappingKey("", assignment.RoleKey)]
			}
			if !ok {
				result.Items = append(result.Items, ZitadelDriftItem{Kind: "unknown_role_mapping", ExternalOrgID: mapping.ExternalOrgID, Subject: assignment.UserID, ExternalID: assignment.RoleKey, Message: "Zitadel role assignment has no active HaoHao role mapping", Repairable: false})
				continue
			}
			userByExternalID, err := s.resolveZitadelUsers(ctx, []string{assignment.UserID})
			if err != nil {
				return result, err
			}
			userID, ok := userByExternalID[assignment.UserID]
			if !ok {
				result.Items = append(result.Items, ZitadelDriftItem{Kind: "missing_role_assignment", ExternalOrgID: mapping.ExternalOrgID, Subject: assignment.UserID, ExternalID: assignment.RoleKey, TargetScope: roleMapping.TargetScope, RoleCode: roleMapping.TargetRoleCode, Message: "Zitadel role assignment user has no HaoHao user identity", Repairable: false})
				continue
			}
			roles, err := s.queries.GetRolesByCode(ctx, []string{roleMapping.TargetRoleCode})
			if err != nil {
				return result, fmt.Errorf("get target role code: %w", err)
			}
			if len(roles) == 0 {
				result.Items = append(result.Items, ZitadelDriftItem{Kind: "missing_role_assignment", ExternalOrgID: mapping.ExternalOrgID, Subject: assignment.UserID, ExternalID: assignment.RoleKey, TargetScope: roleMapping.TargetScope, RoleCode: roleMapping.TargetRoleCode, Message: "target role code is missing", Repairable: false})
				continue
			}
			seenKey := externalRoleAssignmentKey(assignment.ProjectID, mapping.ExternalOrgID, assignment.UserID, assignment.RoleKey, roleMapping.TargetScope, mapping.TenantID, roles[0].ID)
			seenRoleAssignments[seenKey] = struct{}{}
			if !input.Repair {
				if _, exists := activeRoleAssignmentKeys[seenKey]; !exists {
					result.Items = append(result.Items, ZitadelDriftItem{Kind: "missing_role_assignment", ExternalOrgID: mapping.ExternalOrgID, Subject: assignment.UserID, ExternalID: assignment.RoleKey, TargetScope: roleMapping.TargetScope, RoleCode: roleMapping.TargetRoleCode, Message: "Zitadel role assignment is missing in HaoHao", Repairable: true})
				}
			}
			if input.Repair {
				tenantID := pgtype.Int8{}
				if roleMapping.TargetScope == "tenant" {
					tenantID = pgtype.Int8{Int64: mapping.TenantID, Valid: true}
				}
				if _, err := s.queries.UpsertExternalRoleAssignment(ctx, db.UpsertExternalRoleAssignmentParams{
					Provider:             ExternalIdentityProviderZitadel,
					ExternalAssignmentID: fallbackAssignmentID(assignment),
					ExternalProjectID:    assignment.ProjectID,
					ExternalOrgID:        mapping.ExternalOrgID,
					ExternalUserID:       assignment.UserID,
					ExternalRoleKey:      assignment.RoleKey,
					RoleMappingID:        pgtype.Int8{Int64: roleMapping.ID, Valid: true},
					UserID:               userID,
					TenantID:             tenantID,
					RoleID:               roles[0].ID,
					TargetScope:          roleMapping.TargetScope,
				}); err != nil {
					return result, fmt.Errorf("upsert external role assignment: %w", err)
				}
				if roleMapping.TargetScope == "platform" {
					if err := s.queries.AssignUserRole(ctx, db.AssignUserRoleParams{UserID: userID, RoleID: roles[0].ID}); err != nil {
						return result, fmt.Errorf("assign platform role: %w", err)
					}
				} else {
					if err := s.queries.UpsertTenantMembership(ctx, db.UpsertTenantMembershipParams{UserID: userID, TenantID: mapping.TenantID, RoleID: roles[0].ID, Source: "zitadel"}); err != nil {
						return result, fmt.Errorf("upsert zitadel tenant membership: %w", err)
					}
				}
				result.RepairedCount++
			}
		}
	}

	for externalID, group := range localGroups {
		if _, ok := seenGroups[externalID]; ok {
			continue
		}
		result.Items = append(result.Items, ZitadelDriftItem{Kind: "stale_group", ExternalID: externalID, Message: "HaoHao Zitadel group is no longer present in mapped Zitadel orgs", Repairable: true})
		if input.Repair {
			if err := s.iamGroups.CleanupExternallyManagedGroupBindings(ctx, group.PublicID.String()); err != nil {
				return result, fmt.Errorf("cleanup stale zitadel group bindings: %w", err)
			}
			if _, err := s.queries.ArchiveIAMGroup(ctx, group.ID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return result, fmt.Errorf("archive stale zitadel group: %w", err)
			}
			result.RepairedCount++
		}
	}

	if err := s.revokeStaleRoleAssignments(ctx, input, seenRoleAssignments, &result); err != nil {
		return result, err
	}
	return result, nil
}

func (s *ZitadelIdentitySyncService) revokeStaleRoleAssignments(ctx context.Context, input ZitadelSyncInput, seen map[string]struct{}, result *ZitadelSyncResult) error {
	assignments, err := s.queries.ListActiveExternalRoleAssignments(ctx, ExternalIdentityProviderZitadel)
	if err != nil {
		return fmt.Errorf("list active external role assignments: %w", err)
	}
	for _, assignment := range assignments {
		key := externalRoleAssignmentKey(assignment.ExternalProjectID, assignment.ExternalOrgID, assignment.ExternalUserID, assignment.ExternalRoleKey, assignment.TargetScope, assignment.TenantID.Int64, assignment.RoleID)
		if _, ok := seen[key]; ok {
			continue
		}
		result.Items = append(result.Items, ZitadelDriftItem{Kind: "stale_role_assignment", ExternalOrgID: assignment.ExternalOrgID, Subject: assignment.ExternalUserID, ExternalID: assignment.ExternalRoleKey, TargetScope: assignment.TargetScope, Message: "HaoHao role assignment is no longer present in Zitadel", Repairable: true})
		if !input.Repair {
			continue
		}
		revoked, err := s.queries.RevokeExternalRoleAssignmentByID(ctx, assignment.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return fmt.Errorf("revoke external role assignment: %w", err)
		}
		if revoked.TargetScope == "platform" {
			if err := s.queries.DeleteUserRoleIfNoActiveExternalOwner(ctx, db.DeleteUserRoleIfNoActiveExternalOwnerParams{UserID: revoked.UserID, RoleID: revoked.RoleID, Provider: ExternalIdentityProviderZitadel}); err != nil {
				return fmt.Errorf("delete stale platform role: %w", err)
			}
		} else if revoked.TenantID.Valid {
			if err := s.queries.DeactivateZitadelTenantMembershipIfNoActiveExternalOwner(ctx, db.DeactivateZitadelTenantMembershipIfNoActiveExternalOwnerParams{UserID: revoked.UserID, TenantID: revoked.TenantID.Int64, RoleID: revoked.RoleID, Provider: ExternalIdentityProviderZitadel}); err != nil {
				return fmt.Errorf("deactivate stale tenant membership: %w", err)
			}
		}
		result.RepairedCount++
	}
	return nil
}

func (s *ZitadelIdentitySyncService) resolveZitadelUsers(ctx context.Context, externalIDs []string) (map[string]int64, error) {
	out := map[string]int64{}
	externalIDs = normalizeExternalIDs(externalIDs)
	if len(externalIDs) == 0 {
		return out, nil
	}
	rows, err := s.queries.ListZitadelUserIdentityLinks(ctx, externalIDs)
	if err != nil {
		return nil, fmt.Errorf("list zitadel user identity links: %w", err)
	}
	for _, row := range rows {
		out[row.Subject] = row.UserID
		if row.ExternalID.Valid && row.ExternalID.String != "" {
			out[row.ExternalID.String] = row.UserID
		}
	}
	return out, nil
}

func indexRoleMappings(rows []db.ExternalRoleMapping) map[string]db.ExternalRoleMapping {
	out := make(map[string]db.ExternalRoleMapping, len(rows))
	for _, row := range rows {
		out[roleMappingKey(row.ExternalProjectID, row.ExternalRoleKey)] = row
	}
	return out
}

func roleMappingKey(projectID, roleKey string) string {
	return strings.TrimSpace(projectID) + "\x00" + strings.TrimSpace(roleKey)
}

func externalRoleAssignmentKey(projectID, orgID, userID, roleKey, scope string, tenantID, roleID int64) string {
	if scope == "platform" {
		tenantID = 0
	}
	return strings.Join([]string{projectID, orgID, userID, roleKey, scope, fmt.Sprint(tenantID), fmt.Sprint(roleID)}, "\x00")
}

func normalizeDirectoryGroup(group ZitadelDirectoryGroup) ZitadelDirectoryGroup {
	group.ID = strings.TrimSpace(group.ID)
	group.Name = strings.TrimSpace(group.Name)
	group.DisplayName = strings.TrimSpace(group.DisplayName)
	group.Description = strings.TrimSpace(group.Description)
	if group.DisplayName == "" {
		group.DisplayName = group.Name
	}
	if group.DisplayName == "" {
		group.DisplayName = zitadelGroupName(group.ID)
	}
	return group
}

func normalizeDirectoryRoleAssignment(item ZitadelDirectoryRoleAssignment, orgID, projectID string) ZitadelDirectoryRoleAssignment {
	item.ID = strings.TrimSpace(item.ID)
	item.UserID = strings.TrimSpace(item.UserID)
	item.OrgID = strings.TrimSpace(item.OrgID)
	item.ProjectID = strings.TrimSpace(item.ProjectID)
	item.RoleKey = strings.TrimSpace(item.RoleKey)
	if item.OrgID == "" {
		item.OrgID = orgID
	}
	if item.ProjectID == "" {
		item.ProjectID = projectID
	}
	return item
}

func memberIDs(members []ZitadelDirectoryMember) []string {
	ids := make([]string, 0, len(members))
	for _, member := range members {
		if id := strings.TrimSpace(member.UserID); id != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return normalizeExternalIDs(ids)
}

func fallbackAssignmentID(item ZitadelDirectoryRoleAssignment) string {
	if strings.TrimSpace(item.ID) != "" {
		return strings.TrimSpace(item.ID)
	}
	return strings.Join([]string{item.ProjectID, item.OrgID, item.UserID, item.RoleKey}, ":")
}

type ZitadelDirectoryHTTPClient struct {
	baseURL         string
	managementToken string
	httpClient      *http.Client
}

func (c *ZitadelDirectoryHTTPClient) ListGroups(ctx context.Context, orgID string) ([]ZitadelDirectoryGroup, error) {
	var payload map[string]any
	if err := c.getJSON(ctx, "/management/v1/groups", orgID, url.Values{}, &payload); err != nil {
		return nil, err
	}
	items := listFromPayload(payload, "result", "groups")
	groups := make([]ZitadelDirectoryGroup, 0, len(items))
	for _, item := range items {
		groups = append(groups, ZitadelDirectoryGroup{
			ID:          jsonFirstString(item, "id", "groupId"),
			Name:        jsonFirstString(item, "name", "displayName"),
			DisplayName: jsonFirstString(item, "displayName", "name"),
			Description: jsonFirstString(item, "description"),
		})
	}
	return groups, nil
}

func (c *ZitadelDirectoryHTTPClient) ListGroupMembers(ctx context.Context, orgID, groupID string) ([]ZitadelDirectoryMember, error) {
	var payload map[string]any
	path := "/management/v1/groups/" + url.PathEscape(groupID) + "/members"
	if err := c.getJSON(ctx, path, orgID, url.Values{}, &payload); err != nil {
		return nil, err
	}
	items := listFromPayload(payload, "result", "members")
	members := make([]ZitadelDirectoryMember, 0, len(items))
	for _, item := range items {
		members = append(members, ZitadelDirectoryMember{UserID: jsonFirstString(item, "userId", "id")})
	}
	return members, nil
}

func (c *ZitadelDirectoryHTTPClient) ListRoleAssignments(ctx context.Context, orgID, projectID string) ([]ZitadelDirectoryRoleAssignment, error) {
	body := map[string]any{}
	if projectID != "" {
		body["projectId"] = projectID
	}
	var payload map[string]any
	if err := c.postJSON(ctx, "/management/v1/users/grants/_search", orgID, body, &payload); err != nil {
		return nil, err
	}
	items := listFromPayload(payload, "result", "grants", "userGrants")
	assignments := make([]ZitadelDirectoryRoleAssignment, 0, len(items))
	for _, item := range items {
		roleKeys := stringList(item["roleKeys"])
		if len(roleKeys) == 0 {
			roleKeys = stringList(item["roles"])
		}
		for _, roleKey := range roleKeys {
			assignments = append(assignments, ZitadelDirectoryRoleAssignment{
				ID:        jsonFirstString(item, "id", "grantId"),
				UserID:    jsonFirstString(item, "userId", "userID"),
				OrgID:     jsonFirstString(item, "orgId", "orgID"),
				ProjectID: jsonFirstString(item, "projectId", "projectID"),
				RoleKey:   roleKey,
			})
		}
	}
	return assignments, nil
}

func (c *ZitadelDirectoryHTTPClient) getJSON(ctx context.Context, path, orgID string, query url.Values, out any) error {
	return c.doJSON(ctx, http.MethodGet, path, orgID, query, nil, out)
}

func (c *ZitadelDirectoryHTTPClient) postJSON(ctx context.Context, path, orgID string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	return c.doJSON(ctx, http.MethodPost, path, orgID, nil, reader, out)
}

func (c *ZitadelDirectoryHTTPClient) doJSON(ctx context.Context, method, path, orgID string, query url.Values, body io.Reader, out any) error {
	if c == nil || c.baseURL == "" || c.managementToken == "" {
		return fmt.Errorf("zitadel directory client is not configured")
	}
	u, err := url.Parse(c.baseURL + path)
	if err != nil {
		return err
	}
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.managementToken)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.TrimSpace(orgID) != "" {
		req.Header.Set("x-zitadel-orgid", strings.TrimSpace(orgID))
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("zitadel %s %s returned %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode zitadel response: %w", err)
	}
	return nil
}

func listFromPayload(payload map[string]any, keys ...string) []map[string]any {
	for _, key := range keys {
		if items := objectList(payload[key]); len(items) > 0 {
			return items
		}
	}
	if details, ok := payload["details"].(map[string]any); ok {
		for _, key := range keys {
			if items := objectList(details[key]); len(items) > 0 {
				return items
			}
		}
	}
	return nil
}

func objectList(value any) []map[string]any {
	raw, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if obj, ok := item.(map[string]any); ok {
			out = append(out, obj)
		}
	}
	return out
}

func jsonFirstString(item map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := item[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func stringList(value any) []string {
	switch v := value.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				out = append(out, strings.TrimSpace(text))
			}
		}
		return out
	case []string:
		return normalizeExternalIDs(v)
	case string:
		if strings.TrimSpace(v) == "" {
			return nil
		}
		return []string{strings.TrimSpace(v)}
	default:
		return nil
	}
}
