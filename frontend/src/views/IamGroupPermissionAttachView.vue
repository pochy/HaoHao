<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, RefreshCw, ShieldPlus } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import { fetchDataPipelines } from '../api/data-pipelines'
import { fetchDatasetWorkTables, fetchDatasets } from '../api/datasets'
import { fetchDriveItems, fetchDriveWorkspaces, searchDriveItemsByKeyword } from '../api/drive'
import {
  createTenantIamGroupDataAccessBindingItem,
  createTenantIamGroupDriveBindingItem,
  fetchTenantIamActionCatalog,
  fetchTenantIamGroupDetail,
  iamGroupPermissionRows,
  replaceTenantIamGroupTenantRoleBindings,
  type IamGroupDetail,
} from '../api/iam'
import type {
  DriveItemBody,
  DriveWorkspaceBody,
  IamActionCatalogItemBody,
  IamGroupDataAccessBindingCreateBody,
  IamGroupDriveBindingCreateBody,
  IamPolicyConditions,
} from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import IamHelpIconButton from '../components/IamHelpIconButton.vue'
import IamImpactSummary from '../components/IamImpactSummary.vue'
import IamPolicyConditionsEditor from '../components/IamPolicyConditionsEditor.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'

type AttachType = 'tenant_role' | 'drive' | 'data_access'
type DriveScopeType = IamGroupDriveBindingCreateBody['scopeType']
type DriveRoleCode = IamGroupDriveBindingCreateBody['roleCode']
type DataScopeType = IamGroupDataAccessBindingCreateBody['scopeType']
type DataRoleCode = IamGroupDataAccessBindingCreateBody['roleCode']

type AttachCandidate = {
  key: string
  type: AttachType
  policyName: string
  target: string
  scopeType: string
  roleCode: string
  attached: boolean
  driveBody?: IamGroupDriveBindingCreateBody
  dataAccessBody?: IamGroupDataAccessBindingCreateBody
}

const tenantRoleOptions = [
  'tenant_admin',
  'tenant_user',
  'tenant_viewer',
  'tenant_contractor',
  'docs_reader',
  'todo_user',
  'data_pipeline_user',
  'customer_signal_user',
]
const fallbackDriveRoleOptions: DriveRoleCode[] = ['viewer', 'editor', 'owner']
const fallbackDataRoleOptions: DataRoleCode[] = [
  'can_view',
  'can_query',
  'can_export',
  'can_run',
  'can_manage_permissions',
  'can_create_dataset',
  'can_create_work_table',
  'can_create_pipeline',
]

const route = useRoute()
const router = useRouter()
const { n, t } = useI18n()
const { activeTenant, hasAccess, loadIamAccess } = useIamAccess()

const detail = ref<IamGroupDetail | null>(null)
const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const actionCatalog = ref<IamActionCatalogItemBody[]>([])
const attachType = ref<AttachType>('tenant_role')
const search = ref('')
const selectedKeys = ref<string[]>([])
const driveScopeType = ref<DriveScopeType>('drive_workspace')
const driveRoleCode = ref<DriveRoleCode>('viewer')
const driveManualPublicId = ref('')
const driveItems = ref<DriveItemBody[]>([])
const driveWorkspaces = ref<DriveWorkspaceBody[]>([])
const dataScopeType = ref<DataScopeType>('dataset')
const dataRoleCode = ref<DataRoleCode>('can_view')
const dataManualPublicId = ref('')
const bindingConditions = ref<IamPolicyConditions | undefined>(undefined)
const datasets = ref<Array<{ publicId: string, name: string, status: string }>>([])
const workTables = ref<Array<{ publicId?: string, displayName: string, table: string, status: string }>>([])
const pipelines = ref<Array<{ publicId: string, name: string, status: string }>>([])

const groupPublicId = computed(() => String(route.params.groupPublicId ?? ''))
const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const group = computed(() => detail.value?.group ?? null)
const currentPermissions = computed(() => (detail.value ? iamGroupPermissionRows(detail.value) : []))
const selectedCandidates = computed(() => availableCandidates.value.filter((candidate) => selectedKeys.value.includes(candidate.key)))
const activeTenantRoleCodes = computed(() => new Set(
  detail.value?.tenantBindings
    .filter((binding) => binding.status !== 'revoked')
    .map((binding) => binding.roleCode) ?? [],
))
const activeDriveKeys = computed(() => new Set(
  detail.value?.driveBindings
    .filter((binding) => binding.status !== 'revoked')
    .map((binding) => driveAttachKey(binding.scopeType, binding.roleCode, binding.resourcePublicId)) ?? [],
))
const activeDataAccessKeys = computed(() => new Set(
  detail.value?.dataAccessBindings
    .filter((binding) => binding.status !== 'revoked')
    .map((binding) => dataAccessAttachKey(binding.scopeType, binding.roleCode, binding.resourcePublicId ?? '')) ?? [],
))
const driveRoleOptions = computed<DriveRoleCode[]>(() => {
  const roles = uniqueCatalogRoleCodes('drive', driveScopeType.value) as DriveRoleCode[]
  return roles.length > 0 ? roles : fallbackDriveRoleOptions
})
const dataRoleOptions = computed<DataRoleCode[]>(() => {
  const roles = uniqueCatalogRoleCodes('data_access', dataScopeType.value) as DataRoleCode[]
  return roles.length > 0 ? roles : fallbackDataRoleOptions
})
const availableCandidates = computed<AttachCandidate[]>(() => {
  if (attachType.value === 'tenant_role') {
    return tenantRoleOptions.map((roleCode) => ({
      key: `tenant_role:${roleCode}`,
      type: 'tenant_role',
      policyName: roleCode,
      target: activeTenant.value ? `${activeTenant.value.displayName} / ${activeTenant.value.slug}` : t('common.none'),
      scopeType: 'tenant',
      roleCode,
      attached: activeTenantRoleCodes.value.has(roleCode),
    }))
  }

  if (attachType.value === 'drive') {
    return driveCandidates()
  }

  return dataAccessCandidates()
})
const filteredCandidates = computed(() => {
  const needle = search.value.trim().toLowerCase()
  if (!needle) {
    return availableCandidates.value
  }
  return availableCandidates.value.filter((candidate) => [
    candidate.policyName,
    candidate.target,
    candidate.scopeType,
    candidate.roleCode,
  ].some((value) => value.toLowerCase().includes(needle)))
})
const canAttach = computed(() => (
  selectedCandidates.value.some((candidate) => !candidate.attached)
  && !saving.value
))
const impactItems = computed(() => {
  const selected = selectedCandidates.value.filter((candidate) => !candidate.attached)
  const highRisk = selected.filter((candidate) => (
    candidate.roleCode.includes('admin')
    || candidate.roleCode.includes('owner')
    || candidate.roleCode.includes('export')
    || candidate.roleCode.includes('manage')
  )).length

  return [
    { label: t('iamGroups.impact.items.selected'), value: n(selected.length, 'integer') },
    { label: t('iamGroups.impact.items.permissionType'), value: t(`iamGroups.permissionKinds.${attachType.value === 'tenant_role' ? 'tenantRole' : attachType.value === 'drive' ? 'drive' : 'dataAccess'}`) },
    {
      label: t('iamGroups.impact.items.highRisk'),
      value: n(highRisk, 'integer'),
      tone: highRisk > 0 ? 'warning' as const : 'neutral' as const,
    },
  ]
})

watch([attachType, driveScopeType, dataScopeType], () => {
  selectedKeys.value = []
})

watch([driveScopeType, search], () => {
  if (attachType.value === 'drive') {
    void loadDriveCandidates()
  }
})

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''

  try {
    await loadIamAccess()
    if (!activeTenantSlug.value || !hasAccess.value || !groupPublicId.value) {
      detail.value = null
      return
    }

    const [groupDetail] = await Promise.all([
      fetchTenantIamGroupDetail(activeTenantSlug.value, groupPublicId.value),
      loadCandidateSources(),
    ])
    detail.value = groupDetail
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function loadCandidateSources() {
  const [catalogItems, workspaceItems, datasetItems, workTableItems, pipelineResult] = await Promise.all([
    fetchTenantIamActionCatalog(activeTenantSlug.value).catch(() => []),
    fetchDriveWorkspaces().catch(() => []),
    fetchDatasets().catch(() => []),
    fetchDatasetWorkTables().catch(() => []),
    fetchDataPipelines({ limit: 100 }).catch(() => ({ items: [], nextCursor: '' })),
  ])
  actionCatalog.value = catalogItems
  driveWorkspaces.value = workspaceItems
  datasets.value = datasetItems
  workTables.value = workTableItems
  pipelines.value = pipelineResult.items
  await loadDriveCandidates()
}

function uniqueCatalogRoleCodes(kind: string, scopeType: string) {
  return Array.from(new Set(actionCatalog.value
    .filter((item) => item.iamBindingKind === kind && item.scopeType === scopeType && item.iamRoleCode)
    .map((item) => item.iamRoleCode as string)))
}

async function loadDriveCandidates() {
  if (driveScopeType.value === 'drive_workspace') {
    driveItems.value = []
    return
  }
  try {
    const type = driveScopeType.value === 'drive_file' ? 'file' : 'folder'
    driveItems.value = search.value.trim()
      ? await searchDriveItemsByKeyword(search.value.trim(), '', { type })
      : await fetchDriveItems('', '', { type, sort: 'updated_at', direction: 'desc' })
  } catch {
    driveItems.value = []
  }
}

async function attachSelected() {
  if (!activeTenantSlug.value || !groupPublicId.value || !canAttach.value) {
    return
  }

  saving.value = true
  errorMessage.value = ''
  try {
    const items = selectedCandidates.value.filter((candidate) => !candidate.attached)
    const tenantRoles = items.filter((candidate) => candidate.type === 'tenant_role')
    if (tenantRoles.length > 0) {
      const currentTenantBindings = detail.value?.tenantBindings.filter((binding) => binding.status !== 'revoked') ?? []
      const roleCodes = new Set([
        ...currentTenantBindings.map((binding) => binding.roleCode),
        ...tenantRoles.map((candidate) => candidate.roleCode),
      ])
      await replaceTenantIamGroupTenantRoleBindings(
        activeTenantSlug.value,
        groupPublicId.value,
        Array.from(roleCodes).map((roleCode) => {
          const current = currentTenantBindings.find((binding) => binding.roleCode === roleCode)
          return {
            roleCode,
            expiresAt: current?.expiresAt,
            conditions: tenantRoles.some((item) => item.roleCode === roleCode) ? bindingConditions.value : current?.conditions,
          }
        }),
      )
    }

    await Promise.all(items
      .filter((candidate) => candidate.type === 'drive' && candidate.driveBody)
      .map((candidate) => createTenantIamGroupDriveBindingItem(activeTenantSlug.value, groupPublicId.value, candidate.driveBody!)))

    await Promise.all(items
      .filter((candidate) => candidate.type === 'data_access' && candidate.dataAccessBody)
      .map((candidate) => createTenantIamGroupDataAccessBindingItem(activeTenantSlug.value, groupPublicId.value, candidate.dataAccessBody!)))

    await router.push(`/iam/groups/${groupPublicId.value}`)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

function driveCandidates(): AttachCandidate[] {
  const rows: AttachCandidate[] = []
  if (driveScopeType.value === 'drive_workspace') {
    rows.push(...driveWorkspaces.value.map((workspace) => driveCandidate(
      workspace.publicId,
      workspace.name,
      'drive_workspace',
      driveRoleCode.value,
    )))
  } else {
    for (const item of driveItems.value) {
      const ref = driveItemRef(item)
      if (ref) {
        rows.push(driveCandidate(ref.publicId, ref.name, ref.scopeType, driveRoleCode.value))
      }
    }
  }

  const manual = driveManualPublicId.value.trim()
  if (manual) {
    rows.unshift(driveCandidate(manual, manual, driveScopeType.value, driveRoleCode.value))
  }

  return rows
}

function dataAccessCandidates(): AttachCandidate[] {
  if (dataScopeType.value === 'data_scope') {
    return [dataAccessCandidate('', t('iamGroups.dataScopeTenant'), 'data_scope', dataRoleCode.value)]
  }

  const rows = dataScopeType.value === 'dataset'
    ? datasets.value.map((dataset) => dataAccessCandidate(dataset.publicId, dataset.name, 'dataset', dataRoleCode.value))
    : dataScopeType.value === 'work_table'
      ? workTables.value
        .filter((table) => table.publicId)
        .map((table) => dataAccessCandidate(table.publicId ?? '', table.displayName || table.table, 'work_table', dataRoleCode.value))
      : pipelines.value.map((pipeline) => dataAccessCandidate(pipeline.publicId, pipeline.name, 'data_pipeline', dataRoleCode.value))

  const manual = dataManualPublicId.value.trim()
  if (manual) {
    rows.unshift(dataAccessCandidate(manual, manual, dataScopeType.value, dataRoleCode.value))
  }
  return rows
}

function driveCandidate(resourcePublicId: string, target: string, scopeType: DriveScopeType, roleCode: DriveRoleCode): AttachCandidate {
  const key = driveAttachKey(scopeType, roleCode, resourcePublicId)
  return {
    key,
    type: 'drive',
    policyName: `Drive ${roleCode}`,
    target,
    scopeType,
    roleCode,
    attached: activeDriveKeys.value.has(key),
    driveBody: { resourcePublicId, scopeType, roleCode, conditions: bindingConditions.value },
  }
}

function dataAccessCandidate(resourcePublicId: string, target: string, scopeType: DataScopeType, roleCode: DataRoleCode): AttachCandidate {
  const key = dataAccessAttachKey(scopeType, roleCode, resourcePublicId)
  return {
    key,
    type: 'data_access',
    policyName: `Data ${roleCode}`,
    target,
    scopeType,
    roleCode,
    attached: activeDataAccessKeys.value.has(key),
    dataAccessBody: {
      ...(resourcePublicId ? { resourcePublicId } : {}),
      scopeType,
      roleCode,
      conditions: bindingConditions.value,
    },
  }
}

function driveItemRef(item: DriveItemBody) {
  if (item.type === 'file' && item.file) {
    return {
      publicId: item.file.publicId,
      name: item.file.originalFilename,
      scopeType: 'drive_file' as const,
    }
  }
  if (item.type === 'folder' && item.folder) {
    return {
      publicId: item.folder.publicId,
      name: item.folder.name,
      scopeType: 'drive_folder' as const,
    }
  }
  return null
}

function driveAttachKey(scopeType: string, roleCode: string, resourcePublicId: string) {
  return `drive:${scopeType}:${roleCode}:${resourcePublicId}`
}

function dataAccessAttachKey(scopeType: string, roleCode: string, resourcePublicId: string) {
  return `data_access:${scopeType}:${roleCode}:${resourcePublicId}`
}

</script>

<template>
  <AdminAccessDenied
    v-if="!loading && !hasAccess"
    :title="t('iamGroups.accessDeniedTitle')"
    :message="t('iamGroups.accessDeniedMessage')"
    role-label="platform_system_superadmin / platform_system_admin / tenant_admin"
  />

  <section v-else class="stack iam-page">
    <PageHeader
      :eyebrow="t('iamGroups.eyebrow')"
      :title="t('iamGroups.attachTitle', { group: group?.displayName || group?.name || t('iamGroups.detailFallbackTitle') })"
      :description="activeTenant ? t('iamGroups.attachDescription', { tenant: `${activeTenant.displayName} / ${activeTenant.slug}` }) : t('iamGroups.noActiveTenant')"
    >
      <template #actions>
        <RouterLink class="secondary-button link-button" :to="`/iam/groups/${groupPublicId}`">
          <ArrowLeft :size="16" aria-hidden="true" />
          {{ t('iamGroups.backToGroup') }}
        </RouterLink>
      </template>
    </PageHeader>

    <p v-if="errorMessage" class="error-message">
      {{ errorMessage }}
    </p>

    <DataCard v-if="detail">
      <details class="iam-current-permissions">
        <summary>{{ t('iamGroups.currentPermissions', { count: n(currentPermissions.length, 'integer') }) }}</summary>
        <div v-if="currentPermissions.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">{{ t('iamGroups.columns.policy') }}</th>
                <th scope="col">{{ t('iamGroups.columns.type') }}</th>
                <th scope="col">{{ t('iamGroups.columns.resource') }}</th>
                <th scope="col">{{ t('iamGroups.columns.role') }}</th>
                <th scope="col">{{ t('common.status') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="permission in currentPermissions" :key="permission.key">
                <td class="monospace-cell">{{ permission.policyName }}</td>
                <td>{{ t(`iamGroups.permissionKinds.${permission.kind === 'tenant_role' ? 'tenantRole' : permission.kind === 'drive' ? 'drive' : 'dataAccess'}`) }}</td>
                <td>{{ permission.target }}</td>
                <td class="monospace-cell">{{ permission.roleCode }}</td>
                <td>
                  <StatusBadge :tone="permission.status === 'active' ? 'success' : 'warning'">
                    {{ permission.status }}
                  </StatusBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-else class="form-hint">
          {{ t('iamGroups.emptyPermissionsMessage') }}
        </p>
      </details>
    </DataCard>

    <DataCard :title="t('iamGroups.availablePermissionsTitle')" :subtitle="t('iamGroups.availablePermissionsSubtitle')">
      <div class="iam-permission-filter-grid">
        <label class="field">
          <span class="field-label">
            {{ t('iamGroups.fields.permissionType') }}
            <IamHelpIconButton topic-key="permissionBinding" />
          </span>
          <select v-model="attachType" class="field-input">
            <option value="tenant_role">{{ t('iamGroups.permissionKinds.tenantRole') }}</option>
            <option value="drive">{{ t('iamGroups.permissionKinds.drive') }}</option>
            <option value="data_access">{{ t('iamGroups.permissionKinds.dataAccess') }}</option>
          </select>
        </label>

        <label v-if="attachType === 'drive'" class="field">
          <span class="field-label">
            {{ t('iamGroups.columns.scope') }}
            <IamHelpIconButton topic-key="driveBinding" />
          </span>
          <select v-model="driveScopeType" class="field-input">
            <option value="drive_workspace">drive_workspace</option>
            <option value="drive_folder">drive_folder</option>
            <option value="drive_file">drive_file</option>
          </select>
        </label>

        <label v-if="attachType === 'drive'" class="field">
          <span class="field-label">{{ t('iamGroups.columns.role') }}</span>
          <select v-model="driveRoleCode" class="field-input">
            <option v-for="role in driveRoleOptions" :key="role" :value="role">{{ role }}</option>
          </select>
        </label>

        <label v-if="attachType === 'data_access'" class="field">
          <span class="field-label">
            {{ t('iamGroups.columns.scope') }}
            <IamHelpIconButton topic-key="dataAccessBinding" />
          </span>
          <select v-model="dataScopeType" class="field-input">
            <option value="data_scope">data_scope</option>
            <option value="dataset">dataset</option>
            <option value="work_table">work_table</option>
            <option value="data_pipeline">data_pipeline</option>
          </select>
        </label>

        <label v-if="attachType === 'data_access'" class="field">
          <span class="field-label">{{ t('iamGroups.columns.role') }}</span>
          <select v-model="dataRoleCode" class="field-input">
            <option v-for="role in dataRoleOptions" :key="role" :value="role">{{ role }}</option>
          </select>
        </label>

        <label class="field">
          <span class="field-label">{{ t('common.search') }}</span>
          <input v-model="search" class="field-input" autocomplete="off" :placeholder="t('iamGroups.searchPermissionsPlaceholder')">
        </label>

        <label v-if="attachType === 'drive'" class="field">
          <span class="field-label">{{ t('iamGroups.fields.manualPublicId') }}</span>
          <input v-model="driveManualPublicId" class="field-input" autocomplete="off">
        </label>

        <label v-if="attachType === 'data_access' && dataScopeType !== 'data_scope'" class="field">
          <span class="field-label">{{ t('iamGroups.fields.manualPublicId') }}</span>
          <input v-model="dataManualPublicId" class="field-input" autocomplete="off">
        </label>
      </div>

      <div class="iam-principal-toolbar">
        <IamHelpIconButton topic-key="policyCondition" />
      </div>
      <IamPolicyConditionsEditor v-model="bindingConditions" />

      <IamImpactSummary :title="t('iamGroups.impact.title')" :items="impactItems" />

      <div v-if="filteredCandidates.length > 0" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">
                <span class="sr-only">{{ t('common.apply') }}</span>
              </th>
              <th scope="col">{{ t('iamGroups.columns.policy') }}</th>
              <th scope="col">{{ t('iamGroups.columns.type') }}</th>
              <th scope="col">{{ t('iamGroups.columns.resource') }}</th>
              <th scope="col">{{ t('iamGroups.columns.scope') }}</th>
              <th scope="col">{{ t('iamGroups.columns.role') }}</th>
              <th scope="col">{{ t('common.status') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="candidate in filteredCandidates" :key="candidate.key">
              <td>
                <input v-model="selectedKeys" type="checkbox" :value="candidate.key" :disabled="candidate.attached">
              </td>
              <td class="monospace-cell">{{ candidate.policyName }}</td>
              <td>{{ candidate.type === 'tenant_role' ? t('iamGroups.permissionKinds.tenantRole') : candidate.type === 'drive' ? t('iamGroups.permissionKinds.drive') : t('iamGroups.permissionKinds.dataAccess') }}</td>
              <td>{{ candidate.target }}</td>
              <td class="monospace-cell">{{ candidate.scopeType }}</td>
              <td class="monospace-cell">{{ candidate.roleCode }}</td>
              <td>
                <StatusBadge :tone="candidate.attached ? 'success' : 'neutral'">
                  {{ candidate.attached ? t('iamGroups.attached') : t('iamGroups.available') }}
                </StatusBadge>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <EmptyState v-else :title="t('iamGroups.emptyAvailablePermissionsTitle')" :message="t('iamGroups.emptyAvailablePermissionsMessage')" />

      <div class="iam-form-actions">
        <button class="secondary-button" :disabled="loading" type="button" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('common.refreshing') : t('common.refresh') }}
        </button>
        <button class="primary-button" :disabled="!canAttach" type="button" @click="attachSelected">
          <ShieldPlus :size="16" aria-hidden="true" />
          {{ saving ? t('common.saving') : t('iamGroups.attachSelected') }}
        </button>
      </div>
    </DataCard>
  </section>
</template>
