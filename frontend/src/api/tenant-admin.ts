import { readCookie } from './client'
import {
  approveTenantAdminDriveShareApproval,
  createTenantAdminDriveLocalSearchRebuild,
  createTenantAdminTenant,
  applyTenantAccessReviewRemediation,
  createTenantAdminUser,
  deactivateTenantAdminTenant,
  getTenantDirectGrantReport,
  getTenantAccessReviewRemediation,
  getTenantAccessReviewReport,
  getTenantSensitivePermissionReport,
  getTenantUnusedGroupReport,
  getTenantAdminDataAccessOpenFgaDrift,
  getTenantAdminDriveOpenFgaDrift,
  getTenantAdminDriveOcrStatus,
  getTenantAdminDriveOperationsHealth,
  getTenantAdminTenant,
  grantTenantAdminRole,
  listTenantAccessReviewAttestations,
  listTenantAdminSchemaMappingExamples,
  listTenantAdminDriveAuditEvents,
  listTenantAdminDriveInvitations,
  listTenantAdminDriveLocalSearchIndexJobs,
  listTenantAdminDriveShareApprovals,
  listTenantAdminDriveShareLinks,
  listTenantAdminDriveShares,
  listTenantAdminDataAccessResourcePermissions,
  listTenantAdminDataAccessScopePermissions,
  putTenantAdminDataAccessResourcePermissions,
  putTenantAdminDataAccessScopePermissions,
  putTenantAccessReviewDecision,
  rebuildTenantAdminSchemaMappingSearchDocuments,
  listTenantAdminTenants,
  rejectTenantAdminDriveShareApproval,
  repairTenantAdminDataAccessOpenFgaSync,
  repairTenantAdminDriveOpenFgaSync,
  requestTenantAdminMemberPasswordReset,
  revokeTenantAdminRole,
  submitTenantAccessReviewAttestation,
  updateTenantAdminSchemaMappingExampleSharing,
  updateTenantAdminTenant,
} from './generated/sdk.gen'
import type {
  AccessReviewAttestationBody,
  AccessReviewAttestationCreateBodyWritable,
  AccessReviewDecisionBody,
  AccessReviewDecisionWriteBodyWritable,
  AccessReviewRemediationApplyBodyWritable,
  AccessReviewRemediationBody,
  AccessReviewReportBody,
  DirectGrantReportBody,
  DriveShareInvitationBody,
  LocalSearchIndexJobBody,
  SchemaMappingExampleBody,
  SensitivePermissionReportBody,
  TenantAdminDriveAuditEventBody,
  TenantAdminDriveShareLinkStateBody,
  TenantAdminDriveShareStateBody,
  TenantAdminDriveSyncOutputBody,
  TenantAdminDriveOcrStatusBody,
  TenantAdminDriveOperationsHealthBody,
  TenantAdminDataAccessGrantBody,
  TenantAdminDataAccessPermissionWriteBodyWritable,
  TenantAdminMembershipRequestBody,
  TenantAdminSchemaMappingExampleListItemBody,
  TenantAdminSchemaMappingSearchDocumentsRebuildInputBodyWritable,
  TenantAdminTenantBody,
  TenantAdminTenantDetailBody,
  TenantAdminTenantRequestBody,
  TenantAdminPasswordResetOutputBody,
  TenantAdminUserCreateBody,
  TenantAdminUserCreateRequestBodyWritable,
  UnusedGroupReportBody,
} from './generated/types.gen'

function csrfHeaders() {
  return {
    'X-CSRF-Token': readCookie('XSRF-TOKEN') ?? '',
  }
}

export type AccessReviewFocus = 'all' | 'sensitive_permissions' | 'unused_groups' | 'boundary_violations' | 'condition_missing' | 'overbroad_grants' | 'break_glass_usage'

export type TenantAccessReviewFilters = {
  focus?: AccessReviewFocus
  includeSystem?: boolean
  staleDays?: number
  limit?: number
}

export type TenantGovernanceReportFilters = {
  includeSystem?: boolean
  staleDays?: number
  limit?: number
}

export async function fetchTenantAccessReviewReport(
  tenantSlug: string,
  filters: TenantAccessReviewFilters = {},
): Promise<AccessReviewReportBody> {
  return getTenantAccessReviewReport({
    path: { tenantSlug },
    query: filters,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<AccessReviewReportBody>
}

export async function fetchTenantDirectGrantReport(
  tenantSlug: string,
  filters: TenantGovernanceReportFilters = {},
): Promise<DirectGrantReportBody> {
  return getTenantDirectGrantReport({
    path: { tenantSlug },
    query: {
      includeInactive: filters.includeSystem,
      limit: filters.limit,
    },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<DirectGrantReportBody>
}

export async function fetchTenantSensitivePermissionReport(
  tenantSlug: string,
  filters: TenantGovernanceReportFilters = {},
): Promise<SensitivePermissionReportBody> {
  return getTenantSensitivePermissionReport({
    path: { tenantSlug },
    query: {
      includeInactive: filters.includeSystem,
      limit: filters.limit,
    },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<SensitivePermissionReportBody>
}

export async function fetchTenantUnusedGroupReport(
  tenantSlug: string,
  filters: TenantGovernanceReportFilters = {},
): Promise<UnusedGroupReportBody> {
  return getTenantUnusedGroupReport({
    path: { tenantSlug },
    query: filters,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<UnusedGroupReportBody>
}

export async function saveTenantAccessReviewDecision(
  tenantSlug: string,
  fingerprint: string,
  filters: TenantAccessReviewFilters,
  body: AccessReviewDecisionWriteBodyWritable,
): Promise<AccessReviewDecisionBody> {
  return putTenantAccessReviewDecision({
    headers: csrfHeaders(),
    path: { tenantSlug, fingerprint },
    query: filters,
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<AccessReviewDecisionBody>
}

export async function createTenantAccessReviewAttestation(
  tenantSlug: string,
  body: AccessReviewAttestationCreateBodyWritable,
): Promise<AccessReviewAttestationBody> {
  return submitTenantAccessReviewAttestation({
    headers: csrfHeaders(),
    path: { tenantSlug },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<AccessReviewAttestationBody>
}

export async function fetchTenantAccessReviewAttestations(
  tenantSlug: string,
  limit = 10,
): Promise<AccessReviewAttestationBody[]> {
  const data = await listTenantAccessReviewAttestations({
    path: { tenantSlug },
    query: { limit },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: AccessReviewAttestationBody[] | null }
  return data.items ?? []
}

export async function fetchTenantAccessReviewRemediation(
  tenantSlug: string,
  fingerprint: string,
  filters: TenantAccessReviewFilters = {},
): Promise<AccessReviewRemediationBody> {
  return getTenantAccessReviewRemediation({
    path: { tenantSlug, fingerprint },
    query: filters,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<AccessReviewRemediationBody>
}

export async function applyTenantAccessReviewRemediationAction(
  tenantSlug: string,
  fingerprint: string,
  filters: TenantAccessReviewFilters,
  body: AccessReviewRemediationApplyBodyWritable,
): Promise<AccessReviewRemediationBody> {
  return applyTenantAccessReviewRemediation({
    headers: csrfHeaders(),
    path: { tenantSlug, fingerprint },
    query: filters,
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<AccessReviewRemediationBody>
}

export async function fetchTenantAdminDriveShares(tenantSlug: string): Promise<TenantAdminDriveShareStateBody[]> {
  const data = await listTenantAdminDriveShares({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: TenantAdminDriveShareStateBody[] | null }
  return data.items ?? []
}

export type DataAccessResourceType = 'dataset' | 'work_table' | 'data_pipeline'

export type TenantAdminDataAccessGroupBody = {
  publicId: string
  name: string
  description?: string
  systemKey?: string
  members?: Array<{
    userPublicId: string
    displayName?: string
    email?: string
    createdAt: string
  }> | null
}

export type TenantAdminDataAccessGroupCreateBodyWritable = {
  name: string
  description?: string
}

export type TenantAdminDataAccessGroupUpdateBodyWritable = TenantAdminDataAccessGroupCreateBodyWritable

export type TenantAdminDataAccessMemberWriteBodyWritable = {
  userPublicId: string
}

export async function fetchTenantAdminDataAccessGroups(tenantSlug: string): Promise<TenantAdminDataAccessGroupBody[]> {
  void tenantSlug
  return []
}

export async function createTenantAdminDataAccessGroupItem(tenantSlug: string, body: TenantAdminDataAccessGroupCreateBodyWritable): Promise<TenantAdminDataAccessGroupBody> {
  void tenantSlug
  void body
  throw new Error('Data Access permission group API has been removed. Use IAM group Data Access bindings instead.')
}

export async function fetchTenantAdminDataAccessGroup(tenantSlug: string, groupPublicId: string): Promise<TenantAdminDataAccessGroupBody> {
  void tenantSlug
  void groupPublicId
  throw new Error('Data Access permission group API has been removed. Use IAM group Data Access bindings instead.')
}

export async function updateTenantAdminDataAccessGroupItem(tenantSlug: string, groupPublicId: string, body: TenantAdminDataAccessGroupUpdateBodyWritable): Promise<TenantAdminDataAccessGroupBody> {
  void tenantSlug
  void groupPublicId
  void body
  throw new Error('Data Access permission group API has been removed. Use IAM group Data Access bindings instead.')
}

export async function addTenantAdminDataAccessGroupMemberItem(tenantSlug: string, groupPublicId: string, body: TenantAdminDataAccessMemberWriteBodyWritable): Promise<void> {
  void tenantSlug
  void groupPublicId
  void body
  throw new Error('Data Access permission group API has been removed. Use IAM group Data Access bindings instead.')
}

export async function removeTenantAdminDataAccessGroupMemberItem(tenantSlug: string, groupPublicId: string, userPublicId: string): Promise<void> {
  void tenantSlug
  void groupPublicId
  void userPublicId
  throw new Error('Data Access permission group API has been removed. Use IAM group Data Access bindings instead.')
}

export async function fetchTenantAdminDataAccessScopePermissions(tenantSlug: string): Promise<TenantAdminDataAccessGrantBody[]> {
  const data = await listTenantAdminDataAccessScopePermissions({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: TenantAdminDataAccessGrantBody[] | null }
  return data.items ?? []
}

export async function putTenantAdminDataAccessScopePermission(tenantSlug: string, body: TenantAdminDataAccessPermissionWriteBodyWritable): Promise<void> {
  await putTenantAdminDataAccessScopePermissions({
    headers: csrfHeaders(),
    path: { tenantSlug },
    body,
    responseStyle: 'data',
    throwOnError: true,
  })
}

export async function fetchTenantAdminDataAccessResourcePermissions(tenantSlug: string, resourceType: DataAccessResourceType, resourcePublicId: string): Promise<TenantAdminDataAccessGrantBody[]> {
  const data = await listTenantAdminDataAccessResourcePermissions({
    path: { tenantSlug, resourceType, resourcePublicId },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: TenantAdminDataAccessGrantBody[] | null }
  return data.items ?? []
}

export async function putTenantAdminDataAccessResourcePermission(tenantSlug: string, resourceType: DataAccessResourceType, resourcePublicId: string, body: TenantAdminDataAccessPermissionWriteBodyWritable): Promise<void> {
  await putTenantAdminDataAccessResourcePermissions({
    headers: csrfHeaders(),
    path: { tenantSlug, resourceType, resourcePublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  })
}

export async function fetchTenantAdminDriveShareLinks(tenantSlug: string): Promise<TenantAdminDriveShareLinkStateBody[]> {
  const data = await listTenantAdminDriveShareLinks({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: TenantAdminDriveShareLinkStateBody[] | null }
  return data.items ?? []
}

export async function fetchTenantAdminDriveInvitations(tenantSlug: string): Promise<DriveShareInvitationBody[]> {
  const data = await listTenantAdminDriveInvitations({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: DriveShareInvitationBody[] | null }
  return data.items ?? []
}

export async function fetchTenantAdminDriveApprovals(tenantSlug: string): Promise<DriveShareInvitationBody[]> {
  const data = await listTenantAdminDriveShareApprovals({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: DriveShareInvitationBody[] | null }
  return data.items ?? []
}

export async function approveTenantAdminDriveApproval(tenantSlug: string, invitationPublicId: string): Promise<void> {
  await approveTenantAdminDriveShareApproval({
    headers: csrfHeaders(),
    path: { tenantSlug, invitationPublicId },
    responseStyle: 'data',
    throwOnError: true,
  })
}

export async function rejectTenantAdminDriveApproval(tenantSlug: string, invitationPublicId: string): Promise<void> {
  await rejectTenantAdminDriveShareApproval({
    headers: csrfHeaders(),
    path: { tenantSlug, invitationPublicId },
    responseStyle: 'data',
    throwOnError: true,
  })
}

export async function fetchTenantAdminDriveAuditEvents(tenantSlug: string): Promise<TenantAdminDriveAuditEventBody[]> {
  const data = await listTenantAdminDriveAuditEvents({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: TenantAdminDriveAuditEventBody[] | null }
  return data.items ?? []
}

export async function fetchTenantAdminDriveDrift(tenantSlug: string): Promise<TenantAdminDriveSyncOutputBody> {
  return getTenantAdminDriveOpenFgaDrift({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantAdminDriveSyncOutputBody>
}

export async function fetchTenantAdminDataAccessDrift(tenantSlug: string): Promise<TenantAdminDriveSyncOutputBody> {
  return getTenantAdminDataAccessOpenFgaDrift({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantAdminDriveSyncOutputBody>
}

export async function fetchTenantAdminDriveOperationsHealth(tenantSlug: string): Promise<TenantAdminDriveOperationsHealthBody> {
  return getTenantAdminDriveOperationsHealth({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantAdminDriveOperationsHealthBody>
}

export async function fetchTenantAdminDriveOCRStatus(tenantSlug: string): Promise<TenantAdminDriveOcrStatusBody> {
  return getTenantAdminDriveOcrStatus({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantAdminDriveOcrStatusBody>
}

export async function fetchTenantAdminDriveLocalSearchJobs(tenantSlug: string): Promise<LocalSearchIndexJobBody[]> {
  const data = await listTenantAdminDriveLocalSearchIndexJobs({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: LocalSearchIndexJobBody[] | null }
  return data.items ?? []
}

export async function createTenantAdminDriveLocalSearchRebuildJob(tenantSlug: string): Promise<LocalSearchIndexJobBody> {
  return createTenantAdminDriveLocalSearchRebuild({
    headers: csrfHeaders(),
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<LocalSearchIndexJobBody>
}

export async function requestTenantAdminPasswordReset(tenantSlug: string, userPublicId: string): Promise<TenantAdminPasswordResetOutputBody> {
  return requestTenantAdminMemberPasswordReset({
    headers: csrfHeaders(),
    path: { tenantSlug, userPublicId },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantAdminPasswordResetOutputBody>
}

export type TenantAdminSchemaMappingExampleFilters = {
  q?: string
  sharedScope?: 'private' | 'tenant'
  decision?: 'accepted' | 'rejected'
  limit?: number
}

export async function fetchTenantAdminSchemaMappingExamples(
  tenantSlug: string,
  filters: TenantAdminSchemaMappingExampleFilters = {},
): Promise<TenantAdminSchemaMappingExampleListItemBody[]> {
  const query: TenantAdminSchemaMappingExampleFilters = {}
  if (filters.q?.trim()) {
    query.q = filters.q.trim()
  }
  if (filters.sharedScope) {
    query.sharedScope = filters.sharedScope
  }
  if (filters.decision) {
    query.decision = filters.decision
  }
  if (filters.limit) {
    query.limit = filters.limit
  }
  const data = await listTenantAdminSchemaMappingExamples({
    path: { tenantSlug },
    query,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: TenantAdminSchemaMappingExampleListItemBody[] | null }
  return data.items ?? []
}

export async function updateTenantAdminSchemaMappingExampleSharedScope(
  tenantSlug: string,
  mappingExamplePublicId: string,
  sharedScope: 'private' | 'tenant',
): Promise<SchemaMappingExampleBody> {
  return updateTenantAdminSchemaMappingExampleSharing({
    headers: csrfHeaders(),
    path: { tenantSlug, mappingExamplePublicId },
    body: { sharedScope },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<SchemaMappingExampleBody>
}

export async function rebuildTenantAdminSchemaMappingSearchIndex(
  tenantSlug: string,
  body: TenantAdminSchemaMappingSearchDocumentsRebuildInputBodyWritable = { limit: 100 },
): Promise<{ indexed: number, schemaColumnsIndexed: number, mappingExamplesIndexed: number }> {
  return rebuildTenantAdminSchemaMappingSearchDocuments({
    headers: csrfHeaders(),
    path: { tenantSlug },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<{ indexed: number, schemaColumnsIndexed: number, mappingExamplesIndexed: number }>
}

export async function repairTenantAdminDriveSync(tenantSlug: string): Promise<TenantAdminDriveSyncOutputBody> {
  return repairTenantAdminDriveOpenFgaSync({
    headers: csrfHeaders(),
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantAdminDriveSyncOutputBody>
}

export async function repairTenantAdminDataAccessSync(tenantSlug: string): Promise<TenantAdminDriveSyncOutputBody> {
  return repairTenantAdminDataAccessOpenFgaSync({
    headers: csrfHeaders(),
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantAdminDriveSyncOutputBody>
}

export async function fetchTenantAdminTenants(): Promise<TenantAdminTenantBody[]> {
  const data = await listTenantAdminTenants({
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: TenantAdminTenantBody[] | null }

  return data.items ?? []
}

export async function fetchTenantAdminTenant(tenantSlug: string): Promise<TenantAdminTenantDetailBody> {
  return getTenantAdminTenant({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantAdminTenantDetailBody>
}

export async function createTenantFromForm(
  body: TenantAdminTenantRequestBody,
): Promise<TenantAdminTenantBody> {
  return createTenantAdminTenant({
    headers: csrfHeaders(),
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantAdminTenantBody>
}

export async function createTenantUser(
  tenantSlug: string,
  body: TenantAdminUserCreateRequestBodyWritable,
): Promise<TenantAdminUserCreateBody> {
  return createTenantAdminUser({
    headers: csrfHeaders(),
    path: { tenantSlug },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantAdminUserCreateBody>
}

export async function updateTenantFromForm(
  tenantSlug: string,
  body: TenantAdminTenantRequestBody,
): Promise<TenantAdminTenantBody> {
  return updateTenantAdminTenant({
    headers: csrfHeaders(),
    path: { tenantSlug },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantAdminTenantBody>
}

export async function deactivateTenant(tenantSlug: string): Promise<void> {
  await deactivateTenantAdminTenant({
    headers: csrfHeaders(),
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  })
}

export async function grantTenantRole(
  tenantSlug: string,
  body: TenantAdminMembershipRequestBody,
): Promise<void> {
  await grantTenantAdminRole({
    headers: csrfHeaders(),
    path: { tenantSlug },
    body,
    responseStyle: 'data',
    throwOnError: true,
  })
}

export async function revokeTenantRole(
  tenantSlug: string,
  userPublicId: string,
  roleCode: string,
): Promise<void> {
  await revokeTenantAdminRole({
    headers: csrfHeaders(),
    path: { tenantSlug, userPublicId, roleCode },
    responseStyle: 'data',
    throwOnError: true,
  })
}
