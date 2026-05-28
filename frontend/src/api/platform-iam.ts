import { readCookie } from './client'
import {
  addPlatformIamGroupMember,
  addPlatformIamGroupOwner,
  archivePlatformIamGroup,
  createPlatformIamGroupDataAccessBinding,
  createPlatformIamGroupDriveBinding,
  createZitadelRoleMapping,
  createZitadelTenantIdentityMapping,
  deletePlatformIamGroupBinding,
  deletePlatformIamGroupDataAccessBinding,
  deletePlatformIamGroupDriveBinding,
  createPlatformIamGroup,
  getZitadelIdentityDrift,
  importZitadelIamGroup,
  listPlatformIamGroupBindings,
  listPlatformIamGroupDataAccessBindings,
  listPlatformIamGroupDriveBindings,
  listPlatformIamGroupMembers,
  listPlatformIamGroupOwners,
  listPlatformIamGroupTenantPolicies,
  listPlatformIamGroups,
  listZitadelRoleMappings,
  listZitadelTenantIdentityMappings,
  repairZitadelIdentityDrift,
  replacePlatformIamGroupBindings,
  revokeZitadelRoleMapping,
  revokeZitadelTenantIdentityMapping,
  removePlatformIamGroupMember,
  removePlatformIamGroupOwner,
  replacePlatformIamGroupTenantPolicies,
  syncZitadelIdentity,
  updatePlatformIamGroup,
  updatePlatformIamGroupMemberExpiry,
} from './generated/sdk.gen'
import type {
  CreateZitadelRoleMappingBodyWritable,
  CreateZitadelTenantMappingBodyWritable,
  ExternalRoleMappingBody,
  IamGroupBindingBody,
  IamGroupBody,
  IamGroupCreateBodyWritable,
  IamGroupDataAccessBindingBody,
  IamGroupDriveBindingBody,
  IamGroupMemberBody,
  IamGroupPrincipalExpiryBodyWritable,
  IamGroupPrincipalWriteBodyWritable,
  IamGroupTenantPolicyBody,
  IamGroupUpdateBodyWritable,
  ImportZitadelGroupBodyWritable,
  PlatformIamGroupBindingReplaceBodyWritable,
  PlatformIamGroupDataAccessBindingCreateBodyWritable,
  PlatformIamGroupDriveBindingCreateBodyWritable,
  TenantIdentityMappingBody,
  ZitadelSyncOutputBody,
} from './generated/types.gen'

function csrfHeaders() {
  return {
    'X-CSRF-Token': readCookie('XSRF-TOKEN') ?? '',
  }
}

export async function fetchPlatformIamGroups(limit = 200): Promise<IamGroupBody[]> {
  const data = await listPlatformIamGroups({
    query: { limit },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupBody[] | null }
  return data.items ?? []
}

export async function createPlatformIamGroupItem(body: IamGroupCreateBodyWritable): Promise<IamGroupBody> {
  return createPlatformIamGroup({
    headers: csrfHeaders(),
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupBody>
}

export async function updatePlatformIamGroupItem(groupPublicId: string, body: IamGroupUpdateBodyWritable): Promise<IamGroupBody> {
  return updatePlatformIamGroup({
    headers: csrfHeaders(),
    path: { groupPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupBody>
}

export async function archivePlatformIamGroupItem(groupPublicId: string): Promise<void> {
  await archivePlatformIamGroup({
    headers: csrfHeaders(),
    path: { groupPublicId },
    throwOnError: true,
  })
}

export async function fetchPlatformIamGroupMembers(groupPublicId: string): Promise<IamGroupMemberBody[]> {
  const data = await listPlatformIamGroupMembers({
    path: { groupPublicId },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupMemberBody[] | null }
  return data.items ?? []
}

export async function addPlatformIamGroupMemberItem(groupPublicId: string, body: IamGroupPrincipalWriteBodyWritable): Promise<void> {
  await addPlatformIamGroupMember({
    headers: csrfHeaders(),
    path: { groupPublicId },
    body,
    throwOnError: true,
  })
}

export async function removePlatformIamGroupMemberItem(groupPublicId: string, userPublicId: string): Promise<void> {
  await removePlatformIamGroupMember({
    headers: csrfHeaders(),
    path: { groupPublicId, userPublicId },
    throwOnError: true,
  })
}

export async function updatePlatformIamGroupMemberExpiryItem(groupPublicId: string, userPublicId: string, body: IamGroupPrincipalExpiryBodyWritable): Promise<IamGroupMemberBody> {
  return updatePlatformIamGroupMemberExpiry({
    headers: csrfHeaders(),
    path: { groupPublicId, userPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupMemberBody>
}

export async function fetchPlatformIamGroupOwners(groupPublicId: string): Promise<IamGroupMemberBody[]> {
  const data = await listPlatformIamGroupOwners({
    path: { groupPublicId },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupMemberBody[] | null }
  return data.items ?? []
}

export async function addPlatformIamGroupOwnerItem(groupPublicId: string, body: IamGroupPrincipalWriteBodyWritable): Promise<void> {
  await addPlatformIamGroupOwner({
    headers: csrfHeaders(),
    path: { groupPublicId },
    body,
    throwOnError: true,
  })
}

export async function removePlatformIamGroupOwnerItem(groupPublicId: string, userPublicId: string): Promise<void> {
  await removePlatformIamGroupOwner({
    headers: csrfHeaders(),
    path: { groupPublicId, userPublicId },
    throwOnError: true,
  })
}

export async function fetchPlatformIamGroupTenantPolicies(groupPublicId: string): Promise<IamGroupTenantPolicyBody[]> {
  const data = await listPlatformIamGroupTenantPolicies({
    path: { groupPublicId },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupTenantPolicyBody[] | null }
  return data.items ?? []
}

export async function replacePlatformIamGroupTenantPolicyItems(groupPublicId: string, tenantSlugs: string[]): Promise<IamGroupTenantPolicyBody[]> {
  const data = await replacePlatformIamGroupTenantPolicies({
    headers: csrfHeaders(),
    path: { groupPublicId },
    body: { tenantSlugs },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupTenantPolicyBody[] | null }
  return data.items ?? []
}

export async function fetchPlatformIamGroupBindings(groupPublicId: string): Promise<IamGroupBindingBody[]> {
  const data = await listPlatformIamGroupBindings({
    path: { groupPublicId },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupBindingBody[] | null }
  return data.items ?? []
}

export async function replacePlatformIamGroupBindingItems(groupPublicId: string, body: PlatformIamGroupBindingReplaceBodyWritable): Promise<IamGroupBindingBody[]> {
  const data = await replacePlatformIamGroupBindings({
    headers: csrfHeaders(),
    path: { groupPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupBindingBody[] | null }
  return data.items ?? []
}

export async function deletePlatformIamGroupBindingItem(groupPublicId: string, bindingPublicId: string): Promise<void> {
  await deletePlatformIamGroupBinding({
    headers: csrfHeaders(),
    path: { groupPublicId, bindingPublicId },
    throwOnError: true,
  })
}

export async function fetchPlatformIamGroupDriveBindings(groupPublicId: string): Promise<IamGroupDriveBindingBody[]> {
  const data = await listPlatformIamGroupDriveBindings({
    path: { groupPublicId },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupDriveBindingBody[] | null }
  return data.items ?? []
}

export async function createPlatformIamGroupDriveBindingItem(groupPublicId: string, body: PlatformIamGroupDriveBindingCreateBodyWritable): Promise<IamGroupDriveBindingBody> {
  return createPlatformIamGroupDriveBinding({
    headers: csrfHeaders(),
    path: { groupPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupDriveBindingBody>
}

export async function deletePlatformIamGroupDriveBindingItem(groupPublicId: string, bindingPublicId: string): Promise<void> {
  await deletePlatformIamGroupDriveBinding({
    headers: csrfHeaders(),
    path: { groupPublicId, bindingPublicId },
    throwOnError: true,
  })
}

export async function fetchPlatformIamGroupDataAccessBindings(groupPublicId: string): Promise<IamGroupDataAccessBindingBody[]> {
  const data = await listPlatformIamGroupDataAccessBindings({
    path: { groupPublicId },
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: IamGroupDataAccessBindingBody[] | null }
  return data.items ?? []
}

export async function createPlatformIamGroupDataAccessBindingItem(groupPublicId: string, body: PlatformIamGroupDataAccessBindingCreateBodyWritable): Promise<IamGroupDataAccessBindingBody> {
  return createPlatformIamGroupDataAccessBinding({
    headers: csrfHeaders(),
    path: { groupPublicId },
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupDataAccessBindingBody>
}

export async function deletePlatformIamGroupDataAccessBindingItem(groupPublicId: string, bindingPublicId: string): Promise<void> {
  await deletePlatformIamGroupDataAccessBinding({
    headers: csrfHeaders(),
    path: { groupPublicId, bindingPublicId },
    throwOnError: true,
  })
}

export async function fetchZitadelIdentityDrift(): Promise<ZitadelSyncOutputBody> {
  return getZitadelIdentityDrift({
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<ZitadelSyncOutputBody>
}

export async function syncZitadelIdentityNow(): Promise<ZitadelSyncOutputBody> {
  return syncZitadelIdentity({
    headers: csrfHeaders(),
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<ZitadelSyncOutputBody>
}

export async function repairZitadelIdentityDriftNow(): Promise<ZitadelSyncOutputBody> {
  return repairZitadelIdentityDrift({
    headers: csrfHeaders(),
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<ZitadelSyncOutputBody>
}

export async function fetchZitadelRoleMappings(): Promise<ExternalRoleMappingBody[]> {
  const data = await listZitadelRoleMappings({
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: ExternalRoleMappingBody[] | null }
  return data.items ?? []
}

export async function fetchZitadelTenantMappings(): Promise<TenantIdentityMappingBody[]> {
  const data = await listZitadelTenantIdentityMappings({
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as { items: TenantIdentityMappingBody[] | null }
  return data.items ?? []
}

export async function createZitadelRoleMappingItem(body: CreateZitadelRoleMappingBodyWritable): Promise<ExternalRoleMappingBody> {
  return createZitadelRoleMapping({
    headers: csrfHeaders(),
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<ExternalRoleMappingBody>
}

export async function revokeZitadelRoleMappingItem(mappingPublicId: string): Promise<void> {
  await revokeZitadelRoleMapping({
    headers: csrfHeaders(),
    path: { mappingPublicId },
    throwOnError: true,
  })
}

export async function createZitadelTenantMappingItem(body: CreateZitadelTenantMappingBodyWritable): Promise<TenantIdentityMappingBody> {
  return createZitadelTenantIdentityMapping({
    headers: csrfHeaders(),
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<TenantIdentityMappingBody>
}

export async function revokeZitadelTenantMappingItem(mappingPublicId: string): Promise<void> {
  await revokeZitadelTenantIdentityMapping({
    headers: csrfHeaders(),
    path: { mappingPublicId },
    throwOnError: true,
  })
}

export async function importZitadelIamGroupItem(body: ImportZitadelGroupBodyWritable): Promise<IamGroupBody> {
  return importZitadelIamGroup({
    headers: csrfHeaders(),
    body,
    responseStyle: 'data',
    throwOnError: true,
  }) as unknown as Promise<IamGroupBody>
}
