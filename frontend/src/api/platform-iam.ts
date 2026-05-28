import { readCookie } from './client'
import {
  createPlatformIamGroup,
  getZitadelIdentityDrift,
  listPlatformIamGroupTenantPolicies,
  listPlatformIamGroups,
  listZitadelRoleMappings,
  listZitadelTenantIdentityMappings,
  repairZitadelIdentityDrift,
  replacePlatformIamGroupTenantPolicies,
  syncZitadelIdentity,
} from './generated/sdk.gen'
import type {
  ExternalRoleMappingBody,
  IamGroupBody,
  IamGroupCreateBodyWritable,
  IamGroupTenantPolicyBody,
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
