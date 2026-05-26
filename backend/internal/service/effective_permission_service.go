package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

var (
	ErrEffectivePermissionInvalidInput = errors.New("invalid effective permission input")
	ErrEffectivePermissionNotFound     = errors.New("effective permission target not found")
)

const (
	AccessReviewDecisionApproved            = "approved"
	AccessReviewDecisionRemediationRequired = "remediation_required"
	AccessReviewDecisionRemediated          = "remediated"
	AccessReviewDecisionDismissed           = "dismissed"

	maxAccessReviewDecisionNoteLength    = 2000
	maxAccessReviewAttestationNoteLength = 4000
)

type EffectivePermissionService struct {
	queries  *db.Queries
	openFGA  OpenFGAClient
	audit    AuditRecorder
	now      func() time.Time
	boundary *IAMAccessBoundaryService
	iamGroup *IAMGroupService
	pool     *pgxpool.Pool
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

type SensitivePermissionReportFilter struct {
	Kind            string
	PrincipalType   string
	IncludeInactive bool
	Limit           int32
}

type SensitivePermissionReport struct {
	Tenant  EffectivePermissionTenant
	Summary SensitivePermissionReportSummary
	Items   []SensitivePermissionReportItem
}

type SensitivePermissionReportSummary struct {
	Total                 int32
	UserPrincipalCount    int32
	GroupPrincipalCount   int32
	TenantRoleCount       int32
	DrivePermissionCount  int32
	DataPermissionCount   int32
	DirectSourceCount     int32
	IAMGroupSourceCount   int32
	OtherGroupSourceCount int32
}

type SensitivePermissionReportItem struct {
	PermissionKind     string
	PermissionID       string
	PrincipalType      string
	PrincipalPublicID  string
	PrincipalName      string
	PrincipalEmail     string
	Source             string
	RoleCode           string
	Action             string
	ResourceType       string
	ResourcePublicID   string
	ResourceName       string
	GroupPublicID      string
	GroupName          string
	BindingPublicID    string
	Status             string
	Effective          bool
	Reason             string
	CreatedAt          *time.Time
	UpdatedAt          *time.Time
	RevokedAt          *time.Time
	ExpiresAt          *time.Time
	Conditions         IAMPolicyConditions
	sortCreatedAt      time.Time
	sortResourceName   string
	sortResourcePublic string
}

type UnusedGroupReportFilter struct {
	Reason        string
	Source        string
	IncludeSystem bool
	StaleDays     int32
	Limit         int32
}

type UnusedGroupReport struct {
	Tenant  EffectivePermissionTenant
	Summary UnusedGroupReportSummary
	Items   []UnusedGroupReportItem
}

type UnusedGroupReportSummary struct {
	Total                    int32
	NoActiveMembersCount     int32
	NoOwnersCount            int32
	NoBindingsCount          int32
	NoEffectiveBindingsCount int32
	SyncErrorCount           int32
	StaleCount               int32
	LocalSourceCount         int32
	SCIMSourceCount          int32
	ProviderClaimSourceCount int32
	SystemSourceCount        int32
}

type UnusedGroupReportItem struct {
	GroupPublicID         string
	Name                  string
	DisplayName           string
	GroupType             string
	Source                string
	Reasons               []string
	ActiveMemberCount     int64
	MemberCount           int64
	ActiveOwnerCount      int64
	OwnerCount            int64
	BindingCount          int64
	EffectiveBindingCount int64
	SyncErrorCount        int64
	ExpiredBindingCount   int64
	LastActivityAt        *time.Time
	CreatedAt             *time.Time
	UpdatedAt             *time.Time
	sortLastActivityAt    time.Time
}

type AccessReviewReportFilter struct {
	Focus         string
	IncludeSystem bool
	StaleDays     int32
	Limit         int32
}

type AccessReviewReport struct {
	Tenant  EffectivePermissionTenant
	Summary AccessReviewReportSummary
	Items   []AccessReviewReportItem
}

type AccessReviewReportSummary struct {
	Total                         int32
	SensitivePermissionItemCount  int32
	UnusedGroupItemCount          int32
	BoundaryViolationItemCount    int32
	ConditionMissingItemCount     int32
	OverbroadGrantItemCount       int32
	BreakGlassUsageItemCount      int32
	HighPriorityCount             int32
	MediumPriorityCount           int32
	UserSubjectCount              int32
	GroupSubjectCount             int32
	DirectSensitivePrincipalCount int32
	ReviewedItemCount             int32
	PendingItemCount              int32
}

type AccessReviewReportItem struct {
	Fingerprint       string
	ReviewKind        string
	Priority          string
	SubjectType       string
	SubjectPublicID   string
	SubjectName       string
	SubjectEmail      string
	Finding           string
	Recommendation    string
	PermissionKind    string
	RoleCode          string
	Action            string
	ResourceType      string
	ResourcePublicID  string
	ResourceName      string
	GroupPublicID     string
	GroupName         string
	BindingPublicID   string
	Reasons           []string
	LastActivityAt    *time.Time
	CreatedAt         *time.Time
	UpdatedAt         *time.Time
	DecisionStatus    string
	DecisionNote      string
	NextReviewAt      *time.Time
	DecidedByUserID   *int64
	DecidedAt         *time.Time
	sortPriority      int
	sortTime          time.Time
	sortSubjectName   string
	sortSubjectPublic string
	source            string
	principalType     string
}

type AccessReviewDecisionInput struct {
	Status       string
	Note         string
	NextReviewAt *time.Time
}

type AccessReviewDecision struct {
	PublicID        string
	TenantID        int64
	Fingerprint     string
	ReviewKind      string
	SubjectType     string
	SubjectPublicID string
	SubjectName     string
	Finding         string
	DecisionStatus  string
	DecisionNote    string
	NextReviewAt    *time.Time
	DecidedByUserID *int64
	DecidedAt       time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type AccessReviewAttestationInput struct {
	Focus         string
	IncludeSystem bool
	StaleDays     int32
	Limit         int32
	Note          string
}

type AccessReviewAttestation struct {
	PublicID            string
	TenantID            int64
	Focus               string
	IncludeSystem       bool
	StaleDays           int32
	Limit               int32
	TotalCount          int32
	ReviewedCount       int32
	PendingCount        int32
	HighPriorityCount   int32
	MediumPriorityCount int32
	Note                string
	SubmittedByUserID   *int64
	SubmittedAt         time.Time
	CreatedAt           time.Time
}

type AccessReviewRemediationInput struct {
	Action              string
	TargetGroupPublicID string
	RevokeOriginal      bool
	Conditions          *IAMPolicyConditions
	DecisionNote        string
}

type AccessReviewPreparedBoundary struct {
	PrincipalType     string
	PrincipalPublicID string
	ScopeType         string
	ResourcePublicID  string
	AllowedActions    []string
}

type AccessReviewRemediationResult struct {
	Fingerprint            string
	ReviewKind             string
	Action                 string
	Status                 string
	Message                string
	RequiredInputs         []string
	SafetyNotes            []string
	CreatedBindingPublicID string
	UpdatedBindingPublicID string
	Decision               *AccessReviewDecision
	NextRoute              string
	PreparedBoundary       *AccessReviewPreparedBoundary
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
	Conditions      IAMPolicyConditions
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
	Conditions       IAMPolicyConditions
	SyncedAt         *time.Time
	OpenFGAUser      string
	OpenFGARelation  string
	OpenFGAObject    string
	InheritancePath  []EffectivePermissionPathStep
}

type EffectivePermissionPathStep struct {
	ResourceType     string
	ResourcePublicID string
	ResourceName     string
	Relation         string
	Reason           string
}

type EffectivePermissionCheckInput struct {
	TenantSlug       string
	ResourceType     string
	ResourcePublicID string
	Action           string
}

type EffectivePermissionCheck struct {
	Requested                bool
	Allowed                  bool
	Decision                 string
	Reason                   string
	Tenant                   *EffectivePermissionTenant
	ResourceType             string
	ResourcePublicID         string
	Action                   string
	Tuple                    *OpenFGATuple
	MatchedSources           []EffectiveResourcePermissionSource
	ExplanationPaths         []EffectivePermissionPathStep
	OpenFGAError             string
	BoundaryDecision         string
	BoundaryPublicID         string
	DeniedBy                 string
	MatchedActionCatalogItem *IAMActionCatalogItem
	ConditionDecisions       []EffectivePermissionConditionDecision
}

type EffectivePermissionConditionDecision struct {
	Condition       string
	Decision        string
	Reason          string
	Source          string
	PermissionID    string
	BindingPublicID string
}

func NewEffectivePermissionService(queries *db.Queries, openFGA OpenFGAClient) *EffectivePermissionService {
	return &EffectivePermissionService{queries: queries, openFGA: openFGA, now: time.Now}
}

func (s *EffectivePermissionService) SetAuditRecorder(audit AuditRecorder) {
	if s == nil {
		return
	}
	s.audit = audit
}

func (s *EffectivePermissionService) SetAccessBoundaryService(boundary *IAMAccessBoundaryService) {
	if s == nil {
		return
	}
	s.boundary = boundary
}

func (s *EffectivePermissionService) SetPool(pool *pgxpool.Pool) {
	if s == nil {
		return
	}
	s.pool = pool
}

func (s *EffectivePermissionService) SetIAMGroupService(iamGroup *IAMGroupService) {
	if s == nil {
		return
	}
	s.iamGroup = iamGroup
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

func (s *EffectivePermissionService) SensitivePermissionReport(ctx context.Context, tenantSlug string, filter SensitivePermissionReportFilter) (SensitivePermissionReport, error) {
	if s == nil || s.queries == nil {
		return SensitivePermissionReport{}, fmt.Errorf("effective permission service is not configured")
	}
	filter = normalizeSensitivePermissionReportFilter(filter)
	tenant, err := s.queries.GetTenantBySlug(ctx, strings.ToLower(strings.TrimSpace(tenantSlug)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SensitivePermissionReport{}, ErrEffectivePermissionNotFound
		}
		return SensitivePermissionReport{}, fmt.Errorf("load tenant: %w", err)
	}
	report := SensitivePermissionReport{
		Tenant: EffectivePermissionTenant{ID: tenant.ID, Slug: tenant.Slug, DisplayName: tenant.DisplayName},
	}
	if sensitiveKindMatches(filter.Kind, "tenant_role") {
		if err := s.appendSensitiveTenantRoles(ctx, tenant.ID, filter, &report); err != nil {
			return SensitivePermissionReport{}, err
		}
	}
	if sensitiveKindMatches(filter.Kind, "drive_permission") {
		if err := s.appendSensitiveDrivePermissions(ctx, tenant.ID, filter, &report); err != nil {
			return SensitivePermissionReport{}, err
		}
	}
	if sensitiveKindMatches(filter.Kind, "data_access_permission") {
		if err := s.appendSensitiveDataAccessPermissions(ctx, tenant.ID, filter, &report); err != nil {
			return SensitivePermissionReport{}, err
		}
	}
	sortSensitivePermissionReportItems(report.Items)
	if int32(len(report.Items)) > filter.Limit {
		report.Items = report.Items[:filter.Limit]
	}
	report.Summary = summarizeSensitivePermissionReportItems(report.Items)
	return report, nil
}

func (s *EffectivePermissionService) UnusedGroupReport(ctx context.Context, tenantSlug string, filter UnusedGroupReportFilter) (UnusedGroupReport, error) {
	if s == nil || s.queries == nil {
		return UnusedGroupReport{}, fmt.Errorf("effective permission service is not configured")
	}
	filter = normalizeUnusedGroupReportFilter(filter)
	tenant, err := s.queries.GetTenantBySlug(ctx, strings.ToLower(strings.TrimSpace(tenantSlug)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UnusedGroupReport{}, ErrEffectivePermissionNotFound
		}
		return UnusedGroupReport{}, fmt.Errorf("load tenant: %w", err)
	}
	rows, err := s.queries.ListUnusedIAMGroupReportRows(ctx, db.ListUnusedIAMGroupReportRowsParams{
		TenantID:      tenant.ID,
		IncludeSystem: filter.IncludeSystem,
		SourceFilter:  filter.Source,
	})
	if err != nil {
		return UnusedGroupReport{}, fmt.Errorf("list unused iam groups: %w", err)
	}
	staleBefore := s.now().AddDate(0, 0, -int(filter.StaleDays))
	report := UnusedGroupReport{
		Tenant: EffectivePermissionTenant{ID: tenant.ID, Slug: tenant.Slug, DisplayName: tenant.DisplayName},
		Items:  make([]UnusedGroupReportItem, 0, len(rows)),
	}
	for _, row := range rows {
		reasons := unusedGroupReasons(row, staleBefore)
		if len(reasons) == 0 || !unusedGroupReasonMatches(filter.Reason, reasons) {
			continue
		}
		item := unusedGroupReportItem(row, reasons)
		report.Items = append(report.Items, item)
	}
	sortUnusedGroupReportItems(report.Items)
	if int32(len(report.Items)) > filter.Limit {
		report.Items = report.Items[:filter.Limit]
	}
	report.Summary = summarizeUnusedGroupReportItems(report.Items)
	return report, nil
}

func (s *EffectivePermissionService) AccessReviewReport(ctx context.Context, tenantSlug string, filter AccessReviewReportFilter) (AccessReviewReport, error) {
	filter = normalizeAccessReviewReportFilter(filter)
	var tenant EffectivePermissionTenant
	items := make([]AccessReviewReportItem, 0, filter.Limit)

	if accessReviewFocusMatches(filter.Focus, "sensitive_permissions") {
		sensitive, err := s.SensitivePermissionReport(ctx, tenantSlug, SensitivePermissionReportFilter{
			Kind:          "all",
			PrincipalType: "all",
			Limit:         1000,
		})
		if err != nil {
			return AccessReviewReport{}, err
		}
		tenant = sensitive.Tenant
		for _, item := range sensitive.Items {
			items = append(items, accessReviewSensitiveItem(item))
		}
	}

	if accessReviewFocusMatches(filter.Focus, "unused_groups") {
		unused, err := s.UnusedGroupReport(ctx, tenantSlug, UnusedGroupReportFilter{
			Reason:        "all",
			Source:        "all",
			IncludeSystem: filter.IncludeSystem,
			StaleDays:     filter.StaleDays,
			Limit:         1000,
		})
		if err != nil {
			return AccessReviewReport{}, err
		}
		tenant = unused.Tenant
		for _, item := range unused.Items {
			items = append(items, accessReviewUnusedGroupItem(item))
		}
	}

	if tenant.ID == 0 {
		row, err := s.queries.GetTenantBySlug(ctx, strings.ToLower(strings.TrimSpace(tenantSlug)))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return AccessReviewReport{}, ErrEffectivePermissionNotFound
			}
			return AccessReviewReport{}, fmt.Errorf("load tenant: %w", err)
		}
		tenant = EffectivePermissionTenant{ID: row.ID, Slug: row.Slug, DisplayName: row.DisplayName}
	}

	if accessReviewFocusMatches(filter.Focus, "condition_missing") || accessReviewFocusMatches(filter.Focus, "overbroad_grants") || accessReviewFocusMatches(filter.Focus, "boundary_violations") {
		sensitive, err := s.SensitivePermissionReport(ctx, tenantSlug, SensitivePermissionReportFilter{
			Kind:            "all",
			PrincipalType:   "all",
			IncludeInactive: false,
			Limit:           1000,
		})
		if err != nil {
			return AccessReviewReport{}, err
		}
		if accessReviewFocusMatches(filter.Focus, "condition_missing") {
			for _, item := range sensitive.Items {
				if review, ok := accessReviewConditionMissingItem(item); ok {
					items = append(items, review)
				}
			}
		}
		if accessReviewFocusMatches(filter.Focus, "overbroad_grants") {
			for _, item := range sensitive.Items {
				if review, ok := accessReviewOverbroadGrantItem(item); ok {
					items = append(items, review)
				}
			}
		}
		if accessReviewFocusMatches(filter.Focus, "boundary_violations") {
			boundaryItems, err := s.accessReviewBoundaryViolationItems(ctx, tenant.ID, sensitive.Items)
			if err != nil {
				return AccessReviewReport{}, err
			}
			items = append(items, boundaryItems...)
		}
	}

	if accessReviewFocusMatches(filter.Focus, "break_glass_usage") {
		breakGlassItems, err := s.accessReviewBreakGlassUsageItems(ctx, tenant.ID, filter)
		if err != nil {
			return AccessReviewReport{}, err
		}
		items = append(items, breakGlassItems...)
	}

	sortAccessReviewReportItems(items)
	if int32(len(items)) > filter.Limit {
		items = items[:filter.Limit]
	}
	for i := range items {
		items[i].Fingerprint = accessReviewFingerprint(items[i])
	}
	if err := s.mergeAccessReviewDecisions(ctx, tenant.ID, items); err != nil {
		return AccessReviewReport{}, err
	}
	return AccessReviewReport{
		Tenant:  tenant,
		Summary: summarizeAccessReviewReportItems(items),
		Items:   items,
	}, nil
}

func (s *EffectivePermissionService) UpsertAccessReviewDecision(ctx context.Context, actorUserID int64, tenantSlug, fingerprint string, filter AccessReviewReportFilter, input AccessReviewDecisionInput, auditCtx AuditContext) (AccessReviewDecision, error) {
	if s == nil || s.queries == nil {
		return AccessReviewDecision{}, fmt.Errorf("effective permission service is not configured")
	}
	fingerprint = strings.ToLower(strings.TrimSpace(fingerprint))
	if fingerprint == "" {
		return AccessReviewDecision{}, ErrEffectivePermissionInvalidInput
	}
	input, err := normalizeAccessReviewDecisionInput(input)
	if err != nil {
		return AccessReviewDecision{}, err
	}
	report, err := s.AccessReviewReport(ctx, tenantSlug, filter)
	if err != nil {
		return AccessReviewDecision{}, err
	}
	var item *AccessReviewReportItem
	for i := range report.Items {
		if report.Items[i].Fingerprint == fingerprint {
			item = &report.Items[i]
			break
		}
	}
	if item == nil {
		return AccessReviewDecision{}, ErrEffectivePermissionNotFound
	}
	snapshot, err := json.Marshal(accessReviewItemSnapshot(*item))
	if err != nil {
		return AccessReviewDecision{}, fmt.Errorf("marshal access review item snapshot: %w", err)
	}
	row, err := s.queries.UpsertIAMAccessReviewDecision(ctx, db.UpsertIAMAccessReviewDecisionParams{
		TenantID:        report.Tenant.ID,
		Fingerprint:     item.Fingerprint,
		ReviewKind:      item.ReviewKind,
		SubjectType:     item.SubjectType,
		SubjectPublicID: item.SubjectPublicID,
		SubjectName:     item.SubjectName,
		Finding:         item.Finding,
		ItemSnapshot:    snapshot,
		DecisionStatus:  input.Status,
		DecisionNote:    input.Note,
		NextReviewAt:    timestamptzFromPtr(input.NextReviewAt),
		DecidedByUserID: pgtype.Int8{Int64: actorUserID, Valid: true},
	})
	if err != nil {
		return AccessReviewDecision{}, fmt.Errorf("upsert access review decision: %w", err)
	}
	decision := accessReviewDecisionFromDB(row)
	if s.audit != nil {
		auditCtx.TenantID = &report.Tenant.ID
		s.audit.RecordBestEffort(ctx, AuditEventInput{
			AuditContext: auditCtx,
			Action:       "iam_access_review_decision.upsert",
			TargetType:   "iam_access_review_item",
			TargetID:     item.Fingerprint,
			Metadata: map[string]any{
				"reviewKind":     item.ReviewKind,
				"decisionStatus": input.Status,
			},
		})
	}
	return decision, nil
}

func (s *EffectivePermissionService) AccessReviewRemediationOptions(ctx context.Context, tenantSlug, fingerprint string, filter AccessReviewReportFilter, auditCtx AuditContext) (AccessReviewRemediationResult, error) {
	item, report, err := s.accessReviewItemByFingerprint(ctx, tenantSlug, fingerprint, filter)
	if err != nil {
		return AccessReviewRemediationResult{}, err
	}
	result := s.accessReviewRemediationForItem(*item, AccessReviewRemediationInput{})
	if result.Fingerprint == "" {
		result.Fingerprint = item.Fingerprint
	}
	result.ReviewKind = item.ReviewKind
	if s.audit != nil {
		auditCtx.TenantID = &report.Tenant.ID
		s.audit.RecordBestEffort(ctx, AuditEventInput{
			AuditContext: auditCtx,
			Action:       "iam_access_review_remediation.prepare",
			TargetType:   "iam_access_review_item",
			TargetID:     item.Fingerprint,
			Metadata: map[string]any{
				"reviewKind": item.ReviewKind,
				"action":     result.Action,
				"status":     result.Status,
			},
		})
	}
	return result, nil
}

func (s *EffectivePermissionService) ApplyAccessReviewRemediation(ctx context.Context, actorUserID int64, tenantSlug, fingerprint string, filter AccessReviewReportFilter, input AccessReviewRemediationInput, auditCtx AuditContext) (AccessReviewRemediationResult, error) {
	input.Action = strings.ToLower(strings.TrimSpace(input.Action))
	item, report, err := s.accessReviewItemByFingerprint(ctx, tenantSlug, fingerprint, filter)
	if err != nil {
		return AccessReviewRemediationResult{}, err
	}
	result := s.accessReviewRemediationForItem(*item, input)
	expectedAction := result.Action
	result.Action = input.Action
	result.Fingerprint = item.Fingerprint
	result.ReviewKind = item.ReviewKind
	if input.Action != "mark_remediated" && input.Action != expectedAction {
		result.Status = "not_supported"
		result.Message = "action_not_supported_for_finding"
		s.recordAccessReviewRemediationApply(ctx, auditCtx, report.Tenant.ID, *item, result)
		return result, nil
	}
	if input.Action != "mark_remediated" && (result.Status == "not_supported" || result.Status == "requires_input") {
		s.recordAccessReviewRemediationApply(ctx, auditCtx, report.Tenant.ID, *item, result)
		return result, nil
	}
	switch input.Action {
	case "add_required_condition":
		result, err = s.applyAccessReviewStepUpCondition(ctx, *item)
	case "create_group_binding":
		result, err = s.applyAccessReviewGroupBinding(ctx, actorUserID, report.Tenant.ID, *item, input, auditCtx)
	case "prepare_boundary_update":
		result = accessReviewBoundaryPreparation(*item)
	case "archive_group":
		result, err = s.applyAccessReviewArchiveGroup(ctx, actorUserID, *item, auditCtx)
	case "mark_remediated":
		var decision AccessReviewDecision
		decision, err = s.UpsertAccessReviewDecision(ctx, actorUserID, tenantSlug, fingerprint, filter, AccessReviewDecisionInput{
			Status: AccessReviewDecisionRemediated,
			Note:   input.DecisionNote,
		}, auditCtx)
		result.Decision = &decision
		result.Status = "applied"
		result.Message = "decision_marked_remediated"
	default:
		result.Status = "not_supported"
		result.Message = "unsupported_remediation_action"
	}
	if err != nil {
		return AccessReviewRemediationResult{}, err
	}
	result.Action = input.Action
	result.Fingerprint = item.Fingerprint
	result.ReviewKind = item.ReviewKind
	s.recordAccessReviewRemediationApply(ctx, auditCtx, report.Tenant.ID, *item, result)
	return result, nil
}

func (s *EffectivePermissionService) accessReviewItemByFingerprint(ctx context.Context, tenantSlug, fingerprint string, filter AccessReviewReportFilter) (*AccessReviewReportItem, AccessReviewReport, error) {
	if s == nil || s.queries == nil {
		return nil, AccessReviewReport{}, fmt.Errorf("effective permission service is not configured")
	}
	fingerprint = strings.ToLower(strings.TrimSpace(fingerprint))
	if fingerprint == "" {
		return nil, AccessReviewReport{}, ErrEffectivePermissionInvalidInput
	}
	report, err := s.AccessReviewReport(ctx, tenantSlug, filter)
	if err != nil {
		return nil, AccessReviewReport{}, err
	}
	for i := range report.Items {
		if report.Items[i].Fingerprint == fingerprint {
			return &report.Items[i], report, nil
		}
	}
	return nil, AccessReviewReport{}, ErrEffectivePermissionNotFound
}

func (s *EffectivePermissionService) accessReviewRemediationForItem(item AccessReviewReportItem, input AccessReviewRemediationInput) AccessReviewRemediationResult {
	switch item.ReviewKind {
	case "condition_missing":
		if item.source == "iam_group" && item.BindingPublicID != "" {
			return AccessReviewRemediationResult{Fingerprint: item.Fingerprint, ReviewKind: item.ReviewKind, Action: "add_required_condition", Status: "available", Message: "step_up_condition_can_be_added", SafetyNotes: []string{"preserves_existing_conditions"}}
		}
		return AccessReviewRemediationResult{Fingerprint: item.Fingerprint, ReviewKind: item.ReviewKind, Action: "create_group_binding", Status: "not_supported", Message: "direct_grant_condition_remediation_not_supported", SafetyNotes: []string{"move_permission_to_iam_group_binding"}}
	case "overbroad_grant":
		if item.principalType != "user" || item.source != "direct" {
			return AccessReviewRemediationResult{Fingerprint: item.Fingerprint, ReviewKind: item.ReviewKind, Action: "create_group_binding", Status: "not_supported", Message: "only_direct_user_grants_can_be_copied_to_group"}
		}
		if strings.TrimSpace(input.TargetGroupPublicID) == "" {
			return AccessReviewRemediationResult{Fingerprint: item.Fingerprint, ReviewKind: item.ReviewKind, Action: "create_group_binding", Status: "requires_input", Message: "target_group_required", RequiredInputs: []string{"targetGroupPublicId"}, SafetyNotes: []string{"does_not_add_user_to_group", "does_not_revoke_original_grant"}}
		}
		return AccessReviewRemediationResult{Fingerprint: item.Fingerprint, ReviewKind: item.ReviewKind, Action: "create_group_binding", Status: "available", Message: "group_binding_can_be_created", SafetyNotes: []string{"does_not_add_user_to_group", "does_not_revoke_original_grant"}}
	case "boundary_violation":
		return accessReviewBoundaryPreparation(item)
	case "unused_group":
		if item.source == IAMGroupSourceLocal {
			return AccessReviewRemediationResult{Fingerprint: item.Fingerprint, ReviewKind: item.ReviewKind, Action: "archive_group", Status: "available", Message: "local_group_can_be_archived"}
		}
		return AccessReviewRemediationResult{Fingerprint: item.Fingerprint, ReviewKind: item.ReviewKind, Action: "archive_group", Status: "not_supported", Message: "managed_or_system_group_archive_not_supported", SafetyNotes: []string{"record_decision_instead"}}
	case "break_glass_usage":
		return AccessReviewRemediationResult{Fingerprint: item.Fingerprint, ReviewKind: item.ReviewKind, Action: "mark_remediated", Status: "not_supported", Message: "automatic_remediation_not_supported", SafetyNotes: []string{"save_access_review_decision_after_manual_follow_up"}}
	default:
		return AccessReviewRemediationResult{Fingerprint: item.Fingerprint, ReviewKind: item.ReviewKind, Action: "mark_remediated", Status: "available", Message: "decision_can_be_marked_remediated"}
	}
}

func (s *EffectivePermissionService) applyAccessReviewStepUpCondition(ctx context.Context, item AccessReviewReportItem) (AccessReviewRemediationResult, error) {
	if item.ReviewKind != "condition_missing" || item.source != "iam_group" || item.BindingPublicID == "" {
		return AccessReviewRemediationResult{Status: "not_supported", Message: "step_up_condition_only_supported_for_iam_group_bindings"}, nil
	}
	bindingID, err := uuid.Parse(item.BindingPublicID)
	if err != nil {
		return AccessReviewRemediationResult{}, ErrEffectivePermissionNotFound
	}
	row, err := s.queries.GetIAMGroupBindingByPublicID(ctx, bindingID)
	if errors.Is(err, pgx.ErrNoRows) || row.ScopeTenantID == 0 {
		return AccessReviewRemediationResult{}, ErrEffectivePermissionNotFound
	}
	if err != nil {
		return AccessReviewRemediationResult{}, fmt.Errorf("load iam group binding: %w", err)
	}
	conditions := iamPolicyConditionsFromDB(row.ConditionsJson, timePtrFromTimestamptz(row.ExpiresAt))
	conditions.RequiresStepUp = true
	normalized, err := normalizeIAMPolicyConditions(timePtrFromTimestamptz(row.ExpiresAt), &conditions)
	if err != nil {
		return AccessReviewRemediationResult{}, ErrEffectivePermissionInvalidInput
	}
	updated, err := s.queries.UpdateIAMGroupBindingConditionsByPublicID(ctx, db.UpdateIAMGroupBindingConditionsByPublicIDParams{
		PublicID:       bindingID,
		ConditionsJson: iamPolicyConditionsJSON(normalized),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return AccessReviewRemediationResult{}, ErrEffectivePermissionNotFound
	}
	if err != nil {
		return AccessReviewRemediationResult{}, fmt.Errorf("update iam group binding conditions: %w", err)
	}
	return AccessReviewRemediationResult{Status: "applied", Message: "step_up_condition_added", UpdatedBindingPublicID: updated.PublicID.String(), SafetyNotes: []string{"preserved_existing_conditions"}}, nil
}

func (s *EffectivePermissionService) applyAccessReviewGroupBinding(ctx context.Context, actorUserID, tenantID int64, item AccessReviewReportItem, input AccessReviewRemediationInput, auditCtx AuditContext) (AccessReviewRemediationResult, error) {
	if input.RevokeOriginal {
		return AccessReviewRemediationResult{Status: "not_supported", Message: "revoke_original_not_supported", SafetyNotes: []string{"original_grant_was_not_revoked"}}, nil
	}
	if s.iamGroup == nil {
		return AccessReviewRemediationResult{}, fmt.Errorf("iam group service is not configured")
	}
	targetGroupPublicID := strings.TrimSpace(input.TargetGroupPublicID)
	if targetGroupPublicID == "" {
		return AccessReviewRemediationResult{Status: "requires_input", Message: "target_group_required", RequiredInputs: []string{"targetGroupPublicId"}}, nil
	}
	conditions := input.Conditions
	switch item.PermissionKind {
	case "tenant_role":
		binding, err := s.iamGroup.CreateTenantRoleBinding(ctx, actorUserID, targetGroupPublicID, tenantID, IAMGroupBindingInput{RoleCode: item.RoleCode, Conditions: conditions}, auditCtx)
		if err != nil {
			return AccessReviewRemediationResult{}, err
		}
		return AccessReviewRemediationResult{Status: "applied", Message: "group_binding_created", CreatedBindingPublicID: binding.PublicID, SafetyNotes: []string{"user_membership_not_changed", "original_grant_not_revoked"}}, nil
	case "drive_permission":
		binding, err := s.iamGroup.CreateDriveBinding(ctx, actorUserID, targetGroupPublicID, tenantID, IAMGroupDriveBindingInput{ScopeType: item.ResourceType, ResourcePublicID: item.ResourcePublicID, RoleCode: item.RoleCode, Conditions: conditions}, auditCtx)
		if err != nil {
			return AccessReviewRemediationResult{}, err
		}
		return AccessReviewRemediationResult{Status: "applied", Message: "group_binding_created", CreatedBindingPublicID: binding.PublicID, SafetyNotes: []string{"user_membership_not_changed", "original_grant_not_revoked"}}, nil
	case "data_access_permission":
		roleCode := item.Action
		if roleCode == "" {
			roleCode = item.RoleCode
		}
		resourcePublicID := item.ResourcePublicID
		if item.ResourceType == IAMGroupScopeDataScope {
			resourcePublicID = ""
		}
		binding, err := s.iamGroup.CreateDataAccessBinding(ctx, actorUserID, targetGroupPublicID, tenantID, IAMGroupDataAccessBindingInput{ScopeType: item.ResourceType, ResourcePublicID: resourcePublicID, RoleCode: roleCode, Conditions: conditions}, auditCtx)
		if err != nil {
			return AccessReviewRemediationResult{}, err
		}
		return AccessReviewRemediationResult{Status: "applied", Message: "group_binding_created", CreatedBindingPublicID: binding.PublicID, SafetyNotes: []string{"user_membership_not_changed", "original_grant_not_revoked"}}, nil
	default:
		return AccessReviewRemediationResult{Status: "not_supported", Message: "permission_kind_not_supported"}, nil
	}
}

func accessReviewBoundaryPreparation(item AccessReviewReportItem) AccessReviewRemediationResult {
	action := item.Action
	if action == "" {
		action = item.RoleCode
	}
	if strings.HasPrefix(item.ResourceType, "drive_") {
		action = driveRoleToRepresentativeAction(item.RoleCode)
	}
	return AccessReviewRemediationResult{
		Fingerprint: item.Fingerprint,
		ReviewKind:  item.ReviewKind,
		Action:      "prepare_boundary_update",
		Status:      "available",
		Message:     "boundary_update_prepared",
		PreparedBoundary: &AccessReviewPreparedBoundary{
			PrincipalType:     boundaryPrincipalType(item.principalType),
			PrincipalPublicID: item.SubjectPublicID,
			ScopeType:         item.ResourceType,
			ResourcePublicID:  item.ResourcePublicID,
			AllowedActions:    []string{action},
		},
		SafetyNotes: []string{"boundary_not_modified"},
	}
}

func (s *EffectivePermissionService) applyAccessReviewArchiveGroup(ctx context.Context, actorUserID int64, item AccessReviewReportItem, auditCtx AuditContext) (AccessReviewRemediationResult, error) {
	if item.ReviewKind != "unused_group" || item.source != IAMGroupSourceLocal {
		return AccessReviewRemediationResult{Status: "not_supported", Message: "only_local_unused_groups_can_be_archived"}, nil
	}
	if s.iamGroup == nil {
		return AccessReviewRemediationResult{}, fmt.Errorf("iam group service is not configured")
	}
	if err := s.iamGroup.ArchiveGroup(ctx, actorUserID, item.GroupPublicID, auditCtx); err != nil {
		return AccessReviewRemediationResult{}, err
	}
	return AccessReviewRemediationResult{Status: "applied", Message: "group_archived"}, nil
}

func (s *EffectivePermissionService) recordAccessReviewRemediationApply(ctx context.Context, auditCtx AuditContext, tenantID int64, item AccessReviewReportItem, result AccessReviewRemediationResult) {
	if s == nil || s.audit == nil {
		return
	}
	auditCtx.TenantID = &tenantID
	s.audit.RecordBestEffort(ctx, AuditEventInput{
		AuditContext: auditCtx,
		Action:       "iam_access_review_remediation.apply",
		TargetType:   "iam_access_review_item",
		TargetID:     item.Fingerprint,
		Metadata: map[string]any{
			"reviewKind": item.ReviewKind,
			"action":     result.Action,
			"status":     result.Status,
		},
	})
}

func (s *EffectivePermissionService) SubmitAccessReviewAttestation(ctx context.Context, actorUserID int64, tenantSlug string, input AccessReviewAttestationInput, auditCtx AuditContext) (AccessReviewAttestation, error) {
	if s == nil || s.queries == nil {
		return AccessReviewAttestation{}, fmt.Errorf("effective permission service is not configured")
	}
	filter := normalizeAccessReviewReportFilter(AccessReviewReportFilter{
		Focus:         input.Focus,
		IncludeSystem: input.IncludeSystem,
		StaleDays:     input.StaleDays,
		Limit:         input.Limit,
	})
	note, err := normalizeAccessReviewAttestationNote(input.Note)
	if err != nil {
		return AccessReviewAttestation{}, err
	}
	report, err := s.AccessReviewReport(ctx, tenantSlug, filter)
	if err != nil {
		return AccessReviewAttestation{}, err
	}
	filterSnapshot, err := json.Marshal(accessReviewFilterSnapshot(filter))
	if err != nil {
		return AccessReviewAttestation{}, fmt.Errorf("marshal access review filter snapshot: %w", err)
	}
	row, err := s.queries.CreateIAMAccessReviewAttestation(ctx, db.CreateIAMAccessReviewAttestationParams{
		TenantID:            report.Tenant.ID,
		Focus:               filter.Focus,
		IncludeSystem:       filter.IncludeSystem,
		StaleDays:           filter.StaleDays,
		ItemLimit:           filter.Limit,
		TotalCount:          report.Summary.Total,
		ReviewedCount:       report.Summary.ReviewedItemCount,
		PendingCount:        report.Summary.PendingItemCount,
		HighPriorityCount:   report.Summary.HighPriorityCount,
		MediumPriorityCount: report.Summary.MediumPriorityCount,
		FilterSnapshot:      filterSnapshot,
		Note:                note,
		SubmittedByUserID:   pgtype.Int8{Int64: actorUserID, Valid: true},
	})
	if err != nil {
		return AccessReviewAttestation{}, fmt.Errorf("create access review attestation: %w", err)
	}
	attestation := accessReviewAttestationFromDB(row)
	if s.audit != nil {
		auditCtx.TenantID = &report.Tenant.ID
		s.audit.RecordBestEffort(ctx, AuditEventInput{
			AuditContext: auditCtx,
			Action:       "iam_access_review_attestation.submit",
			TargetType:   "iam_access_review_attestation",
			TargetID:     attestation.PublicID,
			Metadata: map[string]any{
				"totalCount":    report.Summary.Total,
				"reviewedCount": report.Summary.ReviewedItemCount,
				"pendingCount":  report.Summary.PendingItemCount,
			},
		})
	}
	return attestation, nil
}

func (s *EffectivePermissionService) ListAccessReviewAttestations(ctx context.Context, tenantSlug string, limit int32) ([]AccessReviewAttestation, error) {
	if s == nil || s.queries == nil {
		return nil, fmt.Errorf("effective permission service is not configured")
	}
	tenant, err := s.queries.GetTenantBySlug(ctx, strings.ToLower(strings.TrimSpace(tenantSlug)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrEffectivePermissionNotFound
		}
		return nil, fmt.Errorf("load tenant: %w", err)
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.queries.ListIAMAccessReviewAttestationsForTenant(ctx, db.ListIAMAccessReviewAttestationsForTenantParams{
		TenantID:   tenant.ID,
		LimitCount: limit,
	})
	if err != nil {
		return nil, fmt.Errorf("list access review attestations: %w", err)
	}
	items := make([]AccessReviewAttestation, 0, len(rows))
	for _, row := range rows {
		items = append(items, accessReviewAttestationFromDB(row))
	}
	return items, nil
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
			Conditions:      iamPolicyConditionsFromDB(row.ConditionsJson, effectiveTimePtr(row.ExpiresAt.Time, row.ExpiresAt.Valid)),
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
			Conditions:       iamPolicyConditionsFromDB(row.ConditionsJson, effectiveTimePtr(row.ExpiresAt.Time, row.ExpiresAt.Valid)),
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

func (s *EffectivePermissionService) appendSensitiveTenantRoles(ctx context.Context, tenantID int64, filter SensitivePermissionReportFilter, report *SensitivePermissionReport) error {
	if principalTypeMatches(filter.PrincipalType, "user") {
		rows, err := s.queries.ListDirectGrantTenantRoleReportRows(ctx, tenantID)
		if err != nil {
			return fmt.Errorf("list sensitive direct tenant roles: %w", err)
		}
		for _, row := range rows {
			if row.RoleCode != "tenant_admin" {
				continue
			}
			userActive := !row.DeactivatedAt.Valid
			active := userActive && row.Active
			if !filter.IncludeInactive && !active {
				continue
			}
			report.Items = append(report.Items, SensitivePermissionReportItem{
				PermissionKind:    "tenant_role",
				PrincipalType:     "user",
				PrincipalPublicID: row.UserPublicID.String(),
				PrincipalName:     row.DisplayName,
				PrincipalEmail:    row.Email,
				Source:            row.Source,
				RoleCode:          row.RoleCode,
				Status:            directGrantBoolStatus(row.Active),
				Effective:         active,
				Reason:            tenantRoleReason(userActive, true, row.Active),
				CreatedAt:         effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
				UpdatedAt:         effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
				sortCreatedAt:     directGrantSortTime(row.CreatedAt),
			})
		}
	}
	if principalTypeMatches(filter.PrincipalType, "group") {
		rows, err := s.queries.ListSensitiveIAMGroupBindingReportRows(ctx, tenantID)
		if err != nil {
			return fmt.Errorf("list sensitive iam group tenant roles: %w", err)
		}
		for _, row := range rows {
			if row.ScopeType != IAMGroupScopeTenant || row.RoleCode != "tenant_admin" {
				continue
			}
			active, reason := sensitiveIAMGroupBindingActive(row)
			if !filter.IncludeInactive && !active {
				continue
			}
			report.Items = append(report.Items, sensitiveIAMGroupBindingItem(row, "tenant_role", active, reason))
		}
	}
	return nil
}

func (s *EffectivePermissionService) appendSensitiveDrivePermissions(ctx context.Context, tenantID int64, filter SensitivePermissionReportFilter, report *SensitivePermissionReport) error {
	if principalTypeMatches(filter.PrincipalType, "user") {
		rows, err := s.queries.ListDirectGrantDriveShareReportRows(ctx, tenantID)
		if err != nil {
			return fmt.Errorf("list sensitive direct drive shares: %w", err)
		}
		for _, row := range rows {
			if !sensitiveDriveRole(row.Role) {
				continue
			}
			userActive := !row.DeactivatedAt.Valid
			active := userActive && row.Status == "active"
			if !filter.IncludeInactive && !active {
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
			report.Items = append(report.Items, SensitivePermissionReportItem{
				PermissionKind:     "drive_permission",
				PermissionID:       row.SharePublicID.String(),
				PrincipalType:      "user",
				PrincipalPublicID:  row.UserPublicID.String(),
				PrincipalName:      row.DisplayName,
				PrincipalEmail:     row.Email,
				Source:             "direct",
				RoleCode:           row.Role,
				ResourceType:       resourceType,
				ResourcePublicID:   resourcePublicID,
				ResourceName:       row.ResourceName,
				Status:             row.Status,
				Effective:          active,
				Reason:             reason,
				CreatedAt:          effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
				UpdatedAt:          effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
				RevokedAt:          effectiveTimePtr(row.RevokedAt.Time, row.RevokedAt.Valid),
				sortCreatedAt:      directGrantSortTime(row.CreatedAt),
				sortResourceName:   row.ResourceName,
				sortResourcePublic: resourcePublicID,
			})
		}
	}
	if principalTypeMatches(filter.PrincipalType, "group") {
		iamRows, err := s.queries.ListSensitiveIAMGroupBindingReportRows(ctx, tenantID)
		if err != nil {
			return fmt.Errorf("list sensitive iam group drive bindings: %w", err)
		}
		for _, row := range iamRows {
			if !strings.HasPrefix(row.ScopeType, "drive_") || !sensitiveDriveRole(row.RoleCode) {
				continue
			}
			active, reason := sensitiveIAMGroupBindingActive(row)
			if !filter.IncludeInactive && !active {
				continue
			}
			report.Items = append(report.Items, sensitiveIAMGroupBindingItem(row, "drive_permission", active, reason))
		}
	}
	return nil
}

func (s *EffectivePermissionService) appendSensitiveDataAccessPermissions(ctx context.Context, tenantID int64, filter SensitivePermissionReportFilter, report *SensitivePermissionReport) error {
	if principalTypeMatches(filter.PrincipalType, "user") {
		rows, err := s.queries.ListDirectGrantDataAccessReportRows(ctx, tenantID)
		if err != nil {
			return fmt.Errorf("list sensitive direct data access grants: %w", err)
		}
		for _, row := range rows {
			if !sensitiveDataAction(row.ResourceType, row.Action) {
				continue
			}
			userActive := !row.DeactivatedAt.Valid
			active := userActive && !row.RevokedAt.Valid
			if !filter.IncludeInactive && !active {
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
			report.Items = append(report.Items, SensitivePermissionReportItem{
				PermissionKind:     "data_access_permission",
				PermissionID:       fmt.Sprint(row.GrantID),
				PrincipalType:      "user",
				PrincipalPublicID:  row.UserPublicID.String(),
				PrincipalName:      row.DisplayName,
				PrincipalEmail:     row.Email,
				Source:             "direct",
				RoleCode:           row.Action,
				Action:             row.Action,
				ResourceType:       row.ResourceType,
				ResourcePublicID:   resourcePublicID,
				ResourceName:       resourceName,
				Status:             directGrantRevokedStatus(row.RevokedAt.Valid),
				Effective:          active,
				Reason:             reason,
				CreatedAt:          effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
				RevokedAt:          effectiveTimePtr(row.RevokedAt.Time, row.RevokedAt.Valid),
				sortCreatedAt:      directGrantSortTime(row.CreatedAt),
				sortResourceName:   resourceName,
				sortResourcePublic: resourcePublicID,
			})
		}
	}
	if principalTypeMatches(filter.PrincipalType, "group") {
		iamRows, err := s.queries.ListSensitiveIAMGroupBindingReportRows(ctx, tenantID)
		if err != nil {
			return fmt.Errorf("list sensitive iam group data access bindings: %w", err)
		}
		for _, row := range iamRows {
			if !sensitiveDataAction(row.ScopeType, row.RoleCode) {
				continue
			}
			active, reason := sensitiveIAMGroupBindingActive(row)
			if !filter.IncludeInactive && !active {
				continue
			}
			report.Items = append(report.Items, sensitiveIAMGroupBindingItem(row, "data_access_permission", active, reason))
		}
	}
	return nil
}

func (s *EffectivePermissionService) check(ctx context.Context, user EffectivePermissionUser, tenantFilter *db.Tenant, input EffectivePermissionCheckInput, sources []EffectiveResourcePermissionSource) (EffectivePermissionCheck, error) {
	normalized, tenant, object, err := s.normalizeCheck(ctx, tenantFilter, input)
	if err != nil {
		return EffectivePermissionCheck{}, err
	}
	tuple := OpenFGATuple{User: openFGAUser(user.PublicID), Relation: normalized.Action, Object: object}
	matched, paths := s.explainMatchingSources(ctx, tenant, normalized, sources)
	catalogItem, hasCatalogItem := IAMActionCatalogForCheck(normalized.ResourceType, normalized.Action)
	check := EffectivePermissionCheck{
		Requested:        true,
		Decision:         "denied",
		Reason:           "openfga_denied",
		Tenant:           &EffectivePermissionTenant{ID: tenant.ID, Slug: tenant.Slug, DisplayName: tenant.DisplayName},
		ResourceType:     normalized.ResourceType,
		ResourcePublicID: normalized.ResourcePublicID,
		Action:           normalized.Action,
		Tuple:            &tuple,
		MatchedSources:   matched,
		ExplanationPaths: paths,
		BoundaryDecision: IAMAccessBoundaryDecisionNotApplicable,
	}
	if hasCatalogItem {
		check.MatchedActionCatalogItem = &catalogItem
		check.ConditionDecisions = effectivePermissionConditionDecisions(catalogItem, matched)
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
		decision, err := s.evaluateBoundary(ctx, tenant.ID, user.ID, normalized.ResourceType, normalized.ResourcePublicID, normalized.Action)
		if err != nil {
			check.Decision = "unavailable"
			check.Reason = "boundary_error"
			check.OpenFGAError = err.Error()
			check.DeniedBy = "boundary"
			return check, nil
		}
		check.BoundaryDecision = decision.Decision
		check.BoundaryPublicID = decision.BoundaryPublicID
		if !decision.Allowed {
			check.Allowed = false
			check.Decision = "denied"
			check.Reason = "boundary_denied"
			check.DeniedBy = "boundary"
		} else if ok, decisions, err := s.effectiveCheckConditionsPass(ctx, tenant.ID, normalized, matched); err != nil {
			check.Decision = "unavailable"
			check.Reason = "condition_error"
			check.OpenFGAError = err.Error()
			check.DeniedBy = "condition"
			return check, nil
		} else if !ok {
			check.Allowed = false
			check.Decision = "denied"
			check.Reason = "condition_denied"
			check.DeniedBy = "condition"
			check.ConditionDecisions = append(check.ConditionDecisions, decisions...)
		} else if len(decisions) > 0 {
			check.ConditionDecisions = append(check.ConditionDecisions, decisions...)
		}
	} else {
		if user.Deactivated {
			check.DeniedBy = "deactivated_user"
		} else {
			check.DeniedBy = "openfga"
		}
	}
	return check, nil
}

func (s *EffectivePermissionService) effectiveCheckConditionsPass(ctx context.Context, tenantID int64, input EffectivePermissionCheckInput, sources []EffectiveResourcePermissionSource) (bool, []EffectivePermissionConditionDecision, error) {
	if len(sources) == 0 {
		return true, nil, nil
	}
	conditions := make([]IAMPolicyConditions, 0, len(sources))
	conditionSources := make([]EffectiveResourcePermissionSource, 0, len(sources))
	for _, source := range sources {
		if iamPolicyConditionsEmpty(source.Conditions) {
			return true, nil, nil
		}
		conditions = append(conditions, source.Conditions)
		conditionSources = append(conditionSources, source)
	}
	if len(conditions) == 0 {
		return true, nil, nil
	}
	var attrs IAMResourceAttributes
	var err error
	if s != nil && s.pool != nil {
		attrs, err = iamResourceAttributes(ctx, s.pool, tenantID, input.ResourceType, input.ResourcePublicID)
		if err != nil {
			return false, nil, err
		}
	}
	now := time.Now
	if s != nil && s.now != nil {
		now = s.now
	}
	eval := iamConditionContextFromRequest(ctx, now().UTC(), false, "", attrs)
	allowed := false
	decisions := make([]EffectivePermissionConditionDecision, 0)
	for i, condition := range conditions {
		ok, evaluated := evaluateIAMPolicyConditions(condition, eval)
		if ok {
			allowed = true
		}
		decisions = append(decisions, effectivePermissionRuntimeConditionDecisions(conditionSources[i], evaluated)...)
	}
	return allowed, decisions, nil
}

func (s *EffectivePermissionService) evaluateBoundary(ctx context.Context, tenantID, userID int64, resourceType, resourcePublicID, action string) (IAMAccessBoundaryDecision, error) {
	if s == nil || s.boundary == nil {
		return IAMAccessBoundaryDecision{Decision: IAMAccessBoundaryDecisionNotApplicable, Allowed: true, Reason: "boundary_not_configured"}, nil
	}
	return s.boundary.Evaluate(ctx, tenantID, userID, resourceType, resourcePublicID, action)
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

func (s *EffectivePermissionService) explainMatchingSources(ctx context.Context, tenant db.Tenant, input EffectivePermissionCheckInput, sources []EffectiveResourcePermissionSource) ([]EffectiveResourcePermissionSource, []EffectivePermissionPathStep) {
	matched := make([]EffectiveResourcePermissionSource, 0)
	paths := make([]EffectivePermissionPathStep, 0)
	exact := matchingSources(input, sources)
	matched = append(matched, exact...)
	for _, source := range sources {
		if !source.Effective || source.ResourcePublicID == "" {
			continue
		}
		if source.ResourceType == input.ResourceType && source.ResourcePublicID == input.ResourcePublicID {
			continue
		}
		path, ok := s.inheritancePathForSource(ctx, tenant, input, source)
		if !ok {
			continue
		}
		source.InheritancePath = path
		matched = append(matched, source)
		paths = append(paths, path...)
	}
	return matched, paths
}

func (s *EffectivePermissionService) inheritancePathForSource(ctx context.Context, tenant db.Tenant, input EffectivePermissionCheckInput, source EffectiveResourcePermissionSource) ([]EffectivePermissionPathStep, bool) {
	switch input.ResourceType {
	case IAMGroupScopeDriveFile:
		if !driveRoleAllowsAction(source.RoleCode, input.Action) {
			return nil, false
		}
		return s.driveFileInheritancePath(ctx, tenant.ID, input.ResourcePublicID, source)
	case IAMGroupScopeDriveFolder:
		if !driveRoleAllowsAction(source.RoleCode, input.Action) {
			return nil, false
		}
		return s.driveFolderInheritancePath(ctx, tenant.ID, input.ResourcePublicID, source)
	case DataResourceDataset, DataResourceWorkTable, DataResourceDataPipeline:
		if source.ResourceType == DataResourceScope && dataScopeActionAllows(input.ResourceType, source.Action, input.Action) {
			return []EffectivePermissionPathStep{{
				ResourceType:     DataResourceScope,
				ResourcePublicID: source.ResourcePublicID,
				ResourceName:     source.ResourceName,
				Relation:         "scope",
				Reason:           "inherited_from_data_scope",
			}}, true
		}
	}
	return nil, false
}

func (s *EffectivePermissionService) driveFileInheritancePath(ctx context.Context, tenantID int64, filePublicID string, source EffectiveResourcePermissionSource) ([]EffectivePermissionPathStep, bool) {
	parsed, err := uuid.Parse(filePublicID)
	if err != nil {
		return nil, false
	}
	file, err := s.queries.GetDriveFileByPublicIDForTenant(ctx, db.GetDriveFileByPublicIDForTenantParams{PublicID: parsed, TenantID: tenantID})
	if err != nil {
		return nil, false
	}
	if source.ResourceType == IAMGroupScopeDriveWorkspace && file.WorkspaceID.Valid {
		workspace, err := s.queries.GetDriveWorkspaceByIDForTenant(ctx, db.GetDriveWorkspaceByIDForTenantParams{ID: file.WorkspaceID.Int64, TenantID: tenantID})
		if err == nil && workspace.PublicID.String() == source.ResourcePublicID {
			return []EffectivePermissionPathStep{{ResourceType: IAMGroupScopeDriveWorkspace, ResourcePublicID: source.ResourcePublicID, ResourceName: workspace.Name, Relation: "workspace", Reason: "inherited_from_workspace"}}, true
		}
	}
	if source.ResourceType != IAMGroupScopeDriveFolder || !file.DriveFolderID.Valid {
		return nil, false
	}
	return s.driveFolderAncestorPath(ctx, tenantID, file.DriveFolderID.Int64, source.ResourcePublicID)
}

func (s *EffectivePermissionService) driveFolderInheritancePath(ctx context.Context, tenantID int64, folderPublicID string, source EffectiveResourcePermissionSource) ([]EffectivePermissionPathStep, bool) {
	parsed, err := uuid.Parse(folderPublicID)
	if err != nil {
		return nil, false
	}
	folder, err := s.queries.GetDriveFolderByPublicIDForTenant(ctx, db.GetDriveFolderByPublicIDForTenantParams{PublicID: parsed, TenantID: tenantID})
	if err != nil {
		return nil, false
	}
	if source.ResourceType == IAMGroupScopeDriveWorkspace && folder.WorkspaceID.Valid {
		workspace, err := s.queries.GetDriveWorkspaceByIDForTenant(ctx, db.GetDriveWorkspaceByIDForTenantParams{ID: folder.WorkspaceID.Int64, TenantID: tenantID})
		if err == nil && workspace.PublicID.String() == source.ResourcePublicID {
			return []EffectivePermissionPathStep{{ResourceType: IAMGroupScopeDriveWorkspace, ResourcePublicID: source.ResourcePublicID, ResourceName: workspace.Name, Relation: "workspace", Reason: "inherited_from_workspace"}}, true
		}
	}
	if source.ResourceType != IAMGroupScopeDriveFolder || !folder.ParentFolderID.Valid {
		return nil, false
	}
	return s.driveFolderAncestorPath(ctx, tenantID, folder.ParentFolderID.Int64, source.ResourcePublicID)
}

func (s *EffectivePermissionService) driveFolderAncestorPath(ctx context.Context, tenantID, folderID int64, sourceFolderPublicID string) ([]EffectivePermissionPathStep, bool) {
	path := make([]EffectivePermissionPathStep, 0)
	for folderID > 0 {
		folder, err := s.queries.GetDriveFolderByIDForTenant(ctx, db.GetDriveFolderByIDForTenantParams{ID: folderID, TenantID: tenantID})
		if err != nil {
			return nil, false
		}
		step := EffectivePermissionPathStep{ResourceType: IAMGroupScopeDriveFolder, ResourcePublicID: folder.PublicID.String(), ResourceName: folder.Name, Relation: "parent", Reason: "inherited_from_parent"}
		path = append(path, step)
		if folder.PublicID.String() == sourceFolderPublicID {
			return path, true
		}
		if !folder.ParentFolderID.Valid {
			break
		}
		folderID = folder.ParentFolderID.Int64
	}
	return nil, false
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
			if dataActionAllows(source.Action, input.Action) || source.RoleCode == input.Action {
				out = append(out, source)
			}
		}
	}
	return out
}

func effectivePermissionConditionDecisions(item IAMActionCatalogItem, sources []EffectiveResourcePermissionSource) []EffectivePermissionConditionDecision {
	if len(item.RequiredConditions) == 0 {
		return nil
	}
	out := make([]EffectivePermissionConditionDecision, 0, len(item.RequiredConditions)*max(1, len(sources)))
	for _, condition := range item.RequiredConditions {
		if len(sources) == 0 {
			out = append(out, EffectivePermissionConditionDecision{
				Condition: condition,
				Decision:  "not_applicable",
				Reason:    "no_matching_source",
			})
			continue
		}
		for _, source := range sources {
			decision := EffectivePermissionConditionDecision{
				Condition:       condition,
				Decision:        "not_applicable",
				Reason:          "condition_not_evaluated",
				Source:          source.Source,
				PermissionID:    source.PermissionID,
				BindingPublicID: source.BindingPublicID,
			}
			switch condition {
			case IAMActionConditionStepUp:
				if source.Conditions.RequiresStepUp {
					decision.Decision = "allowed"
					decision.Reason = "step_up_required_by_grant"
				} else {
					decision.Decision = "missing"
					decision.Reason = "step_up_required_by_catalog"
				}
			}
			out = append(out, decision)
		}
	}
	return out
}

func effectivePermissionRuntimeConditionDecisions(source EffectiveResourcePermissionSource, evaluated []IAMConditionDecision) []EffectivePermissionConditionDecision {
	out := make([]EffectivePermissionConditionDecision, 0, len(evaluated))
	for _, item := range evaluated {
		out = append(out, EffectivePermissionConditionDecision{
			Condition:       item.Condition,
			Decision:        item.Decision,
			Reason:          item.Reason,
			Source:          source.Source,
			PermissionID:    source.PermissionID,
			BindingPublicID: source.BindingPublicID,
		})
	}
	return out
}

func dataActionAllows(sourceAction, requestedAction string) bool {
	if sourceAction == requestedAction {
		return true
	}
	switch sourceAction {
	case DataActionManagePermissions:
		return requestedAction == DataActionView || requestedAction == DataActionQuery || requestedAction == DataActionExport
	case DataActionQuery:
		return requestedAction == DataActionExport
	default:
		return false
	}
}

func dataScopeActionAllows(resourceType, sourceAction, requestedAction string) bool {
	if sourceAction == DataActionView {
		return requestedAction == DataActionView
	}
	return dataActionAllows(sourceAction, requestedAction)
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

func normalizeSensitivePermissionReportFilter(filter SensitivePermissionReportFilter) SensitivePermissionReportFilter {
	filter.Kind = strings.ToLower(strings.TrimSpace(filter.Kind))
	if filter.Kind == "" {
		filter.Kind = "all"
	}
	if filter.Kind != "all" &&
		filter.Kind != "tenant_role" &&
		filter.Kind != "drive_permission" &&
		filter.Kind != "data_access_permission" {
		filter.Kind = "all"
	}
	filter.PrincipalType = strings.ToLower(strings.TrimSpace(filter.PrincipalType))
	if filter.PrincipalType == "" {
		filter.PrincipalType = "all"
	}
	if filter.PrincipalType != "all" && filter.PrincipalType != "user" && filter.PrincipalType != "group" {
		filter.PrincipalType = "all"
	}
	if filter.Limit <= 0 {
		filter.Limit = 200
	}
	if filter.Limit > 1000 {
		filter.Limit = 1000
	}
	return filter
}

func sensitiveKindMatches(filterKind, itemKind string) bool {
	filterKind = strings.ToLower(strings.TrimSpace(filterKind))
	itemKind = strings.ToLower(strings.TrimSpace(itemKind))
	return filterKind == "" || filterKind == "all" || filterKind == itemKind
}

func principalTypeMatches(filterPrincipalType, itemPrincipalType string) bool {
	filterPrincipalType = strings.ToLower(strings.TrimSpace(filterPrincipalType))
	itemPrincipalType = strings.ToLower(strings.TrimSpace(itemPrincipalType))
	return filterPrincipalType == "" || filterPrincipalType == "all" || filterPrincipalType == itemPrincipalType
}

func sensitiveDriveRole(role string) bool {
	sensitivity := IAMActionCatalogSensitivityForIAMBinding(IAMRolePolicyDrive, IAMGroupScopeDriveFile, strings.ToLower(strings.TrimSpace(role)))
	return sensitivity == IAMActionSensitivitySensitive || sensitivity == IAMActionSensitivityHighRisk
}

func sensitiveDataAction(resourceType, action string) bool {
	resourceType = strings.ToLower(strings.TrimSpace(resourceType))
	action = strings.ToLower(strings.TrimSpace(action))
	if action == "can_manage" {
		action = DataActionManagePermissions
	}
	if sensitivity := IAMActionCatalogSensitivityForDirectGrant(resourceType, action); sensitivity == IAMActionSensitivitySensitive || sensitivity == IAMActionSensitivityHighRisk {
		return true
	}
	sensitivity := IAMActionCatalogSensitivityForIAMBinding(IAMRolePolicyDataAccess, resourceType, action)
	return sensitivity == IAMActionSensitivitySensitive || sensitivity == IAMActionSensitivityHighRisk
}

func sensitiveIAMGroupBindingActive(row db.ListSensitiveIAMGroupBindingReportRowsRow) (bool, string) {
	switch {
	case row.GroupStatus != IAMGroupStatusActive || row.GroupDeletedAt.Valid:
		return false, "group_inactive"
	case row.Status != IAMGroupBindingStatusActive:
		return false, row.Status
	case row.ExpiresAt.Valid && !row.ExpiresAt.Time.After(time.Now()):
		return false, "expired"
	case strings.TrimSpace(row.SyncError) != "":
		return false, "sync_error"
	default:
		return true, "active"
	}
}

func sensitiveIAMGroupBindingItem(row db.ListSensitiveIAMGroupBindingReportRowsRow, permissionKind string, active bool, reason string) SensitivePermissionReportItem {
	resourcePublicID := fmt.Sprint(row.ResourcePublicID)
	resourceName := fmt.Sprint(row.ResourceName)
	item := SensitivePermissionReportItem{
		PermissionKind:     permissionKind,
		PermissionID:       row.BindingPublicID.String(),
		PrincipalType:      "group",
		PrincipalPublicID:  row.GroupPublicID.String(),
		PrincipalName:      row.GroupDisplayName,
		Source:             "iam_group",
		RoleCode:           row.RoleCode,
		Action:             row.RoleCode,
		ResourceType:       row.ScopeType,
		ResourcePublicID:   resourcePublicID,
		ResourceName:       resourceName,
		GroupPublicID:      row.GroupPublicID.String(),
		GroupName:          row.GroupName,
		BindingPublicID:    row.BindingPublicID.String(),
		Status:             row.Status,
		Effective:          active,
		Reason:             reason,
		CreatedAt:          effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
		UpdatedAt:          effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
		RevokedAt:          effectiveTimePtr(row.RevokedAt.Time, row.RevokedAt.Valid),
		ExpiresAt:          effectiveTimePtr(row.ExpiresAt.Time, row.ExpiresAt.Valid),
		Conditions:         iamPolicyConditionsFromDB(row.ConditionsJson, effectiveTimePtr(row.ExpiresAt.Time, row.ExpiresAt.Valid)),
		sortCreatedAt:      directGrantSortTime(row.CreatedAt),
		sortResourceName:   resourceName,
		sortResourcePublic: resourcePublicID,
	}
	if row.ScopeType == IAMGroupScopeTenant {
		item.ResourceType = ""
		item.ResourcePublicID = ""
		item.ResourceName = ""
		item.Action = ""
	}
	return item
}

func sortSensitivePermissionReportItems(items []SensitivePermissionReportItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].sortCreatedAt.Equal(items[j].sortCreatedAt) {
			return items[i].sortCreatedAt.After(items[j].sortCreatedAt)
		}
		if items[i].PermissionKind != items[j].PermissionKind {
			return items[i].PermissionKind < items[j].PermissionKind
		}
		if items[i].PrincipalType != items[j].PrincipalType {
			return items[i].PrincipalType < items[j].PrincipalType
		}
		if items[i].PrincipalName != items[j].PrincipalName {
			return items[i].PrincipalName < items[j].PrincipalName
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

func summarizeSensitivePermissionReportItems(items []SensitivePermissionReportItem) SensitivePermissionReportSummary {
	summary := SensitivePermissionReportSummary{Total: int32(len(items))}
	for _, item := range items {
		switch item.PrincipalType {
		case "user":
			summary.UserPrincipalCount++
		case "group":
			summary.GroupPrincipalCount++
		}
		switch item.PermissionKind {
		case "tenant_role":
			summary.TenantRoleCount++
		case "drive_permission":
			summary.DrivePermissionCount++
		case "data_access_permission":
			summary.DataPermissionCount++
		}
		switch item.Source {
		case "direct", "local", "scim", "zitadel", "system":
			summary.DirectSourceCount++
		case "iam_group":
			summary.IAMGroupSourceCount++
		default:
			summary.OtherGroupSourceCount++
		}
	}
	return summary
}

func normalizeUnusedGroupReportFilter(filter UnusedGroupReportFilter) UnusedGroupReportFilter {
	filter.Reason = strings.ToLower(strings.TrimSpace(filter.Reason))
	if filter.Reason == "" {
		filter.Reason = "all"
	}
	switch filter.Reason {
	case "all", "no_active_members", "no_owners", "no_bindings", "no_effective_bindings", "sync_error", "stale":
	default:
		filter.Reason = "all"
	}
	filter.Source = strings.ToLower(strings.TrimSpace(filter.Source))
	if filter.Source == "" {
		filter.Source = "all"
	}
	switch filter.Source {
	case "all", IAMGroupSourceLocal, IAMGroupSourceSCIM, IAMGroupSourceZitadel, IAMGroupSourceSystem:
	default:
		filter.Source = "all"
	}
	if filter.StaleDays <= 0 {
		filter.StaleDays = 90
	}
	if filter.StaleDays > 3650 {
		filter.StaleDays = 3650
	}
	if filter.Limit <= 0 {
		filter.Limit = 200
	}
	if filter.Limit > 1000 {
		filter.Limit = 1000
	}
	return filter
}

func unusedGroupReasons(row db.ListUnusedIAMGroupReportRowsRow, staleBefore time.Time) []string {
	reasons := make([]string, 0, 6)
	if row.ActiveMemberCount == 0 {
		reasons = append(reasons, "no_active_members")
	}
	if row.ActiveOwnerCount == 0 {
		reasons = append(reasons, "no_owners")
	}
	if row.BindingCount == 0 {
		reasons = append(reasons, "no_bindings")
	}
	if row.BindingCount > 0 && row.EffectiveBindingCount == 0 {
		reasons = append(reasons, "no_effective_bindings")
	}
	if row.SyncErrorCount > 0 {
		reasons = append(reasons, "sync_error")
	}
	if row.LastActivityAt.Valid && row.LastActivityAt.Time.Before(staleBefore) {
		reasons = append(reasons, "stale")
	}
	return reasons
}

func unusedGroupReasonMatches(filterReason string, reasons []string) bool {
	filterReason = strings.ToLower(strings.TrimSpace(filterReason))
	if filterReason == "" || filterReason == "all" {
		return true
	}
	for _, reason := range reasons {
		if reason == filterReason {
			return true
		}
	}
	return false
}

func unusedGroupReportItem(row db.ListUnusedIAMGroupReportRowsRow, reasons []string) UnusedGroupReportItem {
	lastActivityAt := effectiveTimePtr(row.LastActivityAt.Time, row.LastActivityAt.Valid)
	sortTime := time.Time{}
	if lastActivityAt != nil {
		sortTime = *lastActivityAt
	}
	return UnusedGroupReportItem{
		GroupPublicID:         row.GroupPublicID.String(),
		Name:                  row.Name,
		DisplayName:           row.DisplayName,
		GroupType:             row.GroupType,
		Source:                row.Source,
		Reasons:               append([]string(nil), reasons...),
		ActiveMemberCount:     row.ActiveMemberCount,
		MemberCount:           row.MemberCount,
		ActiveOwnerCount:      row.ActiveOwnerCount,
		OwnerCount:            row.OwnerCount,
		BindingCount:          row.BindingCount,
		EffectiveBindingCount: row.EffectiveBindingCount,
		SyncErrorCount:        row.SyncErrorCount,
		ExpiredBindingCount:   row.ExpiredBindingCount,
		LastActivityAt:        lastActivityAt,
		CreatedAt:             effectiveTimePtr(row.CreatedAt.Time, row.CreatedAt.Valid),
		UpdatedAt:             effectiveTimePtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
		sortLastActivityAt:    sortTime,
	}
}

func sortUnusedGroupReportItems(items []UnusedGroupReportItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].sortLastActivityAt.Equal(items[j].sortLastActivityAt) {
			return items[i].sortLastActivityAt.Before(items[j].sortLastActivityAt)
		}
		if items[i].Source != items[j].Source {
			return items[i].Source < items[j].Source
		}
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		return items[i].GroupPublicID < items[j].GroupPublicID
	})
}

func summarizeUnusedGroupReportItems(items []UnusedGroupReportItem) UnusedGroupReportSummary {
	summary := UnusedGroupReportSummary{Total: int32(len(items))}
	for _, item := range items {
		for _, reason := range item.Reasons {
			switch reason {
			case "no_active_members":
				summary.NoActiveMembersCount++
			case "no_owners":
				summary.NoOwnersCount++
			case "no_bindings":
				summary.NoBindingsCount++
			case "no_effective_bindings":
				summary.NoEffectiveBindingsCount++
			case "sync_error":
				summary.SyncErrorCount++
			case "stale":
				summary.StaleCount++
			}
		}
		switch item.Source {
		case IAMGroupSourceLocal:
			summary.LocalSourceCount++
		case IAMGroupSourceSCIM:
			summary.SCIMSourceCount++
		case IAMGroupSourceZitadel:
			summary.ProviderClaimSourceCount++
		case IAMGroupSourceSystem:
			summary.SystemSourceCount++
		}
	}
	return summary
}

func normalizeAccessReviewReportFilter(filter AccessReviewReportFilter) AccessReviewReportFilter {
	filter.Focus = strings.ToLower(strings.TrimSpace(filter.Focus))
	if filter.Focus == "" {
		filter.Focus = "all"
	}
	switch filter.Focus {
	case "all", "sensitive_permissions", "unused_groups", "boundary_violations", "condition_missing", "overbroad_grants", "break_glass_usage":
	default:
		filter.Focus = "all"
	}
	if filter.StaleDays <= 0 {
		filter.StaleDays = 90
	}
	if filter.StaleDays > 3650 {
		filter.StaleDays = 3650
	}
	if filter.Limit <= 0 {
		filter.Limit = 200
	}
	if filter.Limit > 1000 {
		filter.Limit = 1000
	}
	return filter
}

func accessReviewFocusMatches(filterFocus, itemFocus string) bool {
	filterFocus = strings.ToLower(strings.TrimSpace(filterFocus))
	itemFocus = strings.ToLower(strings.TrimSpace(itemFocus))
	return filterFocus == "" || filterFocus == "all" || filterFocus == itemFocus
}

func normalizeAccessReviewDecisionInput(input AccessReviewDecisionInput) (AccessReviewDecisionInput, error) {
	input.Status = strings.ToLower(strings.TrimSpace(input.Status))
	switch input.Status {
	case AccessReviewDecisionApproved, AccessReviewDecisionRemediationRequired, AccessReviewDecisionRemediated, AccessReviewDecisionDismissed:
	default:
		return AccessReviewDecisionInput{}, fmt.Errorf("%w: unsupported access review decision status", ErrEffectivePermissionInvalidInput)
	}
	input.Note = strings.TrimSpace(input.Note)
	if len([]rune(input.Note)) > maxAccessReviewDecisionNoteLength {
		return AccessReviewDecisionInput{}, fmt.Errorf("%w: access review decision note is too long", ErrEffectivePermissionInvalidInput)
	}
	return input, nil
}

func normalizeAccessReviewAttestationNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if len([]rune(note)) > maxAccessReviewAttestationNoteLength {
		return "", fmt.Errorf("%w: access review attestation note is too long", ErrEffectivePermissionInvalidInput)
	}
	return note, nil
}

func (s *EffectivePermissionService) mergeAccessReviewDecisions(ctx context.Context, tenantID int64, items []AccessReviewReportItem) error {
	if len(items) == 0 {
		return nil
	}
	fingerprints := make([]string, 0, len(items))
	for _, item := range items {
		if item.Fingerprint != "" {
			fingerprints = append(fingerprints, item.Fingerprint)
		}
	}
	if len(fingerprints) == 0 {
		return nil
	}
	rows, err := s.queries.ListIAMAccessReviewDecisionsForTenant(ctx, db.ListIAMAccessReviewDecisionsForTenantParams{
		TenantID:     tenantID,
		Fingerprints: fingerprints,
	})
	if err != nil {
		return fmt.Errorf("list access review decisions: %w", err)
	}
	byFingerprint := make(map[string]db.IamAccessReviewDecision, len(rows))
	for _, row := range rows {
		byFingerprint[row.Fingerprint] = row
	}
	for i := range items {
		row, ok := byFingerprint[items[i].Fingerprint]
		if !ok {
			continue
		}
		items[i].DecisionStatus = row.DecisionStatus
		items[i].DecisionNote = row.DecisionNote
		items[i].NextReviewAt = timePtrFromTimestamptz(row.NextReviewAt)
		items[i].DecidedByUserID = int64PtrFromInt8(row.DecidedByUserID)
		items[i].DecidedAt = timePtrFromTimestamptz(row.DecidedAt)
	}
	return nil
}

func accessReviewFingerprint(item AccessReviewReportItem) string {
	reasons := append([]string(nil), item.Reasons...)
	sort.Strings(reasons)
	parts := []string{
		item.ReviewKind,
		item.SubjectType,
		item.SubjectPublicID,
		item.Finding,
		item.PermissionKind,
		item.RoleCode,
		item.Action,
		item.ResourceType,
		item.ResourcePublicID,
		item.GroupPublicID,
		item.BindingPublicID,
		strings.Join(reasons, ","),
	}
	for i, part := range parts {
		parts[i] = strings.ToLower(strings.TrimSpace(part))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

func accessReviewItemSnapshot(item AccessReviewReportItem) map[string]any {
	return map[string]any{
		"fingerprint":      item.Fingerprint,
		"reviewKind":       item.ReviewKind,
		"priority":         item.Priority,
		"subjectType":      item.SubjectType,
		"subjectPublicId":  item.SubjectPublicID,
		"subjectName":      item.SubjectName,
		"subjectEmail":     item.SubjectEmail,
		"finding":          item.Finding,
		"recommendation":   item.Recommendation,
		"permissionKind":   item.PermissionKind,
		"roleCode":         item.RoleCode,
		"action":           item.Action,
		"resourceType":     item.ResourceType,
		"resourcePublicId": item.ResourcePublicID,
		"resourceName":     item.ResourceName,
		"groupPublicId":    item.GroupPublicID,
		"groupName":        item.GroupName,
		"bindingPublicId":  item.BindingPublicID,
		"reasons":          item.Reasons,
	}
}

func accessReviewFilterSnapshot(filter AccessReviewReportFilter) map[string]any {
	return map[string]any{
		"focus":         filter.Focus,
		"includeSystem": filter.IncludeSystem,
		"staleDays":     filter.StaleDays,
		"limit":         filter.Limit,
	}
}

func accessReviewSensitiveItem(item SensitivePermissionReportItem) AccessReviewReportItem {
	recommendation := "review_group_binding_and_membership"
	if item.PrincipalType == "user" {
		recommendation = "review_or_move_direct_grant_to_group"
	}
	sortTime := time.Time{}
	if item.CreatedAt != nil {
		sortTime = *item.CreatedAt
	}
	return AccessReviewReportItem{
		ReviewKind:        "sensitive_permission",
		Priority:          "high",
		SubjectType:       item.PrincipalType,
		SubjectPublicID:   item.PrincipalPublicID,
		SubjectName:       item.PrincipalName,
		SubjectEmail:      item.PrincipalEmail,
		Finding:           "sensitive_permission",
		Recommendation:    recommendation,
		PermissionKind:    item.PermissionKind,
		RoleCode:          item.RoleCode,
		Action:            item.Action,
		ResourceType:      item.ResourceType,
		ResourcePublicID:  item.ResourcePublicID,
		ResourceName:      item.ResourceName,
		GroupPublicID:     item.GroupPublicID,
		GroupName:         item.GroupName,
		BindingPublicID:   item.BindingPublicID,
		Reasons:           []string{"sensitive_permission"},
		LastActivityAt:    item.UpdatedAt,
		CreatedAt:         item.CreatedAt,
		UpdatedAt:         item.UpdatedAt,
		sortPriority:      0,
		sortTime:          sortTime,
		sortSubjectName:   item.PrincipalName,
		sortSubjectPublic: item.PrincipalPublicID,
		source:            item.Source,
		principalType:     item.PrincipalType,
	}
}

func accessReviewUnusedGroupItem(item UnusedGroupReportItem) AccessReviewReportItem {
	priority := "medium"
	sortPriority := 1
	recommendation := "review_group_membership_and_bindings"
	if accessReviewReasonContains(item.Reasons, "sync_error") || accessReviewReasonContains(item.Reasons, "no_effective_bindings") {
		priority = "high"
		sortPriority = 0
		recommendation = "fix_sync_or_revoke_stale_binding"
	} else if accessReviewReasonContains(item.Reasons, "no_bindings") || accessReviewReasonContains(item.Reasons, "no_active_members") {
		recommendation = "archive_or_repopulate_group"
	} else if accessReviewReasonContains(item.Reasons, "no_owners") {
		recommendation = "assign_group_owner"
	}
	sortTime := time.Time{}
	if item.LastActivityAt != nil {
		sortTime = *item.LastActivityAt
	}
	return AccessReviewReportItem{
		ReviewKind:        "unused_group",
		Priority:          priority,
		SubjectType:       "group",
		SubjectPublicID:   item.GroupPublicID,
		SubjectName:       item.DisplayName,
		Finding:           "unused_group",
		Recommendation:    recommendation,
		GroupPublicID:     item.GroupPublicID,
		GroupName:         item.Name,
		Reasons:           append([]string(nil), item.Reasons...),
		LastActivityAt:    item.LastActivityAt,
		CreatedAt:         item.CreatedAt,
		UpdatedAt:         item.UpdatedAt,
		sortPriority:      sortPriority,
		sortTime:          sortTime,
		sortSubjectName:   item.DisplayName,
		sortSubjectPublic: item.GroupPublicID,
		source:            item.Source,
		principalType:     "group",
	}
}

func accessReviewConditionMissingItem(item SensitivePermissionReportItem) (AccessReviewReportItem, bool) {
	catalog, ok := catalogItemForSensitivePermission(item)
	if !ok || len(catalog.RequiredConditions) == 0 {
		return AccessReviewReportItem{}, false
	}
	missing := make([]string, 0, len(catalog.RequiredConditions))
	for _, condition := range catalog.RequiredConditions {
		if condition == IAMActionConditionStepUp && !item.Conditions.RequiresStepUp {
			missing = append(missing, "missing_step_up")
		}
	}
	if len(missing) == 0 {
		return AccessReviewReportItem{}, false
	}
	review := accessReviewSensitiveLikeItem(item, "condition_missing", "missing_required_condition", "add_required_condition_to_grant", missing)
	review.Priority = "high"
	review.sortPriority = 0
	return review, true
}

func accessReviewOverbroadGrantItem(item SensitivePermissionReportItem) (AccessReviewReportItem, bool) {
	reasons := make([]string, 0, 2)
	if item.PrincipalType == "user" && item.RoleCode == "tenant_admin" {
		reasons = append(reasons, "direct_tenant_admin")
	}
	if item.PrincipalType == "user" && highRiskSensitivePermission(item) {
		reasons = append(reasons, "high_risk_direct_grant")
	}
	if (item.RoleCode == string(DriveRoleOwner) || item.Action == DataActionManagePermissions || item.RoleCode == DataActionManagePermissions) &&
		(item.ResourceType == IAMGroupScopeDriveWorkspace || item.ResourceType == DataResourceScope) {
		reasons = append(reasons, "broad_owner_or_manage_scope")
	}
	if len(reasons) == 0 {
		return AccessReviewReportItem{}, false
	}
	review := accessReviewSensitiveLikeItem(item, "overbroad_grant", "overbroad_grant", "narrow_scope_or_move_to_group", reasons)
	review.Priority = "high"
	review.sortPriority = 0
	return review, true
}

func (s *EffectivePermissionService) accessReviewBoundaryViolationItems(ctx context.Context, tenantID int64, sensitive []SensitivePermissionReportItem) ([]AccessReviewReportItem, error) {
	if s == nil || s.boundary == nil {
		return nil, nil
	}
	items := make([]AccessReviewReportItem, 0)
	for _, item := range sensitive {
		resourceType := item.ResourceType
		action := item.Action
		if strings.HasPrefix(resourceType, "drive_") {
			action = driveRoleToRepresentativeAction(item.RoleCode)
		} else if action == "" {
			action = item.RoleCode
		}
		if resourceType == "" || action == "" {
			continue
		}
		decision, err := s.boundary.EvaluatePrincipal(ctx, tenantID, boundaryPrincipalType(item.PrincipalType), item.PrincipalPublicID, resourceType, item.ResourcePublicID, action)
		if err != nil {
			return nil, err
		}
		if decision.Decision != IAMAccessBoundaryDecisionDenied && decision.Decision != IAMAccessBoundaryDecisionNotApplicable {
			continue
		}
		reason := "boundary_denied"
		finding := "grant_outside_active_boundary"
		if decision.Decision == IAMAccessBoundaryDecisionNotApplicable {
			reason = "missing_boundary"
			finding = "sensitive_grant_without_boundary"
		}
		review := accessReviewSensitiveLikeItem(item, "boundary_violation", finding, "narrow_grant_or_update_boundary", []string{reason})
		items = append(items, review)
	}
	return items, nil
}

func (s *EffectivePermissionService) accessReviewBreakGlassUsageItems(ctx context.Context, tenantID int64, filter AccessReviewReportFilter) ([]AccessReviewReportItem, error) {
	events, err := s.queries.ListAuditEventsByTenantID(ctx, db.ListAuditEventsByTenantIDParams{
		TenantID: pgtype.Int8{Int64: tenantID, Valid: true},
		Limit:    1000,
	})
	if err != nil {
		return nil, fmt.Errorf("list break-glass audit events: %w", err)
	}
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	cutoff := now().AddDate(0, 0, -int(filter.StaleDays))
	items := make([]AccessReviewReportItem, 0)
	for _, event := range events {
		if event.OccurredAt.Valid && event.OccurredAt.Time.Before(cutoff) {
			continue
		}
		if !breakGlassUsageAction(event.Action) {
			continue
		}
		subjectPublicID := event.PublicID.String()
		subjectName := event.ActorType
		if event.ActorUserID.Valid {
			subjectName = fmt.Sprintf("user:%d", event.ActorUserID.Int64)
		} else if event.ActorMachineClientID.Valid {
			subjectName = fmt.Sprintf("machine:%d", event.ActorMachineClientID.Int64)
		}
		sortTime := time.Time{}
		if event.OccurredAt.Valid {
			sortTime = event.OccurredAt.Time
		}
		items = append(items, AccessReviewReportItem{
			ReviewKind:        "break_glass_usage",
			Priority:          "high",
			SubjectType:       "user",
			SubjectPublicID:   subjectPublicID,
			SubjectName:       subjectName,
			Finding:           "break_glass_usage",
			Recommendation:    "review_break_glass_session_and_follow_up",
			Action:            event.Action,
			ResourceType:      event.TargetType,
			ResourcePublicID:  event.TargetID,
			ResourceName:      event.TargetID,
			Reasons:           []string{"break_glass_usage"},
			LastActivityAt:    effectiveTimePtr(event.OccurredAt.Time, event.OccurredAt.Valid),
			CreatedAt:         effectiveTimePtr(event.CreatedAt.Time, event.CreatedAt.Valid),
			sortPriority:      0,
			sortTime:          sortTime,
			sortSubjectName:   subjectPublicID,
			sortSubjectPublic: subjectPublicID,
		})
	}
	return items, nil
}

func accessReviewSensitiveLikeItem(item SensitivePermissionReportItem, kind, finding, recommendation string, reasons []string) AccessReviewReportItem {
	review := accessReviewSensitiveItem(item)
	review.ReviewKind = kind
	review.Finding = finding
	review.Recommendation = recommendation
	review.Reasons = append([]string(nil), reasons...)
	return review
}

func catalogItemForSensitivePermission(item SensitivePermissionReportItem) (IAMActionCatalogItem, bool) {
	if item.PermissionKind == "data_access_permission" {
		action := item.Action
		if action == "" {
			action = item.RoleCode
		}
		if item.Source == "direct" || item.Source == "local" || item.Source == "scim" || item.Source == "zitadel" || item.Source == "system" {
			if catalog, ok := IAMActionCatalogForDirectGrant(item.ResourceType, action); ok {
				return catalog, true
			}
		}
		return IAMActionCatalogForIAMBinding(IAMRolePolicyDataAccess, item.ResourceType, action)
	}
	if strings.HasPrefix(item.ResourceType, "drive_") {
		return IAMActionCatalogForIAMBinding(IAMRolePolicyDrive, item.ResourceType, item.RoleCode)
	}
	return IAMActionCatalogItem{}, false
}

func highRiskSensitivePermission(item SensitivePermissionReportItem) bool {
	catalog, ok := catalogItemForSensitivePermission(item)
	return ok && catalog.Sensitivity == IAMActionSensitivityHighRisk
}

func boundaryPrincipalType(principalType string) string {
	if principalType == "group" {
		return IAMAccessBoundaryPrincipalIAMGroup
	}
	return IAMAccessBoundaryPrincipalUser
}

func breakGlassUsageAction(action string) bool {
	if strings.HasSuffix(action, ".denied") {
		return false
	}
	return strings.HasPrefix(action, "drive.admin_content_access.") ||
		action == "support_access.start" ||
		action == "tenant_data_export.download"
}

func sortAccessReviewReportItems(items []AccessReviewReportItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].sortPriority != items[j].sortPriority {
			return items[i].sortPriority < items[j].sortPriority
		}
		if !items[i].sortTime.Equal(items[j].sortTime) {
			return items[i].sortTime.Before(items[j].sortTime)
		}
		if items[i].ReviewKind != items[j].ReviewKind {
			return items[i].ReviewKind < items[j].ReviewKind
		}
		if items[i].sortSubjectName != items[j].sortSubjectName {
			return items[i].sortSubjectName < items[j].sortSubjectName
		}
		return items[i].sortSubjectPublic < items[j].sortSubjectPublic
	})
}

func summarizeAccessReviewReportItems(items []AccessReviewReportItem) AccessReviewReportSummary {
	summary := AccessReviewReportSummary{Total: int32(len(items))}
	for _, item := range items {
		switch item.ReviewKind {
		case "sensitive_permission":
			summary.SensitivePermissionItemCount++
		case "unused_group":
			summary.UnusedGroupItemCount++
		case "boundary_violation":
			summary.BoundaryViolationItemCount++
		case "condition_missing":
			summary.ConditionMissingItemCount++
		case "overbroad_grant":
			summary.OverbroadGrantItemCount++
		case "break_glass_usage":
			summary.BreakGlassUsageItemCount++
		}
		switch item.Priority {
		case "high":
			summary.HighPriorityCount++
		case "medium":
			summary.MediumPriorityCount++
		}
		switch item.SubjectType {
		case "user":
			summary.UserSubjectCount++
		case "group":
			summary.GroupSubjectCount++
		}
		if item.ReviewKind == "sensitive_permission" &&
			item.principalType == "user" &&
			(item.source == "direct" || item.source == "local" || item.source == "scim" || item.source == "zitadel" || item.source == "system") {
			summary.DirectSensitivePrincipalCount++
		}
		if item.DecisionStatus == "" {
			summary.PendingItemCount++
		} else {
			summary.ReviewedItemCount++
		}
	}
	return summary
}

func accessReviewDecisionFromDB(row db.IamAccessReviewDecision) AccessReviewDecision {
	return AccessReviewDecision{
		PublicID:        row.PublicID.String(),
		TenantID:        row.TenantID,
		Fingerprint:     row.Fingerprint,
		ReviewKind:      row.ReviewKind,
		SubjectType:     row.SubjectType,
		SubjectPublicID: row.SubjectPublicID,
		SubjectName:     row.SubjectName,
		Finding:         row.Finding,
		DecisionStatus:  row.DecisionStatus,
		DecisionNote:    row.DecisionNote,
		NextReviewAt:    timePtrFromTimestamptz(row.NextReviewAt),
		DecidedByUserID: int64PtrFromInt8(row.DecidedByUserID),
		DecidedAt:       row.DecidedAt.Time,
		CreatedAt:       row.CreatedAt.Time,
		UpdatedAt:       row.UpdatedAt.Time,
	}
}

func accessReviewAttestationFromDB(row db.IamAccessReviewAttestation) AccessReviewAttestation {
	return AccessReviewAttestation{
		PublicID:            row.PublicID.String(),
		TenantID:            row.TenantID,
		Focus:               row.Focus,
		IncludeSystem:       row.IncludeSystem,
		StaleDays:           row.StaleDays,
		Limit:               row.ItemLimit,
		TotalCount:          row.TotalCount,
		ReviewedCount:       row.ReviewedCount,
		PendingCount:        row.PendingCount,
		HighPriorityCount:   row.HighPriorityCount,
		MediumPriorityCount: row.MediumPriorityCount,
		Note:                row.Note,
		SubmittedByUserID:   int64PtrFromInt8(row.SubmittedByUserID),
		SubmittedAt:         row.SubmittedAt.Time,
		CreatedAt:           row.CreatedAt.Time,
	}
}

func accessReviewReasonContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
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
