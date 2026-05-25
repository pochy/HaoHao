package api

import (
	"log/slog"
	"time"

	"example.com/haohao/backend/internal/service"

	"github.com/danielgtaylor/huma/v2"
)

type Dependencies struct {
	Logger                           *slog.Logger
	SessionService                   *service.SessionService
	AccountService                   *service.AccountService
	OIDCLoginService                 *service.OIDCLoginService
	DelegationService                *service.DelegationService
	ProvisioningService              *service.ProvisioningService
	AuthzService                     *service.AuthzService
	AuditService                     *service.AuditService
	TenantAdminService               *service.TenantAdminService
	IAMGroupService                  *service.IAMGroupService
	IAMRoleService                   *service.IAMRoleService
	IAMAccessBoundaryService         *service.IAMAccessBoundaryService
	ExternalIdentityService          *service.ExternalIdentityService
	ZitadelIdentitySyncService       *service.ZitadelIdentitySyncService
	EffectivePermissionService       *service.EffectivePermissionService
	CustomerSignalService            *service.CustomerSignalService
	TodoService                      *service.TodoService
	MachineClientService             *service.MachineClientService
	OutboxService                    *service.OutboxService
	IdempotencyService               *service.IdempotencyService
	NotificationService              *service.NotificationService
	RealtimeService                  *service.RealtimeService
	TenantInvitationService          *service.TenantInvitationService
	FileService                      *service.FileService
	DriveService                     *service.DriveService
	DriveOCRService                  *service.DriveOCRService
	TenantSettingsService            *service.TenantSettingsService
	TenantDataExportService          *service.TenantDataExportService
	EntitlementService               *service.EntitlementService
	WebhookService                   *service.WebhookService
	CustomerSignalImportService      *service.CustomerSignalImportService
	CustomerSignalSavedFilterService *service.CustomerSignalSavedFilterService
	SupportAccessService             *service.SupportAccessService
	DatasetService                   *service.DatasetService
	DatasetAuthorizationService      *service.DatasetAuthorizationService
	MedallionCatalogService          *service.MedallionCatalogService
	DataPipelineService              *service.DataPipelineService
	LocalSearchService               *service.LocalSearchService
	SystemJobService                 *service.SystemJobService
	AuthMode                         string
	EnableLocalPasswordLogin         bool
	SCIMBasePath                     string
	FrontendBaseURL                  string
	ZitadelIssuer                    string
	ZitadelClientID                  string
	ZitadelPostLogoutRedirectURI     string
	StepUpMaxAge                     time.Duration
	StepUpRequiredAMR                []string
	StepUpRequiredACR                []string
	StepUpLocalBypassToken           string
	CookieSecure                     bool
	SessionTTL                       time.Duration
}

type Surface string

const (
	SurfaceFull     Surface = "full"
	SurfaceBrowser  Surface = "browser"
	SurfaceExternal Surface = "external"
)

func (s Surface) Valid() bool {
	return s == SurfaceFull || s == SurfaceBrowser || s == SurfaceExternal
}

func Register(api huma.API, deps Dependencies) {
	RegisterSurface(api, deps, SurfaceFull)
}

func RegisterSurface(api huma.API, deps Dependencies, surface Surface) {
	if includeBrowser(surface) {
		registerAuthSettingsRoute(api, deps)
		registerOIDCRoutes(api, deps)
		registerSessionRoutes(api, deps)
		registerAccountRoutes(api, deps)
		registerIntegrationRoutes(api, deps)
		registerTenantRoutes(api, deps)
		registerTenantAdminRoutes(api, deps)
		registerIAMActionCatalogRoutes(api, deps)
		registerIAMGroupRoutes(api, deps)
		registerIAMRoleRoutes(api, deps)
		registerIAMAccessBoundaryRoutes(api, deps)
		registerExternalIdentityRoutes(api, deps)
		registerIAMGovernanceRoutes(api, deps)
		registerEffectivePermissionRoutes(api, deps)
		registerTenantAdminDataAccessRoutes(api, deps)
		registerCustomerSignalRoutes(api, deps)
		registerTodoRoutes(api, deps)
		registerNotificationRoutes(api, deps)
		registerTenantInvitationRoutes(api, deps)
		registerFileRoutes(api, deps)
		registerTenantSettingsRoutes(api, deps)
		registerTenantDataExportRoutes(api, deps)
		registerEntitlementRoutes(api, deps)
		registerWebhookRoutes(api, deps)
		registerCustomerSignalImportRoutes(api, deps)
		registerCustomerSignalSavedFilterRoutes(api, deps)
		registerSupportAccessRoutes(api, deps)
		registerMachineClientRoutes(api, deps)
		registerDatasetRoutes(api, deps)
		registerDatasetGoldPublicationRoutes(api, deps)
		registerDataPipelineRoutes(api, deps)
		registerTenantAdminDataPipelineRoutes(api, deps)
		registerDriveRoutes(api, deps)
		registerMedallionCatalogRoutes(api, deps)
		registerSystemJobRoutes(api, deps)
	}

	if includeExternal(surface) {
		registerExternalRoutes(api, deps)
		registerM2MRoutes(api, deps)
		registerSCIMRoutes(api, deps)
	}
}

func includeBrowser(surface Surface) bool {
	return surface == SurfaceFull || surface == SurfaceBrowser
}

func includeExternal(surface Surface) bool {
	return surface == SurfaceFull || surface == SurfaceExternal
}
