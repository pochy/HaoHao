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
)

var (
	ErrEffectivePermissionInvalidInput = errors.New("invalid effective permission input")
	ErrEffectivePermissionNotFound     = errors.New("effective permission target not found")
)

type EffectivePermissionService struct {
	queries *db.Queries
	openFGA OpenFGAClient
	now     func() time.Time
}

type EffectivePermissionReport struct {
	User                EffectivePermissionUser
	Tenant              *EffectivePermissionTenant
	PlatformRoles       []EffectiveRoleSource
	TenantRoles         []EffectiveRoleSource
	ResourcePermissions []EffectiveResourcePermissionSource
	Check               *EffectivePermissionCheck
}

type DirectGrantReportFilter struct {
	Kind            string
	IncludeInactive bool
	Limit           int32
}

type DirectGrantReport struct {
	Tenant  EffectivePermissionTenant
	Summary DirectGrantReportSummary
	Items   []DirectGrantReportItem
}

type DirectGrantReportSummary struct {
	Total                   int32
	TenantRoleCount         int32
	TenantRoleOverrideCount int32
	DriveShareCount         int32
	DataAccessGrantCount    int32
}

type DirectGrantReportItem struct {
	GrantKind          string
	PermissionID       string
	UserPublicID       string
	Email              string
	DisplayName        string
	Deactivated        bool
	RoleCode           string
	Action             string
	Source             string
	Status             string
	Effective          bool
	Reason             string
	ResourceType       string
	ResourcePublicID   string
	ResourceName       string
	CreatedAt          *time.Time
	UpdatedAt          *time.Time
	RevokedAt          *time.Time
	sortCreatedAt      time.Time
	sortResourceName   string
	sortResourcePublic string
}

type EffectivePermissionUser struct {
	ID          int64
	PublicID    string
	Email       string
	DisplayName string
	Deactivated bool
}

type EffectivePermissionTenant struct {
	ID          int64
	Slug        string
	DisplayName string
}

type EffectiveRoleSource struct {
	RoleCode        string
	ScopeType       string
	Tenant          *EffectivePermissionTenant
	Source          string
	Effective       bool
	Reason          string
	GroupPublicID   string
	GroupName       string
	BindingPublicID string
	Effect          string
	CreatedAt       *time.Time
	UpdatedAt       *time.Time
	ExpiresAt       *time.Time
}

type EffectiveResourcePermissionSource struct {
	PermissionID     string
	PermissionKind   string
	ScopeType        string
	Tenant           EffectivePermissionTenant
	ResourceType     string
	ResourcePublicID string
	ResourceName     string
	RoleCode         string
	Action           string
	Source           string
	Effective        bool
	Reason           string
	GroupPublicID    string
	GroupName        string
	BindingPublicID  string
	CreatedAt        *time.Time
	UpdatedAt        *time.Time
	RevokedAt        *time.Time
	ExpiresAt        *time.Time
	SyncedAt         *time.Time
	OpenFGAUser      string
	OpenFGARelation  string
	OpenFGAObject    string
}

type EffectivePermissionCheckInput struct {
	TenantSlug       string
	ResourceType     string
	ResourcePublicID string
	Action           string
}

type EffectivePermissionCheck struct {
	Requested        bool
	Allowed          bool
	Decision         string
	Reason           string
	Tenant           *EffectivePermissionTenant
	ResourceType     string
	ResourcePublicID string
	Action           string
	Tuple            *OpenFGATuple
	MatchedSources   []EffectiveResourcePermissionSource
	OpenFGAError     string
}

func NewEffectivePermissionService(queries *db.Queries, openFGA OpenFGAClient) *EffectivePermissionService {
	return &EffectivePermissionService{queries: queries, openFGA: openFGA, now: time.Now}
}

func (s *EffectivePermissionService) DirectGrantReport(ctx context.Context, tenantSlug string, filter DirectGrantReportFilter) (DirectGrantReport, error) {
	if s == nil || s.queries == nil {
		return DirectGrantReport{}, fmt.Errorf("effective permission service is not configured")
	}
	filter = normalizeDirectGrantReportFilter(filter)
	tenant, err := s.queries.GetTenantBySlug(ctx, strings.ToLower(strings.TrimSpace(tenantSlug)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DirectGrantReport{}, ErrEffectivePermissionNotFound
		}
		return DirectGrantReport{}, fmt.Errorf("load tenant: %w", err)
	}
	report := DirectGrantReport{
		Tenant: EffectivePermissionTenant{ID: tenant.ID, Slug: tenant.Slug, DisplayName: tenant.DisplayName},
	}
	if directGrantKindMatches(filter.Kind, "tenant_role") {
		if err := s.appendDirectGrantTenantRoles(ctx, tenant.ID, filter.IncludeInactive, &report); err != nil {
			return DirectGrantReport{}, err
		}
	}
	if directGrantKindMatches(filter.Kind, "tenant_role_override") {
		if err := s.appendDirectGrantTenantRoleOverrides(ctx, tenant.ID, filter.IncludeInactive, &report); err != nil {
			return DirectGrantReport{}, err
		}
	}
	if directGrantKindMatches(filter.Kind, "drive_share") {
		if err := s.appendDirectGrantDriveShares(ctx, tenant.ID, filter.IncludeInactive, &report); err != nil {
			return DirectGrantReport{}, err
		}
	}
	if directGrantKindMatches(filter.Kind, "data_access_grant") {
		if err := s.appendDirectGrantDataAccessGrants(ctx, tenant.ID, filter.IncludeInactive, &report); err != nil {
			return DirectGrantReport{}, err
		}
	}
	sortDirectGrantReportItems(report.Items)
	if int32(len(report.Items)) > filter.Limit {
		report.Items = report.Items[:filter.Limit]
	}
	report.Summary = summarizeDirectGrantReportItems(report.Items)
	return report, nil
}

func (s *EffectivePermissionService) Report(ctx context.Context, userPublicID string, tenantSlug string, checkInput *EffectivePermissionCheckInput) (EffectivePermissionReport, error) {
	if s == nil || s.queries == nil {
		return EffectivePermissionReport{}, fmt.Errorf("effective permission service is not configured")
	}
	parsed, err := uuid.Parse(strings.TrimSpace(userPublicID))
	if err != nil {
		return EffectivePermissionReport{}, ErrEffectivePermissionInvalidInput
	}
	user, err := s.queries.GetUserByPublicID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return EffectivePermissionReport{}, ErrEffectivePermissionNotFound
		}
		return EffectivePermissionReport{}, fmt.Errorf("load user: %w", err)
	}
	report := EffectivePermissionReport{
		User: EffectivePermissionUser{
			ID:          user.ID,
			PublicID:    user.PublicID.String(),
			Email:       user.Email,
			DisplayName: user.DisplayName,
			Deactivated: user.DeactivatedAt.Valid,
		},
	}
	var tenantFilter *db.Tenant
	if strings.TrimSpace(tenantSlug) != "" {
		tenant, err := s.queries.GetTenantBySlug(ctx, strings.ToLower(strings.TrimSpace(tenantSlug)))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return EffectivePermissionReport{}, ErrEffectivePermissionNotFound
			}
			return EffectivePermissionReport{}, fmt.Errorf("load tenant: %w", err)
		}
		tenantFilter = &tenant
		report.Tenant = &EffectivePermissionTenant{ID: tenant.ID, Slug: tenant.Slug, DisplayName: tenant.DisplayName}
	}

	now := s.now()
	if tenantFilter == nil {
		platformRows, err := s.queries.ListEffectivePlatformRoleRows(ctx, user.ID)
		if err != nil {
			return EffectivePermissionReport{}, fmt.Errorf("list platform roles: %w", err)
		}
		for _, row := range platformRows {
			report.PlatformRoles = append(report.PlatformRoles, EffectiveRoleSource{
				RoleCode:  row.RoleCode,
				ScopeType: "platform",
				Source:    "direct",
				Effective: !report.User.Deactivated,
				Reason:    effectiveReason(!report.User.Deactivated, "active", "user_deactivated"),
				CreatedAt: effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
			})
		}
	}

	if err := s.appendTenantRoles(ctx, user.ID, tenantFilter, !report.User.Deactivated, now, &report); err != nil {
		return EffectivePermissionReport{}, err
	}
	if err := s.appendResourcePermissions(ctx, user.ID, tenantFilter, !report.User.Deactivated, now, &report); err != nil {
		return EffectivePermissionReport{}, err
	}
	sortEffectiveReport(&report)

	if checkInput != nil && strings.TrimSpace(checkInput.ResourceType) != "" {
		check, err := s.check(ctx, report.User, tenantFilter, *checkInput, report.ResourcePermissions)
		if err != nil {
			return EffectivePermissionReport{}, err
		}
		report.Check = &check
	}
	return report, nil
}

func (s *EffectivePermissionService) appendTenantRoles(ctx context.Context, userID int64, tenantFilter *db.Tenant, userActive bool, now time.Time, report *EffectivePermissionReport) error {
	rows, err := s.queries.ListEffectiveTenantRoleRows(ctx, userID)
	if err != nil {
		return fmt.Errorf("list tenant roles: %w", err)
	}
	for _, row := range rows {
		if !tenantMatches(tenantFilter, row.TenantID) {
			continue
		}
		active := userActive && row.TenantActive && row.MembershipActive
		report.TenantRoles = append(report.TenantRoles, EffectiveRoleSource{
			RoleCode:  row.RoleCode,
			ScopeType: "tenant",
			Tenant:    &EffectivePermissionTenant{ID: row.TenantID, Slug: row.TenantSlug, DisplayName: row.TenantDisplayName},
			Source:    row.Source,
			Effective: active,
			Reason:    tenantRoleReason(userActive, row.TenantActive, row.MembershipActive),
			CreatedAt: effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
			UpdatedAt: effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
		})
	}
	overrides, err := s.queries.ListEffectiveTenantRoleOverrideRows(ctx, userID)
	if err != nil {
		return fmt.Errorf("list tenant role overrides: %w", err)
	}
	for _, row := range overrides {
		if !tenantMatches(tenantFilter, row.TenantID) {
			continue
		}
		active := userActive && row.Effect == "allow"
		reason := "override_allow"
		if !userActive {
			reason = "user_deactivated"
		} else if row.Effect == "deny" {
			reason = "override_deny"
		}
		report.TenantRoles = append(report.TenantRoles, EffectiveRoleSource{
			RoleCode:  row.RoleCode,
			ScopeType: "tenant",
			Tenant:    &EffectivePermissionTenant{ID: row.TenantID, Slug: row.TenantSlug, DisplayName: row.TenantDisplayName},
			Source:    "tenant_role_override",
			Effective: active,
			Reason:    reason,
			Effect:    row.Effect,
			CreatedAt: effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
			UpdatedAt: effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
		})
	}
	groups, err := s.queries.ListEffectiveIAMGroupBindingRows(ctx, userID)
	if err != nil {
		return fmt.Errorf("list iam group bindings: %w", err)
	}
	for _, row := range groups {
		if row.ScopeType != IAMGroupScopeTenant || !tenantMatches(tenantFilter, row.ScopeTenantID) {
			continue
		}
		active, reason := effectiveIAMGroupBinding(row, userActive, now)
		report.TenantRoles = append(report.TenantRoles, EffectiveRoleSource{
			RoleCode:        row.RoleCode,
			ScopeType:       "tenant",
			Tenant:          &EffectivePermissionTenant{ID: row.ScopeTenantID, Slug: row.ScopeTenantSlug, DisplayName: row.ScopeTenantDisplayName},
			Source:          "iam_group",
			Effective:       active,
			Reason:          reason,
			GroupPublicID:   row.GroupPublicID.String(),
			GroupName:       row.GroupName,
			BindingPublicID: row.BindingPublicID.String(),
			CreatedAt:       effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
			UpdatedAt:       effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
			ExpiresAt:       effectiveTimePtr(row.ExpiresAt.Time, row.ExpiresAt.Valid),
		})
	}
	return nil
}

func (s *EffectivePermissionService) appendResourcePermissions(ctx context.Context, userID int64, tenantFilter *db.Tenant, userActive bool, now time.Time, report *EffectivePermissionReport) error {
	shares, err := s.queries.ListEffectiveDirectDriveShareRows(ctx, userID)
	if err != nil {
		return fmt.Errorf("list drive shares: %w", err)
	}
	for _, row := range shares {
		if !tenantMatches(tenantFilter, row.TenantID) {
			continue
		}
		active := userActive && row.Status == "active"
		reason := "active"
		if !userActive {
			reason = "user_deactivated"
		} else if row.Status != "active" {
			reason = row.Status
		}
		resourceType := driveScopeType(row.ResourceType)
		report.ResourcePermissions = append(report.ResourcePermissions, EffectiveResourcePermissionSource{
			PermissionID:     row.SharePublicID.String(),
			PermissionKind:   "drive_share",
			ScopeType:        resourceType,
			Tenant:           EffectivePermissionTenant{ID: row.TenantID, Slug: row.TenantSlug, DisplayName: row.TenantDisplayName},
			ResourceType:     resourceType,
			ResourcePublicID: fmt.Sprint(row.ResourcePublicID),
			ResourceName:     row.ResourceName,
			RoleCode:         row.Role,
			Source:           "direct",
			Effective:        active,
			Reason:           reason,
			CreatedAt:        effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
			UpdatedAt:        effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
			RevokedAt:        effectiveTimePtr(row.RevokedAt.Time, row.RevokedAt.Valid),
		})
	}
	grants, err := s.queries.ListEffectiveDirectDataGrantRows(ctx, userID)
	if err != nil {
		return fmt.Errorf("list data grants: %w", err)
	}
	for _, row := range grants {
		if !tenantMatches(tenantFilter, row.TenantID) {
			continue
		}
		active := userActive && !row.RevokedAt.Valid
		reason := "active"
		if !userActive {
			reason = "user_deactivated"
		} else if row.RevokedAt.Valid {
			reason = "revoked"
		}
		report.ResourcePermissions = append(report.ResourcePermissions, EffectiveResourcePermissionSource{
			PermissionID:     fmt.Sprint(row.GrantID),
			PermissionKind:   "data_access_grant",
			ScopeType:        row.ResourceType,
			Tenant:           EffectivePermissionTenant{ID: row.TenantID, Slug: row.TenantSlug, DisplayName: row.TenantDisplayName},
			ResourceType:     row.ResourceType,
			ResourcePublicID: fmt.Sprint(row.ResourcePublicID),
			ResourceName:     fmt.Sprint(row.ResourceName),
			RoleCode:         row.Action,
			Action:           row.Action,
			Source:           "direct",
			Effective:        active,
			Reason:           reason,
			CreatedAt:        effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
			RevokedAt:        effectiveTimePtr(row.RevokedAt.Time, row.RevokedAt.Valid),
		})
	}
	groups, err := s.queries.ListEffectiveIAMGroupBindingRows(ctx, userID)
	if err != nil {
		return fmt.Errorf("list iam group bindings: %w", err)
	}
	for _, row := range groups {
		if row.ScopeType == IAMGroupScopeTenant || !tenantMatches(tenantFilter, row.ScopeTenantID) {
			continue
		}
		active, reason := effectiveIAMGroupBinding(row, userActive, now)
		report.ResourcePermissions = append(report.ResourcePermissions, EffectiveResourcePermissionSource{
			PermissionID:     row.BindingPublicID.String(),
			PermissionKind:   "iam_group_binding",
			ScopeType:        row.ScopeType,
			Tenant:           EffectivePermissionTenant{ID: row.ScopeTenantID, Slug: row.ScopeTenantSlug, DisplayName: row.ScopeTenantDisplayName},
			ResourceType:     row.ScopeType,
			ResourcePublicID: fmt.Sprint(row.ScopeResourcePublicID),
			ResourceName:     fmt.Sprint(row.ScopeResourceName),
			RoleCode:         row.RoleCode,
			Action:           row.RoleCode,
			Source:           "iam_group",
			Effective:        active,
			Reason:           reason,
			GroupPublicID:    row.GroupPublicID.String(),
			GroupName:        row.GroupName,
			BindingPublicID:  row.BindingPublicID.String(),
			CreatedAt:        effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
			UpdatedAt:        effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
			RevokedAt:        effectiveTimePtr(row.RevokedAt.Time, row.RevokedAt.Valid),
			ExpiresAt:        effectiveTimePtr(row.ExpiresAt.Time, row.ExpiresAt.Valid),
			SyncedAt:         effectiveTimePtr(row.SyncedAt.Time, row.SyncedAt.Valid),
		})
	}
	for i := range report.ResourcePermissions {
		tuple := sourceTuple(report.User.PublicID, report.ResourcePermissions[i])
		if tuple != nil {
			report.ResourcePermissions[i].OpenFGAUser = tuple.User
			report.ResourcePermissions[i].OpenFGARelation = tuple.Relation
			report.ResourcePermissions[i].OpenFGAObject = tuple.Object
		}
	}
	return nil
}

func (s *EffectivePermissionService) appendDirectGrantTenantRoles(ctx context.Context, tenantID int64, includeInactive bool, report *DirectGrantReport) error {
	rows, err := s.queries.ListDirectGrantTenantRoleReportRows(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("list direct tenant role grants: %w", err)
	}
	for _, row := range rows {
		userActive := !row.DeactivatedAt.Valid
		active := userActive && row.Active
		if !includeInactive && !active {
			continue
		}
		report.Items = append(report.Items, DirectGrantReportItem{
			GrantKind:     "tenant_role",
			UserPublicID:  row.UserPublicID.String(),
			Email:         row.Email,
			DisplayName:   row.DisplayName,
			Deactivated:   !userActive,
			RoleCode:      row.RoleCode,
			Source:        row.Source,
			Status:        directGrantBoolStatus(row.Active),
			Effective:     active,
			Reason:        tenantRoleReason(userActive, true, row.Active),
			CreatedAt:     effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
			UpdatedAt:     effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
			sortCreatedAt: directGrantSortTime(row.CreatedAt),
		})
	}
	return nil
}

func (s *EffectivePermissionService) appendDirectGrantTenantRoleOverrides(ctx context.Context, tenantID int64, includeInactive bool, report *DirectGrantReport) error {
	rows, err := s.queries.ListDirectGrantTenantRoleOverrideReportRows(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("list direct tenant role overrides: %w", err)
	}
	for _, row := range rows {
		userActive := !row.DeactivatedAt.Valid
		active := userActive && row.Effect == "allow"
		if !includeInactive && !active {
			continue
		}
		reason := "override_allow"
		if !userActive {
			reason = "user_deactivated"
		} else if row.Effect == "deny" {
			reason = "override_deny"
		}
		report.Items = append(report.Items, DirectGrantReportItem{
			GrantKind:     "tenant_role_override",
			UserPublicID:  row.UserPublicID.String(),
			Email:         row.Email,
			DisplayName:   row.DisplayName,
			Deactivated:   !userActive,
			RoleCode:      row.RoleCode,
			Source:        "tenant_role_override",
			Status:        row.Effect,
			Effective:     active,
			Reason:        reason,
			CreatedAt:     effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
			UpdatedAt:     effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
			sortCreatedAt: directGrantSortTime(row.CreatedAt),
		})
	}
	return nil
}

func (s *EffectivePermissionService) appendDirectGrantDriveShares(ctx context.Context, tenantID int64, includeInactive bool, report *DirectGrantReport) error {
	rows, err := s.queries.ListDirectGrantDriveShareReportRows(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("list direct drive shares: %w", err)
	}
	for _, row := range rows {
		userActive := !row.DeactivatedAt.Valid
		active := userActive && row.Status == "active"
		if !includeInactive && !active {
			continue
		}
		reason := "active"
		if !userActive {
			reason = "user_deactivated"
		} else if row.Status != "active" {
			reason = row.Status
		}
		resourceType := driveScopeType(row.ResourceType)
		resourcePublicID := fmt.Sprint(row.ResourcePublicID)
		report.Items = append(report.Items, DirectGrantReportItem{
			GrantKind:          "drive_share",
			PermissionID:       row.SharePublicID.String(),
			UserPublicID:       row.UserPublicID.String(),
			Email:              row.Email,
			DisplayName:        row.DisplayName,
			Deactivated:        !userActive,
			RoleCode:           row.Role,
			Source:             "direct",
			Status:             row.Status,
			Effective:          active,
			Reason:             reason,
			ResourceType:       resourceType,
			ResourcePublicID:   resourcePublicID,
			ResourceName:       row.ResourceName,
			CreatedAt:          effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
			UpdatedAt:          effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
			RevokedAt:          effectiveTimePtr(row.RevokedAt.Time, row.RevokedAt.Valid),
			sortCreatedAt:      directGrantSortTime(row.CreatedAt),
			sortResourceName:   row.ResourceName,
			sortResourcePublic: resourcePublicID,
		})
	}
	return nil
}

func (s *EffectivePermissionService) appendDirectGrantDataAccessGrants(ctx context.Context, tenantID int64, includeInactive bool, report *DirectGrantReport) error {
	rows, err := s.queries.ListDirectGrantDataAccessReportRows(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("list direct data access grants: %w", err)
	}
	for _, row := range rows {
		userActive := !row.DeactivatedAt.Valid
		active := userActive && !row.RevokedAt.Valid
		if !includeInactive && !active {
			continue
		}
		reason := "active"
		if !userActive {
			reason = "user_deactivated"
		} else if row.RevokedAt.Valid {
			reason = "revoked"
		}
		resourcePublicID := fmt.Sprint(row.ResourcePublicID)
		resourceName := fmt.Sprint(row.ResourceName)
		report.Items = append(report.Items, DirectGrantReportItem{
			GrantKind:          "data_access_grant",
			PermissionID:       fmt.Sprint(row.GrantID),
			UserPublicID:       row.UserPublicID.String(),
			Email:              row.Email,
			DisplayName:        row.DisplayName,
			Deactivated:        !userActive,
			RoleCode:           row.Action,
			Action:             row.Action,
			Source:             "direct",
			Status:             directGrantRevokedStatus(row.RevokedAt.Valid),
			Effective:          active,
			Reason:             reason,
			ResourceType:       row.ResourceType,
			ResourcePublicID:   resourcePublicID,
			ResourceName:       resourceName,
			CreatedAt:          effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
			RevokedAt:          effectiveTimePtr(row.RevokedAt.Time, row.RevokedAt.Valid),
			sortCreatedAt:      directGrantSortTime(row.CreatedAt),
			sortResourceName:   resourceName,
			sortResourcePublic: resourcePublicID,
		})
	}
	return nil
}

func (s *EffectivePermissionService) check(ctx context.Context, user EffectivePermissionUser, tenantFilter *db.Tenant, input EffectivePermissionCheckInput, sources []EffectiveResourcePermissionSource) (EffectivePermissionCheck, error) {
	normalized, tenant, object, err := s.normalizeCheck(ctx, tenantFilter, input)
	if err != nil {
		return EffectivePermissionCheck{}, err
	}
	tuple := OpenFGATuple{User: openFGAUser(user.PublicID), Relation: normalized.Action, Object: object}
	check := EffectivePermissionCheck{
		Requested:        true,
		Decision:         "denied",
		Reason:           "openfga_denied",
		Tenant:           &EffectivePermissionTenant{ID: tenant.ID, Slug: tenant.Slug, DisplayName: tenant.DisplayName},
		ResourceType:     normalized.ResourceType,
		ResourcePublicID: normalized.ResourcePublicID,
		Action:           normalized.Action,
		Tuple:            &tuple,
		MatchedSources:   matchingSources(normalized, sources),
	}
	if s.openFGA == nil {
		check.Decision = "unavailable"
		check.Reason = "openfga_not_configured"
		return check, nil
	}
	allowed, err := s.openFGA.Check(ctx, tuple, map[string]any{"current_time": time.Now().UTC()})
	if err != nil {
		check.Decision = "unavailable"
		check.Reason = "openfga_error"
		check.OpenFGAError = err.Error()
		return check, nil
	}
	check.Allowed = allowed
	if allowed {
		check.Decision = "allowed"
		check.Reason = "openfga_allowed"
	}
	return check, nil
}

func (s *EffectivePermissionService) normalizeCheck(ctx context.Context, tenantFilter *db.Tenant, input EffectivePermissionCheckInput) (EffectivePermissionCheckInput, db.Tenant, string, error) {
	input.TenantSlug = strings.ToLower(strings.TrimSpace(input.TenantSlug))
	input.ResourceType = strings.ToLower(strings.TrimSpace(input.ResourceType))
	input.ResourcePublicID = strings.TrimSpace(input.ResourcePublicID)
	input.Action = strings.ToLower(strings.TrimSpace(input.Action))
	var tenant db.Tenant
	var err error
	if tenantFilter != nil {
		tenant = *tenantFilter
	} else {
		if input.TenantSlug == "" {
			return EffectivePermissionCheckInput{}, db.Tenant{}, "", fmt.Errorf("%w: checkTenantSlug is required", ErrEffectivePermissionInvalidInput)
		}
		tenant, err = s.queries.GetTenantBySlug(ctx, input.TenantSlug)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return EffectivePermissionCheckInput{}, db.Tenant{}, "", ErrEffectivePermissionNotFound
			}
			return EffectivePermissionCheckInput{}, db.Tenant{}, "", fmt.Errorf("load check tenant: %w", err)
		}
	}
	object := ""
	switch input.ResourceType {
	case IAMGroupScopeDriveWorkspace:
		if input.ResourcePublicID == "" || !validDriveCheckAction(input.Action) {
			return EffectivePermissionCheckInput{}, db.Tenant{}, "", ErrEffectivePermissionInvalidInput
		}
		object = openFGAWorkspace(input.ResourcePublicID)
	case IAMGroupScopeDriveFolder:
		if input.ResourcePublicID == "" || !validDriveCheckAction(input.Action) {
			return EffectivePermissionCheckInput{}, db.Tenant{}, "", ErrEffectivePermissionInvalidInput
		}
		object = openFGAFolder(input.ResourcePublicID)
	case IAMGroupScopeDriveFile:
		if input.ResourcePublicID == "" || !validDriveCheckAction(input.Action) {
			return EffectivePermissionCheckInput{}, db.Tenant{}, "", ErrEffectivePermissionInvalidInput
		}
		object = openFGAFile(input.ResourcePublicID)
	case DataResourceDataset, DataResourceWorkTable, DataResourceDataPipeline:
		if input.ResourcePublicID == "" || !validDataCheckAction(input.ResourceType, input.Action) {
			return EffectivePermissionCheckInput{}, db.Tenant{}, "", ErrEffectivePermissionInvalidInput
		}
		object = openFGADataResource(input.ResourceType, input.ResourcePublicID)
	case DataResourceScope:
		if input.ResourcePublicID != "" || !validDataCheckAction(input.ResourceType, input.Action) {
			return EffectivePermissionCheckInput{}, db.Tenant{}, "", ErrEffectivePermissionInvalidInput
		}
		scope, err := s.queries.GetTenantDataAccessScope(ctx, tenant.ID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return EffectivePermissionCheckInput{}, db.Tenant{}, "", ErrEffectivePermissionNotFound
			}
			return EffectivePermissionCheckInput{}, db.Tenant{}, "", fmt.Errorf("load tenant data access scope: %w", err)
		}
		input.ResourcePublicID = scope.PublicID.String()
		object = openFGADataScope(scope.PublicID.String())
	default:
		return EffectivePermissionCheckInput{}, db.Tenant{}, "", ErrEffectivePermissionInvalidInput
	}
	return input, tenant, object, nil
}

func effectiveIAMGroupBinding(row db.ListEffectiveIAMGroupBindingRowsRow, userActive bool, now time.Time) (bool, string) {
	switch {
	case !userActive:
		return false, "user_deactivated"
	case row.MemberDeletedAt.Valid:
		return false, "member_removed"
	case row.MemberExpiresAt.Valid && !row.MemberExpiresAt.Time.After(now):
		return false, "membership_expired"
	case row.GroupStatus != IAMGroupStatusActive || row.GroupDeletedAt.Valid:
		return false, "group_inactive"
	case row.Status != IAMGroupBindingStatusActive:
		return false, row.Status
	case row.ExpiresAt.Valid && !row.ExpiresAt.Time.After(now):
		return false, "expired"
	case strings.TrimSpace(row.SyncError) != "":
		return false, "sync_error"
	default:
		return true, "active"
	}
}

func sourceTuple(userPublicID string, source EffectiveResourcePermissionSource) *OpenFGATuple {
	if !source.Effective {
		return nil
	}
	switch source.ResourceType {
	case IAMGroupScopeDriveWorkspace:
		return &OpenFGATuple{User: openFGAUser(userPublicID), Relation: driveRoleToRepresentativeAction(source.RoleCode), Object: openFGAWorkspace(source.ResourcePublicID)}
	case IAMGroupScopeDriveFolder:
		return &OpenFGATuple{User: openFGAUser(userPublicID), Relation: driveRoleToRepresentativeAction(source.RoleCode), Object: openFGAFolder(source.ResourcePublicID)}
	case IAMGroupScopeDriveFile:
		return &OpenFGATuple{User: openFGAUser(userPublicID), Relation: driveRoleToRepresentativeAction(source.RoleCode), Object: openFGAFile(source.ResourcePublicID)}
	case DataResourceDataset, DataResourceWorkTable, DataResourceDataPipeline:
		return &OpenFGATuple{User: openFGAUser(userPublicID), Relation: source.Action, Object: openFGADataResource(source.ResourceType, source.ResourcePublicID)}
	case DataResourceScope:
		if source.ResourcePublicID != "" {
			return &OpenFGATuple{User: openFGAUser(userPublicID), Relation: source.Action, Object: openFGADataScope(source.ResourcePublicID)}
		}
	}
	return nil
}

func matchingSources(input EffectivePermissionCheckInput, sources []EffectiveResourcePermissionSource) []EffectiveResourcePermissionSource {
	out := make([]EffectiveResourcePermissionSource, 0)
	for _, source := range sources {
		if !source.Effective || source.ResourceType != input.ResourceType {
			continue
		}
		if input.ResourceType != DataResourceScope && source.ResourcePublicID != input.ResourcePublicID {
			continue
		}
		switch {
		case strings.HasPrefix(input.ResourceType, "drive_"):
			if driveRoleAllowsAction(source.RoleCode, input.Action) {
				out = append(out, source)
			}
		default:
			if source.Action == input.Action || source.RoleCode == input.Action {
				out = append(out, source)
			}
		}
	}
	return out
}

func driveScopeType(resourceType string) string {
	switch resourceType {
	case "file":
		return IAMGroupScopeDriveFile
	case "folder":
		return IAMGroupScopeDriveFolder
	case "workspace":
		return IAMGroupScopeDriveWorkspace
	default:
		return "drive_" + strings.TrimSpace(resourceType)
	}
}

func driveRoleToRepresentativeAction(role string) string {
	switch role {
	case string(DriveRoleOwner):
		return "can_share"
	case string(DriveRoleEditor):
		return "can_edit"
	default:
		return "can_view"
	}
}

func driveRoleAllowsAction(role, action string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case string(DriveRoleOwner):
		return action == "can_view" || action == "can_download" || action == "can_edit" || action == "can_delete" || action == "can_share"
	case string(DriveRoleEditor):
		return action == "can_view" || action == "can_download" || action == "can_edit"
	case string(DriveRoleViewer):
		return action == "can_view" || action == "can_download"
	default:
		return false
	}
}

func validDriveCheckAction(action string) bool {
	switch action {
	case "can_view", "can_download", "can_edit", "can_delete", "can_share":
		return true
	default:
		return false
	}
}

func validDataCheckAction(resourceType, action string) bool {
	switch resourceType {
	case DataResourceScope:
		return action == DataActionCreateDataset || action == DataActionCreateWorkTable || action == DataActionCreatePipeline
	case DataResourceDataset, DataResourceWorkTable:
		switch action {
		case DataActionView, DataActionPreview, DataActionQuery, DataActionExport, DataActionUpdate, DataActionDelete, DataActionManagePermissions:
			return true
		default:
			return false
		}
	case DataResourceDataPipeline:
		switch action {
		case DataActionView, DataActionPreview, DataActionRun, DataActionUpdate, DataActionDelete, DataActionManagePermissions, DataActionSaveVersion, DataActionPublishVersion, DataActionManageSchedule:
			return true
		default:
			return false
		}
	default:
		return false
	}
}

func normalizeDirectGrantReportFilter(filter DirectGrantReportFilter) DirectGrantReportFilter {
	filter.Kind = strings.ToLower(strings.TrimSpace(filter.Kind))
	if filter.Kind == "" {
		filter.Kind = "all"
	}
	if filter.Kind != "all" &&
		filter.Kind != "tenant_role" &&
		filter.Kind != "tenant_role_override" &&
		filter.Kind != "drive_share" &&
		filter.Kind != "data_access_grant" {
		filter.Kind = "all"
	}
	if filter.Limit <= 0 {
		filter.Limit = 200
	}
	if filter.Limit > 1000 {
		filter.Limit = 1000
	}
	return filter
}

func directGrantKindMatches(filterKind, itemKind string) bool {
	filterKind = strings.ToLower(strings.TrimSpace(filterKind))
	itemKind = strings.ToLower(strings.TrimSpace(itemKind))
	return filterKind == "" || filterKind == "all" || filterKind == itemKind
}

func directGrantBoolStatus(active bool) string {
	if active {
		return "active"
	}
	return "inactive"
}

func directGrantRevokedStatus(revoked bool) string {
	if revoked {
		return "revoked"
	}
	return "active"
}

func directGrantSortTime(value pgtype.Timestamptz) time.Time {
	if value.Valid {
		return value.Time
	}
	return time.Time{}
}

func sortDirectGrantReportItems(items []DirectGrantReportItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].sortCreatedAt.Equal(items[j].sortCreatedAt) {
			return items[i].sortCreatedAt.After(items[j].sortCreatedAt)
		}
		if items[i].GrantKind != items[j].GrantKind {
			return items[i].GrantKind < items[j].GrantKind
		}
		if items[i].Email != items[j].Email {
			return items[i].Email < items[j].Email
		}
		if items[i].RoleCode != items[j].RoleCode {
			return items[i].RoleCode < items[j].RoleCode
		}
		if items[i].ResourceType != items[j].ResourceType {
			return items[i].ResourceType < items[j].ResourceType
		}
		if items[i].sortResourceName != items[j].sortResourceName {
			return items[i].sortResourceName < items[j].sortResourceName
		}
		return items[i].sortResourcePublic < items[j].sortResourcePublic
	})
}

func summarizeDirectGrantReportItems(items []DirectGrantReportItem) DirectGrantReportSummary {
	summary := DirectGrantReportSummary{Total: int32(len(items))}
	for _, item := range items {
		switch item.GrantKind {
		case "tenant_role":
			summary.TenantRoleCount++
		case "tenant_role_override":
			summary.TenantRoleOverrideCount++
		case "drive_share":
			summary.DriveShareCount++
		case "data_access_grant":
			summary.DataAccessGrantCount++
		}
	}
	return summary
}

func tenantMatches(filter *db.Tenant, tenantID int64) bool {
	return filter == nil || filter.ID == tenantID
}

func tenantRoleReason(userActive, tenantActive, membershipActive bool) string {
	switch {
	case !userActive:
		return "user_deactivated"
	case !tenantActive:
		return "tenant_inactive"
	case !membershipActive:
		return "membership_inactive"
	default:
		return "active"
	}
}

func effectiveReason(ok bool, yes, no string) string {
	if ok {
		return yes
	}
	return no
}

func effectiveTimePtr(value time.Time, ok bool) *time.Time {
	if !ok {
		return nil
	}
	return &value
}

func sortEffectiveReport(report *EffectivePermissionReport) {
	sort.Slice(report.PlatformRoles, func(i, j int) bool {
		return report.PlatformRoles[i].RoleCode < report.PlatformRoles[j].RoleCode
	})
	sort.Slice(report.TenantRoles, func(i, j int) bool {
		a, b := report.TenantRoles[i], report.TenantRoles[j]
		if a.Tenant != nil && b.Tenant != nil && a.Tenant.Slug != b.Tenant.Slug {
			return a.Tenant.Slug < b.Tenant.Slug
		}
		if a.RoleCode != b.RoleCode {
			return a.RoleCode < b.RoleCode
		}
		return a.Source < b.Source
	})
	sort.Slice(report.ResourcePermissions, func(i, j int) bool {
		a, b := report.ResourcePermissions[i], report.ResourcePermissions[j]
		if a.Tenant.Slug != b.Tenant.Slug {
			return a.Tenant.Slug < b.Tenant.Slug
		}
		if a.ResourceType != b.ResourceType {
			return a.ResourceType < b.ResourceType
		}
		if a.ResourceName != b.ResourceName {
			return a.ResourceName < b.ResourceName
		}
		if a.RoleCode != b.RoleCode {
			return a.RoleCode < b.RoleCode
		}
		return a.Source < b.Source
	})
}
