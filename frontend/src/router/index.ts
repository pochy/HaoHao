import { createRouter, createWebHistory } from 'vue-router'

import { readPendingTenantInvitationToken } from '../invitations/pending-token'
import { useSessionStore } from '../stores/session'

declare module 'vue-router' {
  interface RouteMeta {
    requiresAuth?: boolean
    title?: string
    group?: string
    titleKey?: string
    groupKey?: string
  }
}

const HomeView = () => import('../views/HomeView.vue')
const LoginView = () => import('../views/LoginView.vue')
const ForgotPasswordView = () => import('../views/ForgotPasswordView.vue')
const ResetPasswordView = () => import('../views/ResetPasswordView.vue')
const AccountView = () => import('../views/AccountView.vue')
const IntegrationsView = () => import('../views/IntegrationsView.vue')
const NotificationsView = () => import('../views/NotificationsView.vue')
const InvitationAcceptView = () => import('../views/InvitationAcceptView.vue')
const TodosView = () => import('../views/TodosView.vue')
const CustomerSignalsView = () => import('../views/CustomerSignalsView.vue')
const CustomerSignalDetailView = () => import('../views/CustomerSignalDetailView.vue')
const DatasetsView = () => import('../views/DatasetsView.vue')
const DatasetDetailView = () => import('../views/DatasetDetailView.vue')
const DatasetGoldDetailView = () => import('../views/DatasetGoldDetailView.vue')
const DataPipelinesView = () => import('../views/DataPipelinesView.vue')
const DataPipelineDetailView = () => import('../views/DataPipelineDetailView.vue')
const JobsView = () => import('../views/JobsView.vue')
const JobDetailView = () => import('../views/JobDetailView.vue')
const DriveView = () => import('../views/DriveView.vue')
const DriveGroupsView = () => import('../views/DriveGroupsView.vue')
const PublicDriveShareView = () => import('../views/PublicDriveShareView.vue')
const IamDashboardView = () => import('../views/IamDashboardView.vue')
const IamRolesListView = () => import('../views/IamRolesListView.vue')
const IamRoleCreateView = () => import('../views/IamRoleCreateView.vue')
const IamRoleDetailView = () => import('../views/IamRoleDetailView.vue')
const IamUsersListView = () => import('../views/IamUsersListView.vue')
const IamUserCreateView = () => import('../views/IamUserCreateView.vue')
const IamUserDetailView = () => import('../views/IamUserDetailView.vue')
const IamGroupsListView = () => import('../views/IamGroupsListView.vue')
const IamGroupCreateView = () => import('../views/IamGroupCreateView.vue')
const IamGroupDetailView = () => import('../views/IamGroupDetailView.vue')
const IamGroupPermissionAttachView = () => import('../views/IamGroupPermissionAttachView.vue')
const IamPlatformGroupsView = () => import('../views/IamPlatformGroupsView.vue')
const IamExternalIdentityView = () => import('../views/IamExternalIdentityView.vue')
const IamJoinRequestsView = () => import('../views/IamJoinRequestsView.vue')
const IamSyncHealthView = () => import('../views/IamSyncHealthView.vue')
const IamActionCatalogView = () => import('../views/IamActionCatalogView.vue')
const IamAccessBoundariesView = () => import('../views/IamAccessBoundariesView.vue')
const IamAccessReviewView = () => import('../views/IamAccessReviewView.vue')
const IamGovernanceReportView = () => import('../views/IamGovernanceReportView.vue')
const IamDataAccessView = () => import('../views/IamDataAccessView.vue')
const IamDrivePolicyView = () => import('../views/IamDrivePolicyView.vue')
const IamSupportAccessView = () => import('../views/IamSupportAccessView.vue')
const TenantAdminTenantsView = () => import('../views/TenantAdminTenantsView.vue')
const TenantAdminTenantFormView = () => import('../views/TenantAdminTenantFormView.vue')
const TenantAdminTenantShellView = () => import('../views/tenant-admin/TenantAdminTenantShellView.vue')
const TenantAdminTenantOverviewView = () => import('../views/tenant-admin/TenantAdminTenantOverviewView.vue')
const TenantAdminTenantMembersView = () => import('../views/tenant-admin/TenantAdminTenantMembersView.vue')
const TenantAdminTenantInvitationsView = () => import('../views/tenant-admin/TenantAdminTenantInvitationsView.vue')
const TenantAdminTenantSettingsView = () => import('../views/tenant-admin/TenantAdminTenantSettingsView.vue')
const TenantAdminTenantDrivePolicyView = () => import('../views/tenant-admin/TenantAdminTenantDrivePolicyView.vue')
const TenantAdminTenantDriveOperationsView = () => import('../views/tenant-admin/TenantAdminTenantDriveOperationsView.vue')
const TenantAdminTenantEntitlementsView = () => import('../views/tenant-admin/TenantAdminTenantEntitlementsView.vue')
const TenantAdminTenantWebhooksView = () => import('../views/tenant-admin/TenantAdminTenantWebhooksView.vue')
const TenantAdminTenantDataView = () => import('../views/tenant-admin/TenantAdminTenantDataView.vue')
const MachineClientsView = () => import('../views/MachineClientsView.vue')
const MachineClientFormView = () => import('../views/MachineClientFormView.vue')
const MachineClientDetailView = () => import('../views/MachineClientDetailView.vue')

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      name: 'home',
      component: HomeView,
      meta: {
        requiresAuth: true,
        title: 'Session',
        group: 'Workspace',
        titleKey: 'nav.items.session',
        groupKey: 'nav.groups.workspace',
      },
    },
    {
      path: '/login',
      name: 'login',
      component: LoginView,
      meta: {
        title: 'Login',
        group: 'Authentication',
        titleKey: 'routes.login',
        groupKey: 'nav.groups.authentication',
      },
    },
    {
      path: '/forgot-password',
      name: 'forgot-password',
      component: ForgotPasswordView,
      meta: {
        title: 'Forgot password',
        group: 'Authentication',
        titleKey: 'routes.forgotPassword',
        groupKey: 'nav.groups.authentication',
      },
    },
    {
      path: '/reset-password',
      name: 'reset-password',
      component: ResetPasswordView,
      meta: {
        title: 'Reset password',
        group: 'Authentication',
        titleKey: 'routes.resetPassword',
        groupKey: 'nav.groups.authentication',
      },
    },
    {
      path: '/account',
      name: 'account',
      component: AccountView,
      meta: {
        requiresAuth: true,
        title: 'Account',
        group: 'Workspace',
        titleKey: 'routes.account',
        groupKey: 'nav.groups.workspace',
      },
    },
    {
      path: '/integrations',
      name: 'integrations',
      component: IntegrationsView,
      meta: {
        requiresAuth: true,
        title: 'Integrations',
        group: 'Admin',
        titleKey: 'nav.items.integrations',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/notifications',
      name: 'notifications',
      component: NotificationsView,
      meta: {
        requiresAuth: true,
        title: 'Notifications',
        group: 'Workspace',
        titleKey: 'nav.items.notifications',
        groupKey: 'nav.groups.workspace',
      },
    },
    {
      path: '/invitations/accept',
      name: 'invitation-accept',
      component: InvitationAcceptView,
      meta: {
        title: 'Invitation',
        group: 'Workspace',
        titleKey: 'routes.invitation',
        groupKey: 'nav.groups.workspace',
      },
    },
    {
      path: '/todos',
      name: 'todos',
      component: TodosView,
      meta: {
        requiresAuth: true,
        title: 'TODO',
        group: 'Work',
        titleKey: 'nav.items.todos',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/customer-signals',
      name: 'customer-signals',
      component: CustomerSignalsView,
      meta: {
        requiresAuth: true,
        title: 'Signals',
        group: 'Work',
        titleKey: 'nav.items.signals',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/customer-signals/:signalPublicId',
      name: 'customer-signal-detail',
      component: CustomerSignalDetailView,
      meta: {
        requiresAuth: true,
        title: 'Signal Detail',
        group: 'Work',
        titleKey: 'routes.signalDetail',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/datasets',
      name: 'datasets',
      component: DatasetsView,
      meta: {
        requiresAuth: true,
        title: 'Datasets',
        group: 'Work',
        titleKey: 'nav.items.datasets',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/datasets/gold/:goldPublicId',
      name: 'dataset-gold-detail',
      component: DatasetGoldDetailView,
      meta: {
        requiresAuth: true,
        title: 'Gold Publication',
        group: 'Work',
        titleKey: 'routes.goldPublicationDetail',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/datasets/:datasetPublicId',
      name: 'dataset-detail',
      component: DatasetDetailView,
      meta: {
        requiresAuth: true,
        title: 'Dataset Detail',
        group: 'Work',
        titleKey: 'routes.datasetDetail',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/data-pipelines',
      name: 'data-pipelines',
      component: DataPipelinesView,
      meta: {
        requiresAuth: true,
        title: 'Data Pipelines',
        group: 'Work',
        titleKey: 'routes.dataPipelines',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/data-pipelines/:pipelinePublicId',
      name: 'data-pipeline-detail',
      component: DataPipelineDetailView,
      meta: {
        requiresAuth: true,
        title: 'Data Pipeline Detail',
        group: 'Work',
        titleKey: 'routes.dataPipelineDetail',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/jobs',
      name: 'jobs',
      component: JobsView,
      meta: {
        requiresAuth: true,
        title: 'Jobs',
        group: 'Admin',
        titleKey: 'nav.items.jobs',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/jobs/:jobType/:jobPublicId',
      name: 'job-detail',
      component: JobDetailView,
      meta: {
        requiresAuth: true,
        title: 'Job Detail',
        group: 'Admin',
        titleKey: 'routes.jobDetail',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/drive',
      name: 'drive',
      component: DriveView,
      meta: {
        requiresAuth: true,
        title: 'Drive',
        group: 'Work',
        titleKey: 'nav.items.drive',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/drive/folders/:folderPublicId',
      name: 'drive-folder',
      component: DriveView,
      meta: {
        requiresAuth: true,
        title: 'Drive Folder',
        group: 'Work',
        titleKey: 'routes.driveFolder',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/drive/files/:filePublicId',
      name: 'drive-file-detail',
      component: DriveView,
      meta: {
        requiresAuth: true,
        title: 'Drive File',
        group: 'Work',
        titleKey: 'routes.driveFile',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/drive/search',
      name: 'drive-search',
      component: DriveView,
      meta: {
        requiresAuth: true,
        title: 'Drive Search',
        group: 'Work',
        titleKey: 'routes.driveSearch',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/drive/shared',
      name: 'drive-shared',
      component: DriveView,
      meta: {
        requiresAuth: true,
        title: 'Shared with me',
        group: 'Work',
        titleKey: 'routes.driveShared',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/drive/starred',
      name: 'drive-starred',
      component: DriveView,
      meta: {
        requiresAuth: true,
        title: 'Starred',
        group: 'Work',
        titleKey: 'routes.driveStarred',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/drive/recent',
      name: 'drive-recent',
      component: DriveView,
      meta: {
        requiresAuth: true,
        title: 'Recent Drive',
        group: 'Work',
        titleKey: 'routes.driveRecent',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/drive/storage',
      name: 'drive-storage',
      component: DriveView,
      meta: {
        requiresAuth: true,
        title: 'Drive Storage',
        group: 'Work',
        titleKey: 'routes.driveStorage',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/drive/trash',
      name: 'drive-trash',
      component: DriveView,
      meta: {
        requiresAuth: true,
        title: 'Drive Trash',
        group: 'Work',
        titleKey: 'routes.driveTrash',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/drive/groups',
      name: 'drive-groups',
      component: DriveGroupsView,
      meta: {
        requiresAuth: true,
        title: 'Drive Groups',
        group: 'Work',
        titleKey: 'nav.items.driveGroups',
        groupKey: 'nav.groups.work',
      },
    },
    {
      path: '/public/drive/share-links/:token',
      name: 'public-drive-share-link',
      component: PublicDriveShareView,
      meta: {
        title: 'Public Drive Link',
        group: 'Public',
        titleKey: 'routes.publicDriveLink',
        groupKey: 'nav.groups.public',
      },
    },
    {
      path: '/iam',
      name: 'iam-dashboard',
      component: IamDashboardView,
      meta: {
        requiresAuth: true,
        title: 'IAM',
        group: 'Admin',
        titleKey: 'nav.items.iam',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/roles',
      name: 'iam-roles',
      component: IamRolesListView,
      meta: {
        requiresAuth: true,
        title: 'IAM Roles',
        group: 'Admin',
        titleKey: 'routes.iamRoles',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/roles/new',
      name: 'iam-role-new',
      component: IamRoleCreateView,
      meta: {
        requiresAuth: true,
        title: 'New IAM Role',
        group: 'Admin',
        titleKey: 'routes.iamRoleNew',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/roles/:rolePublicId',
      name: 'iam-role-detail',
      component: IamRoleDetailView,
      meta: {
        requiresAuth: true,
        title: 'IAM Role Detail',
        group: 'Admin',
        titleKey: 'routes.iamRoleDetail',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/groups',
      name: 'iam-groups',
      component: IamGroupsListView,
      meta: {
        requiresAuth: true,
        title: 'IAM Groups',
        group: 'Admin',
        titleKey: 'routes.iamGroups',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/users',
      name: 'iam-users',
      component: IamUsersListView,
      meta: {
        requiresAuth: true,
        title: 'IAM Users',
        group: 'Admin',
        titleKey: 'routes.iamUsers',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/users/new',
      name: 'iam-user-new',
      component: IamUserCreateView,
      meta: {
        requiresAuth: true,
        title: 'New IAM User',
        group: 'Admin',
        titleKey: 'routes.iamUserNew',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/users/:userPublicId',
      name: 'iam-user-detail',
      component: IamUserDetailView,
      meta: {
        requiresAuth: true,
        title: 'IAM User Detail',
        group: 'Admin',
        titleKey: 'routes.iamUserDetail',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/groups/new',
      name: 'iam-group-new',
      component: IamGroupCreateView,
      meta: {
        requiresAuth: true,
        title: 'New IAM Group',
        group: 'Admin',
        titleKey: 'routes.iamGroupNew',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/groups/:groupPublicId/permissions/new',
      name: 'iam-group-permission-new',
      component: IamGroupPermissionAttachView,
      meta: {
        requiresAuth: true,
        title: 'Attach IAM Group Permissions',
        group: 'Admin',
        titleKey: 'routes.iamGroupPermissionNew',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/platform-groups',
      name: 'iam-platform-groups',
      component: IamPlatformGroupsView,
      meta: {
        requiresAuth: true,
        title: 'IAM Platform Groups',
        group: 'Admin',
        titleKey: 'routes.iamPlatformGroups',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/external-identity',
      name: 'iam-external-identity',
      component: IamExternalIdentityView,
      meta: {
        requiresAuth: true,
        title: 'IAM External Identity',
        group: 'Admin',
        titleKey: 'routes.iamExternalIdentity',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/join-requests',
      name: 'iam-join-requests',
      component: IamJoinRequestsView,
      meta: {
        requiresAuth: true,
        title: 'IAM Join Requests',
        group: 'Admin',
        titleKey: 'routes.iamJoinRequests',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/sync-health',
      name: 'iam-sync-health',
      component: IamSyncHealthView,
      meta: {
        requiresAuth: true,
        title: 'IAM Sync Health',
        group: 'Admin',
        titleKey: 'routes.iamSyncHealth',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/groups/:groupPublicId',
      name: 'iam-group-detail',
      component: IamGroupDetailView,
      meta: {
        requiresAuth: true,
        title: 'IAM Group Detail',
        group: 'Admin',
        titleKey: 'routes.iamGroupDetail',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/action-catalog',
      name: 'iam-action-catalog',
      component: IamActionCatalogView,
      meta: {
        requiresAuth: true,
        title: 'IAM Action Catalog',
        group: 'Admin',
        titleKey: 'routes.iamActionCatalog',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/boundaries',
      name: 'iam-boundaries',
      component: IamAccessBoundariesView,
      meta: {
        requiresAuth: true,
        title: 'IAM Boundaries',
        group: 'Admin',
        titleKey: 'routes.iamBoundaries',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/boundaries/new',
      name: 'iam-boundary-new',
      component: IamAccessBoundariesView,
      meta: {
        requiresAuth: true,
        title: 'New IAM Boundary',
        group: 'Admin',
        titleKey: 'routes.iamBoundaryNew',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/boundaries/:boundaryPublicId',
      name: 'iam-boundary-detail',
      component: IamAccessBoundariesView,
      meta: {
        requiresAuth: true,
        title: 'IAM Boundary Detail',
        group: 'Admin',
        titleKey: 'routes.iamBoundaryDetail',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/governance/access-review',
      name: 'iam-access-review',
      component: IamAccessReviewView,
      meta: {
        requiresAuth: true,
        title: 'IAM Access Review',
        group: 'Admin',
        titleKey: 'routes.iamAccessReview',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/governance/access-review/:fingerprint',
      name: 'iam-access-review-detail',
      component: IamAccessReviewView,
      meta: {
        requiresAuth: true,
        title: 'IAM Access Review Detail',
        group: 'Admin',
        titleKey: 'routes.iamAccessReview',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/governance/:reportKind(direct-grants|sensitive-permissions|unused-groups)',
      name: 'iam-governance-report',
      component: IamGovernanceReportView,
      meta: {
        requiresAuth: true,
        title: 'IAM Governance Report',
        group: 'Admin',
        titleKey: 'routes.iamGovernanceReport',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/data-access',
      name: 'iam-data-access',
      component: IamDataAccessView,
      meta: {
        requiresAuth: true,
        title: 'IAM Data Access',
        group: 'Admin',
        titleKey: 'routes.iamDataAccess',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/drive-policy',
      name: 'iam-drive-policy',
      component: IamDrivePolicyView,
      meta: {
        requiresAuth: true,
        title: 'IAM Drive Policy',
        group: 'Admin',
        titleKey: 'routes.iamDrivePolicy',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/support-access',
      name: 'iam-support-access',
      component: IamSupportAccessView,
      meta: {
        requiresAuth: true,
        title: 'IAM Support Access',
        group: 'Admin',
        titleKey: 'routes.iamSupportAccess',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/machine-clients',
      name: 'iam-machine-clients',
      component: MachineClientsView,
      meta: {
        requiresAuth: true,
        title: 'Machine Clients',
        group: 'Admin',
        titleKey: 'nav.items.machineClients',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/machine-clients/new',
      name: 'iam-machine-client-new',
      component: MachineClientFormView,
      meta: {
        requiresAuth: true,
        title: 'New Machine Client',
        group: 'Admin',
        titleKey: 'routes.newMachineClient',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/iam/machine-clients/:id',
      name: 'iam-machine-client-detail',
      component: MachineClientDetailView,
      meta: {
        requiresAuth: true,
        title: 'Machine Client Detail',
        group: 'Admin',
        titleKey: 'routes.machineClientDetail',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/tenant-admin',
      name: 'tenant-admin',
      component: TenantAdminTenantsView,
      meta: {
        requiresAuth: true,
        title: 'Tenants',
        group: 'Admin',
        titleKey: 'nav.items.tenants',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/tenant-admin/new',
      name: 'tenant-admin-new',
      component: TenantAdminTenantFormView,
      meta: {
        requiresAuth: true,
        title: 'New Tenant',
        group: 'Admin',
        titleKey: 'routes.newTenant',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/tenant-admin/:tenantSlug',
      component: TenantAdminTenantShellView,
      meta: {
        requiresAuth: true,
        title: 'Tenant Detail',
        group: 'Admin',
        titleKey: 'routes.tenantDetail',
        groupKey: 'nav.groups.admin',
      },
      children: [
        {
          path: '',
          name: 'tenant-admin-detail',
          redirect: (to) => ({
            name: 'tenant-admin-detail-overview',
            params: to.params,
          }),
        },
        {
          path: 'overview',
          name: 'tenant-admin-detail-overview',
          component: TenantAdminTenantOverviewView,
        },
        {
          path: 'members',
          name: 'tenant-admin-detail-members',
          component: TenantAdminTenantMembersView,
        },
        {
          path: 'invitations',
          name: 'tenant-admin-detail-invitations',
          component: TenantAdminTenantInvitationsView,
        },
        {
          path: 'settings',
          name: 'tenant-admin-detail-settings',
          component: TenantAdminTenantSettingsView,
        },
        {
          path: 'drive-policy',
          name: 'tenant-admin-detail-drive-policy',
          component: TenantAdminTenantDrivePolicyView,
        },
        {
          path: 'drive-operations',
          name: 'tenant-admin-detail-drive-operations',
          component: TenantAdminTenantDriveOperationsView,
        },
        {
          path: 'entitlements',
          name: 'tenant-admin-detail-entitlements',
          component: TenantAdminTenantEntitlementsView,
        },
        {
          path: 'support',
          name: 'tenant-admin-detail-support',
          redirect: '/iam/support-access',
        },
        {
          path: 'webhooks',
          name: 'tenant-admin-detail-webhooks',
          component: TenantAdminTenantWebhooksView,
        },
        {
          path: 'data',
          name: 'tenant-admin-detail-data',
          component: TenantAdminTenantDataView,
        },
        {
          path: 'data-access',
          name: 'tenant-admin-detail-data-access',
          redirect: '/iam/data-access',
        },
        {
          path: 'access-review',
          name: 'tenant-admin-detail-access-review',
          redirect: '/iam/governance/access-review',
        },
      ],
    },
    {
      path: '/machine-clients',
      name: 'machine-clients',
      redirect: '/iam/machine-clients',
      meta: {
        requiresAuth: true,
        title: 'Machine Clients',
        group: 'Admin',
        titleKey: 'nav.items.machineClients',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/machine-clients/new',
      name: 'machine-client-new',
      redirect: '/iam/machine-clients/new',
      meta: {
        requiresAuth: true,
        title: 'New Machine Client',
        group: 'Admin',
        titleKey: 'routes.newMachineClient',
        groupKey: 'nav.groups.admin',
      },
    },
    {
      path: '/machine-clients/:id',
      name: 'machine-client-detail',
      redirect: (to) => `/iam/machine-clients/${to.params.id}`,
      meta: {
        requiresAuth: true,
        title: 'Machine Client Detail',
        group: 'Admin',
        titleKey: 'routes.machineClientDetail',
        groupKey: 'nav.groups.admin',
      },
    },
  ],
})

router.beforeEach(async (to) => {
  const sessionStore = useSessionStore()
  await sessionStore.bootstrap()

  if (to.path.match(/^\/tenant-admin\/[^/]+\/support\/?$/)) {
    return { name: 'iam-support-access' }
  }
  if (to.path.match(/^\/tenant-admin\/[^/]+\/data-access\/?$/)) {
    return { name: 'iam-data-access' }
  }
  if (to.path.match(/^\/tenant-admin\/[^/]+\/access-review\/?$/)) {
    return { name: 'iam-access-review' }
  }

  if (to.meta.requiresAuth && sessionStore.status !== 'authenticated') {
    return { name: 'login' }
  }

  if (to.name === 'login' && sessionStore.status === 'authenticated') {
    return { name: 'home' }
  }

  if (sessionStore.status === 'authenticated' && to.name !== 'invitation-accept') {
    const pendingInvitationToken = readPendingTenantInvitationToken()
    if (pendingInvitationToken) {
      return {
        name: 'invitation-accept',
        query: { token: pendingInvitationToken },
      }
    }
  }

  return true
})

export default router
