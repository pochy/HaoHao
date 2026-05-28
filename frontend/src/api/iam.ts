import {
  addTenantIamGroupMember,
  addTenantIamGroupOwner,
  approveTenantIamGroupJoinRequest,
  archiveTenantIamGroup,
  archiveTenantIamRole,
  cancelTenantIamGroupJoinRequest,
  createTenantIamAccessBoundary,
  createTenantIamGroup,
  createTenantIamGroupDataAccessBinding,
  createTenantIamGroupDriveBinding,
  createTenantIamGroupJoinRequest,
  createTenantIamRole,
  deleteTenantIamAccessBoundary,
  deleteTenantIamGroupBinding,
  deleteTenantIamGroupDataAccessBinding,
  deleteTenantIamGroupDriveBinding,
  getPlatformEffectivePermissions,
  getTenantEffectivePermissions,
  getTenantIamAccessBoundary,
  getTenantIamGroup,
  getTenantIamRole,
  listTenantIamAccessBoundaries,
  listTenantIamGroupBindings,
  listTenantIamGroupDataAccessBindings,
  listTenantIamGroupDriveBindings,
  listTenantIamGroupJoinRequests,
  listMyTenantIamGroupJoinRequests,
  listTenantIamGroupMembers,
  listTenantIamGroupOwners,
  listTenantIamActionCatalog,
  listTenantIamGroups,
  listTenantIamRoles,
  removeTenantIamGroupMember,
  removeTenantIamGroupOwner,
  replaceTenantIamGroupBindings,
  rejectTenantIamGroupJoinRequest,
  updateTenantIamAccessBoundary,
  updateTenantIamGroup,
  updateTenantIamGroupMemberExpiry,
  updateTenantIamRole,
} from './generated/sdk.gen'
import { readCookie } from './client'
import type {
  EffectivePermissionReportBody,
  IamAccessBoundaryBody,
  IamAccessBoundaryWriteBodyWritable,
  IamGroupBindingBody,
  IamGroupBody,
  IamGroupBindingWriteBody,
  IamGroupCreateBody,
  IamGroupDataAccessBindingBody,
  IamGroupDataAccessBindingCreateBody,
  IamGroupDriveBindingBody,
  IamGroupDriveBindingCreateBody,
  IamGroupJoinRequestBody,
  IamGroupJoinRequestCreateBodyWritable,
  IamGroupJoinRequestDecisionBodyWritable,
  IamGroupMemberBody,
  IamGroupPrincipalExpiryBodyWritable,
  IamGroupPrincipalWriteBody,
  IamGroupUpdateBodyWritable,
  IamActionCatalogItemBody,
  IamPolicyConditions,
  IamRoleBody,
  IamRoleCreateBody,
  IamRoleDetailBody,
  IamRoleUpdateBody,
} from './generated/types.gen'

function csrfHeaders() {
  return {
    'X-CSRF-Token': readCookie('XSRF-TOKEN') ?? '',
  }
}

export async function fetchTenantIamActionCatalog(tenantSlug: string): Promise<IamActionCatalogItemBody[]> {
  const data = await listTenantIamActionCatalog({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamActionCatalogItemBody[] | null }

  return data.items ?? []
}

export async function fetchTenantIamAccessBoundaries(tenantSlug: string): Promise<IamAccessBoundaryBody[]> {
  const data = await listTenantIamAccessBoundaries({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamAccessBoundaryBody[] | null }

  return data.items ?? []
}

export async function fetchTenantIamAccessBoundary(
  tenantSlug: string,
  boundaryPublicId: string,
): Promise<IamAccessBoundaryBody> {
  return getTenantIamAccessBoundary({
    path: { tenantSlug, boundaryPublicId },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamAccessBoundaryBody>
}

export async function createTenantIamAccessBoundaryItem(
  tenantSlug: string,
  body: IamAccessBoundaryWriteBodyWritable,
): Promise<IamAccessBoundaryBody> {
  return createTenantIamAccessBoundary({
    headers: csrfHeaders(),
    path: { tenantSlug },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamAccessBoundaryBody>
}

export async function updateTenantIamAccessBoundaryItem(
  tenantSlug: string,
  boundaryPublicId: string,
  body: IamAccessBoundaryWriteBodyWritable,
): Promise<IamAccessBoundaryBody> {
  return updateTenantIamAccessBoundary({
    headers: csrfHeaders(),
    path: { tenantSlug, boundaryPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamAccessBoundaryBody>
}

export async function deleteTenantIamAccessBoundaryItem(
  tenantSlug: string,
  boundaryPublicId: string,
): Promise<void> {
  await deleteTenantIamAccessBoundary({
    headers: csrfHeaders(),
    path: { tenantSlug, boundaryPublicId },
    throwOnError: true,
  })
}

export type IamTenantSummary = {
  groups: IamGroupBody[]
  tenantBindings: IamGroupBindingBody[]
  driveBindings: IamGroupDriveBindingBody[]
  dataAccessBindings: IamGroupDataAccessBindingBody[]
  joinRequests: IamGroupJoinRequestBody[]
}

export type IamGroupDetail = {
  group: IamGroupBody
  tenantBindings: IamGroupBindingBody[]
  driveBindings: IamGroupDriveBindingBody[]
  dataAccessBindings: IamGroupDataAccessBindingBody[]
  joinRequests: IamGroupJoinRequestBody[]
  members: IamGroupMemberBody[]
  owners: IamGroupMemberBody[]
}

export async function fetchTenantIamRoles(tenantSlug: string): Promise<IamRoleBody[]> {
  const data = await listTenantIamRoles({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamRoleBody[] | null }

  return data.items ?? []
}

export async function createTenantIamRoleItem(
  tenantSlug: string,
  body: IamRoleCreateBody,
): Promise<IamRoleDetailBody> {
  return createTenantIamRole({
    headers: csrfHeaders(),
    path: { tenantSlug },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamRoleDetailBody>
}

export async function fetchTenantIamRoleDetail(
  tenantSlug: string,
  rolePublicId: string,
): Promise<IamRoleDetailBody> {
  return getTenantIamRole({
    path: { tenantSlug, rolePublicId },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamRoleDetailBody>
}

export async function updateTenantIamRoleItem(
  tenantSlug: string,
  rolePublicId: string,
  body: IamRoleUpdateBody,
): Promise<IamRoleDetailBody> {
  return updateTenantIamRole({
    headers: csrfHeaders(),
    path: { tenantSlug, rolePublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamRoleDetailBody>
}

export async function archiveTenantIamRoleItem(
  tenantSlug: string,
  rolePublicId: string,
): Promise<void> {
  await archiveTenantIamRole({
    headers: csrfHeaders(),
    path: { tenantSlug, rolePublicId },
    throwOnError: true,
  })
}

export type IamGroupPermissionKind = 'tenant_role' | 'drive' | 'data_access'

export type IamGroupPermissionRow = {
  key: string
  kind: IamGroupPermissionKind
  publicId: string
  policyName: string
  target: string
  scopeType: string
  roleCode: string
  status: string
  updatedAt: string
  expiresAt?: string
  conditions?: IamPolicyConditions
}

export function iamGroupPermissionRows(detail: IamGroupDetail): IamGroupPermissionRow[] {
  return [
    ...detail.tenantBindings.filter(isCurrentBinding).map((binding) => ({
      key: `tenant_role:${binding.publicId}`,
      kind: 'tenant_role' as const,
      publicId: binding.publicId,
      policyName: binding.roleCode,
      target: binding.scopeTenantDisplayName || binding.scopeTenantSlug || binding.scopeType,
      scopeType: binding.scopeType,
      roleCode: binding.roleCode,
      status: binding.status,
      updatedAt: binding.updatedAt,
      expiresAt: binding.expiresAt,
      conditions: binding.conditions,
    })),
    ...detail.driveBindings.filter(isCurrentBinding).map((binding) => ({
      key: `drive:${binding.publicId}`,
      kind: 'drive' as const,
      publicId: binding.publicId,
      policyName: `Drive ${binding.roleCode}`,
      target: binding.resourceName || binding.resourcePublicId,
      scopeType: binding.scopeType,
      roleCode: binding.roleCode,
      status: binding.status,
      updatedAt: binding.updatedAt,
      expiresAt: binding.expiresAt,
      conditions: binding.conditions,
    })),
    ...detail.dataAccessBindings.filter(isCurrentBinding).map((binding) => ({
      key: `data_access:${binding.publicId}`,
      kind: 'data_access' as const,
      publicId: binding.publicId,
      policyName: `Data ${binding.roleCode}`,
      target: binding.resourceName || binding.resourcePublicId || binding.scopeType,
      scopeType: binding.scopeType,
      roleCode: binding.roleCode,
      status: binding.status,
      updatedAt: binding.updatedAt,
      expiresAt: binding.expiresAt,
      conditions: binding.conditions,
    })),
  ]
}

function isCurrentBinding(binding: { status: string }) {
  return binding.status !== 'revoked'
}

export type EffectivePermissionCheckQuery = {
  checkTenantSlug?: string
  checkResourceType?: string
  checkResourcePublicId?: string
  checkAction?: string
}

export async function fetchPlatformEffectivePermissions(userPublicId: string, check?: EffectivePermissionCheckQuery): Promise<EffectivePermissionReportBody> {
  return getPlatformEffectivePermissions({
    path: { userPublicId },
    query: check,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<EffectivePermissionReportBody>
}

export async function fetchTenantEffectivePermissions(
  tenantSlug: string,
  userPublicId: string,
  check?: EffectivePermissionCheckQuery,
): Promise<EffectivePermissionReportBody> {
  return getTenantEffectivePermissions({
    path: { tenantSlug, userPublicId },
    query: check,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<EffectivePermissionReportBody>
}

export async function fetchTenantIamGroups(tenantSlug: string): Promise<IamGroupBody[]> {
  const data = await listTenantIamGroups({
    path: { tenantSlug },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupBody[] | null }

  return data.items ?? []
}

export async function createTenantIamGroupItem(
  tenantSlug: string,
  body: IamGroupCreateBody,
): Promise<IamGroupBody> {
  return createTenantIamGroup({
    headers: csrfHeaders(),
    path: { tenantSlug },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupBody>
}

export async function archiveTenantIamGroupItem(
  tenantSlug: string,
  groupPublicId: string,
): Promise<void> {
  await archiveTenantIamGroup({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId },
    throwOnError: true,
  })
}

export async function updateTenantIamGroupItem(
  tenantSlug: string,
  groupPublicId: string,
  body: IamGroupUpdateBodyWritable,
): Promise<IamGroupBody> {
  return updateTenantIamGroup({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupBody>
}

export async function fetchTenantIamGroupDetail(
  tenantSlug: string,
  groupPublicId: string,
): Promise<IamGroupDetail> {
  const [
    group,
    tenantBindings,
    driveBindings,
    dataAccessBindings,
    joinRequests,
    members,
    owners,
  ] = await Promise.all([
    getTenantIamGroup({
      path: { tenantSlug, groupPublicId },
      responseStyle: 'data',
      throwOnError: true,
    }) as unknown as Promise<IamGroupBody>,
    listTenantIamGroupBindings({
      path: { tenantSlug, groupPublicId },
      responseStyle: 'data',
      throwOnError: true,
    }).then((data) => ((data as unknown as { items: IamGroupBindingBody[] | null }).items ?? [])),
    listTenantIamGroupDriveBindings({
      path: { tenantSlug, groupPublicId },
      responseStyle: 'data',
      throwOnError: true,
    }).then((data) => ((data as unknown as { items: IamGroupDriveBindingBody[] | null }).items ?? [])),
    listTenantIamGroupDataAccessBindings({
      path: { tenantSlug, groupPublicId },
      responseStyle: 'data',
      throwOnError: true,
    }).then((data) => ((data as unknown as { items: IamGroupDataAccessBindingBody[] | null }).items ?? [])),
    listTenantIamGroupJoinRequests({
      path: { tenantSlug, groupPublicId },
      responseStyle: 'data',
      throwOnError: true,
    }).then((data) => ((data as unknown as { items: IamGroupJoinRequestBody[] | null }).items ?? [])),
    listTenantIamGroupMembers({
      path: { tenantSlug, groupPublicId },
      responseStyle: 'data',
      throwOnError: true,
    }).then((data) => ((data as unknown as { items: IamGroupMemberBody[] | null }).items ?? [])),
    listTenantIamGroupOwners({
      path: { tenantSlug, groupPublicId },
      responseStyle: 'data',
      throwOnError: true,
    }).then((data) => ((data as unknown as { items: IamGroupMemberBody[] | null }).items ?? [])),
  ])

  return {
    group,
    tenantBindings,
    driveBindings,
    dataAccessBindings,
    joinRequests,
    members,
    owners,
  }
}

export async function addTenantIamGroupMemberItem(
  tenantSlug: string,
  groupPublicId: string,
  body: IamGroupPrincipalWriteBody,
): Promise<void> {
  await addTenantIamGroupMember({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId },
    body,
    throwOnError: true,
  })
}

export async function removeTenantIamGroupMemberItem(
  tenantSlug: string,
  groupPublicId: string,
  userPublicId: string,
): Promise<void> {
  await removeTenantIamGroupMember({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId, userPublicId },
    throwOnError: true,
  })
}

export async function updateTenantIamGroupMemberExpiryItem(
  tenantSlug: string,
  groupPublicId: string,
  userPublicId: string,
  body: IamGroupPrincipalExpiryBodyWritable,
): Promise<IamGroupMemberBody> {
  return updateTenantIamGroupMemberExpiry({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId, userPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupMemberBody>
}

export async function addTenantIamGroupOwnerItem(
  tenantSlug: string,
  groupPublicId: string,
  body: IamGroupPrincipalWriteBody,
): Promise<void> {
  await addTenantIamGroupOwner({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId },
    body,
    throwOnError: true,
  })
}

export async function removeTenantIamGroupOwnerItem(
  tenantSlug: string,
  groupPublicId: string,
  userPublicId: string,
): Promise<void> {
  await removeTenantIamGroupOwner({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId, userPublicId },
    throwOnError: true,
  })
}

export async function replaceTenantIamGroupTenantRoleBindings(
  tenantSlug: string,
  groupPublicId: string,
  items: IamGroupBindingWriteBody[],
): Promise<IamGroupBindingBody[]> {
  const data = await replaceTenantIamGroupBindings({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId },
    body: { items },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupBindingBody[] | null }

  return data.items ?? []
}

export async function deleteTenantIamGroupTenantRoleBinding(
  tenantSlug: string,
  groupPublicId: string,
  bindingPublicId: string,
): Promise<void> {
  await deleteTenantIamGroupBinding({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId, bindingPublicId },
    throwOnError: true,
  })
}

export async function createTenantIamGroupDriveBindingItem(
  tenantSlug: string,
  groupPublicId: string,
  body: IamGroupDriveBindingCreateBody,
): Promise<IamGroupDriveBindingBody> {
  return createTenantIamGroupDriveBinding({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupDriveBindingBody>
}

export async function deleteTenantIamGroupDriveBindingItem(
  tenantSlug: string,
  groupPublicId: string,
  bindingPublicId: string,
): Promise<void> {
  await deleteTenantIamGroupDriveBinding({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId, bindingPublicId },
    throwOnError: true,
  })
}

export async function createTenantIamGroupDataAccessBindingItem(
  tenantSlug: string,
  groupPublicId: string,
  body: IamGroupDataAccessBindingCreateBody,
): Promise<IamGroupDataAccessBindingBody> {
  return createTenantIamGroupDataAccessBinding({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupDataAccessBindingBody>
}

export async function deleteTenantIamGroupDataAccessBindingItem(
  tenantSlug: string,
  groupPublicId: string,
  bindingPublicId: string,
): Promise<void> {
  await deleteTenantIamGroupDataAccessBinding({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId, bindingPublicId },
    throwOnError: true,
  })
}

export async function approveTenantIamGroupJoinRequestItem(
  tenantSlug: string,
  groupPublicId: string,
  requestPublicId: string,
  body: IamGroupJoinRequestDecisionBodyWritable,
): Promise<IamGroupJoinRequestBody> {
  return approveTenantIamGroupJoinRequest({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId, requestPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupJoinRequestBody>
}

export async function rejectTenantIamGroupJoinRequestItem(
  tenantSlug: string,
  groupPublicId: string,
  requestPublicId: string,
  body: IamGroupJoinRequestDecisionBodyWritable,
): Promise<IamGroupJoinRequestBody> {
  return rejectTenantIamGroupJoinRequest({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId, requestPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupJoinRequestBody>
}

export async function createTenantIamGroupJoinRequestItem(
  tenantSlug: string,
  groupPublicId: string,
  body: IamGroupJoinRequestCreateBodyWritable,
): Promise<IamGroupJoinRequestBody> {
  return createTenantIamGroupJoinRequest({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupJoinRequestBody>
}

export async function cancelTenantIamGroupJoinRequestItem(
  tenantSlug: string,
  groupPublicId: string,
  requestPublicId: string,
): Promise<IamGroupJoinRequestBody> {
  return cancelTenantIamGroupJoinRequest({
    headers: csrfHeaders(),
    path: { tenantSlug, groupPublicId, requestPublicId },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupJoinRequestBody>
}

export async function fetchMyTenantIamGroupJoinRequests(
  tenantSlug: string,
  status: 'all' | 'pending' | 'approved' | 'rejected' | 'cancelled' = 'all',
  limit = 100,
): Promise<IamGroupJoinRequestBody[]> {
  const data = await listMyTenantIamGroupJoinRequests({
    path: { tenantSlug },
    query: { status, limit },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupJoinRequestBody[] | null }
  return data.items ?? []
}

export async function fetchIamTenantSummary(tenantSlug: string): Promise<IamTenantSummary> {
  const groups = await fetchTenantIamGroups(tenantSlug)
  const nested = await Promise.all(groups.map(async (group) => {
    const groupPublicId = group.publicId
    const [tenantBindings, driveBindings, dataAccessBindings, joinRequests] = await Promise.all([
      listTenantIamGroupBindings({
        path: { tenantSlug, groupPublicId },
        responseStyle: 'data',
        throwOnError: true,
      }).then((data) => ((data as unknown as { items: IamGroupBindingBody[] | null }).items ?? [])),
      listTenantIamGroupDriveBindings({
        path: { tenantSlug, groupPublicId },
        responseStyle: 'data',
        throwOnError: true,
      }).then((data) => ((data as unknown as { items: IamGroupDriveBindingBody[] | null }).items ?? [])),
      listTenantIamGroupDataAccessBindings({
        path: { tenantSlug, groupPublicId },
        responseStyle: 'data',
        throwOnError: true,
      }).then((data) => ((data as unknown as { items: IamGroupDataAccessBindingBody[] | null }).items ?? [])),
      listTenantIamGroupJoinRequests({
        path: { tenantSlug, groupPublicId },
        responseStyle: 'data',
        throwOnError: true,
      }).then((data) => ((data as unknown as { items: IamGroupJoinRequestBody[] | null }).items ?? [])),
    ])

    return {
      tenantBindings,
      driveBindings,
      dataAccessBindings,
      joinRequests,
    }
  }))

  return {
    groups,
    tenantBindings: nested.flatMap((item) => item.tenantBindings),
    driveBindings: nested.flatMap((item) => item.driveBindings),
    dataAccessBindings: nested.flatMap((item) => item.dataAccessBindings),
    joinRequests: nested.flatMap((item) => item.joinRequests),
  }
}
