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
type WizardStep = 'permission' | 'target' | 'conditions' | 'review'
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
const { n, t, te } = useI18n()
const { activeTenant, hasAccess, loadIamAccess } = useIamAccess()

const detail = ref<IamGroupDetail | null>(null)
const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const actionCatalog = ref<IamActionCatalogItemBody[]>([])
const currentStep = ref<WizardStep>('permission')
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
const wizardSteps: WizardStep[] = ['permission', 'target', 'conditions', 'review']

const groupPublicId = computed(() => String(route.params.groupPublicId ?? ''))
const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const group = computed(() => detail.value?.group ?? null)
const currentPermissions = computed(() => (detail.value ? iamGroupPermissionRows(detail.value) : []))
const selectedCandidates = computed(() => availableCandidates.value.filter((candidate) => selectedKeys.value.includes(candidate.key)))
const selectedGrantCount = computed(() => selectedCandidates.value.filter((candidate) => !candidate.attached).length)
const highRiskGrantCount = computed(() => selectedCandidates.value.filter((candidate) => (
  !candidate.attached
  && (
    candidate.roleCode.includes('admin')
    || candidate.roleCode.includes('owner')
    || candidate.roleCode.includes('export')
    || candidate.roleCode.includes('manage')
  )
)).length)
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
const currentStepIndex = computed(() => wizardSteps.indexOf(currentStep.value))
const canContinue = computed(() => {
  if (currentStep.value === 'permission') {
    return true
  }
  if (currentStep.value === 'target') {
    return selectedGrantCount.value > 0
  }
  if (currentStep.value === 'conditions') {
    return true
  }
  return canAttach.value
})
const catalogActionsForSelection = computed(() => {
  if (attachType.value === 'tenant_role') {
    return []
  }
  const kind = attachType.value === 'drive' ? 'drive' : 'data_access'
  const scopeType = attachType.value === 'drive' ? driveScopeType.value : dataScopeType.value
  const roleCode = attachType.value === 'drive' ? driveRoleCode.value : dataRoleCode.value
  return actionCatalog.value.filter((item) => (
    item.iamBindingKind === kind
    && item.scopeType === scopeType
    && item.iamRoleCode === roleCode
  ))
})
const highRiskCatalogActions = computed(() => catalogActionsForSelection.value.filter((item) => item.sensitivity === 'high_risk'))
const impactItems = computed(() => {
  return [
    { label: t('iamGroups.impact.items.selected'), value: n(selectedGrantCount.value, 'integer') },
    { label: t('iamGroups.impact.items.permissionType'), value: t(`iamGroups.permissionKinds.${attachType.value === 'tenant_role' ? 'tenantRole' : attachType.value === 'drive' ? 'drive' : 'dataAccess'}`) },
    {
      label: t('iamGroups.impact.items.highRisk'),
      value: n(highRiskGrantCount.value + highRiskCatalogActions.value.length, 'integer'),
      tone: highRiskGrantCount.value + highRiskCatalogActions.value.length > 0 ? 'warning' as const : 'neutral' as const,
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

function scopeTypeLabel(value: string) {
  const key = `iamGroups.scopeTypes.${value}`
  return te(key) ? t(key) : value
}

function statusLabel(value: string) {
  const key = `iamGroups.statuses.${value}`
  return te(key) ? t(key) : value
}

function stepNumber(step: WizardStep) {
  return wizardSteps.indexOf(step) + 1
}

function stepIsComplete(step: WizardStep) {
  if (step === 'permission') {
    return currentStepIndex.value > wizardSteps.indexOf(step)
  }
  if (step === 'target') {
    return selectedGrantCount.value > 0 && currentStepIndex.value > wizardSteps.indexOf(step)
  }
  if (step === 'conditions') {
    return currentStepIndex.value > wizardSteps.indexOf(step)
  }
  return false
}

function canOpenStep(step: WizardStep) {
  const targetIndex = wizardSteps.indexOf(step)
  if (targetIndex <= currentStepIndex.value) {
    return true
  }
  if (step === 'target') {
    return true
  }
  if (step === 'conditions') {
    return selectedGrantCount.value > 0
  }
  if (step === 'review') {
    return selectedGrantCount.value > 0
  }
  return false
}

function goToStep(step: WizardStep) {
  if (canOpenStep(step)) {
    currentStep.value = step
  }
}

function nextStep() {
  if (!canContinue.value) {
    return
  }
  const next = wizardSteps[currentStepIndex.value + 1]
  if (next) {
    currentStep.value = next
  }
}

function previousStep() {
  const previous = wizardSteps[currentStepIndex.value - 1]
  if (previous) {
    currentStep.value = previous
  }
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
                    {{ statusLabel(permission.status) }}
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
      <div class="iam-wizard-layout">
        <nav class="iam-stepper" :aria-label="t('iamGroups.wizard.title')">
          <button
            v-for="step in wizardSteps"
            :key="step"
            class="iam-stepper-item"
            :class="{ active: currentStep === step, complete: stepIsComplete(step) }"
            :disabled="!canOpenStep(step)"
            type="button"
            @click="goToStep(step)"
          >
            <span>{{ stepNumber(step) }}</span>
            {{ t(`iamGroups.wizard.steps.${step}`) }}
          </button>
        </nav>

        <div class="iam-wizard-main stack">
          <section v-if="currentStep === 'permission'" class="stack">
            <div class="section-heading-row">
              <div>
                <h3>{{ t('iamGroups.wizard.permissionTitle') }}</h3>
                <p class="form-hint">{{ t('iamGroups.wizard.permissionHint') }}</p>
              </div>
              <IamHelpIconButton topic-key="permissionBinding" />
            </div>

            <div class="iam-role-grid iam-policy-kind-grid">
              <button
                class="iam-choice-card"
                :class="{ active: attachType === 'tenant_role' }"
                :aria-pressed="attachType === 'tenant_role'"
                type="button"
                @click="attachType = 'tenant_role'"
              >
                <span>
                  <strong>{{ t('iamGroups.permissionKinds.tenantRole') }}</strong>
                  <small>{{ t('iamGroups.wizard.permissionKinds.tenantRole') }}</small>
                </span>
              </button>
              <button
                class="iam-choice-card"
                :class="{ active: attachType === 'drive' }"
                :aria-pressed="attachType === 'drive'"
                type="button"
                @click="attachType = 'drive'"
              >
                <span>
                  <strong>{{ t('iamGroups.permissionKinds.drive') }}</strong>
                  <small>{{ t('iamGroups.wizard.permissionKinds.drive') }}</small>
                </span>
              </button>
              <button
                class="iam-choice-card"
                :class="{ active: attachType === 'data_access' }"
                :aria-pressed="attachType === 'data_access'"
                type="button"
                @click="attachType = 'data_access'"
              >
                <span>
                  <strong>{{ t('iamGroups.permissionKinds.dataAccess') }}</strong>
                  <small>{{ t('iamGroups.wizard.permissionKinds.dataAccess') }}</small>
                </span>
              </button>
            </div>

            <div class="iam-next-preview">
              <div>
                <strong>{{ t('iamGroups.wizard.nextPreviewTitle') }}</strong>
                <span>{{ t(`iamGroups.wizard.nextPreview.${attachType}`) }}</span>
              </div>
              <div>
                <strong>{{ t('iamGroups.wizard.currentGroup') }}</strong>
                <span>{{ group?.displayName || group?.name || groupPublicId }}</span>
              </div>
            </div>
          </section>

          <section v-else-if="currentStep === 'target'" class="stack">
            <div class="section-heading-row">
              <div>
                <h3>{{ t('iamGroups.wizard.targetTitle') }}</h3>
                <p class="form-hint">{{ t('iamGroups.wizard.targetHint') }}</p>
              </div>
              <IamHelpIconButton :topic-key="attachType === 'drive' ? 'driveBinding' : attachType === 'data_access' ? 'dataAccessBinding' : 'permissionBinding'" />
            </div>

            <div class="iam-permission-filter-grid">
              <label v-if="attachType === 'drive'" class="field">
                <span class="field-label">{{ t('iamGroups.columns.scope') }}</span>
                <select v-model="driveScopeType" class="field-input">
                  <option value="drive_workspace">{{ t('iamGroups.scopeTypes.drive_workspace') }}</option>
                  <option value="drive_folder">{{ t('iamGroups.scopeTypes.drive_folder') }}</option>
                  <option value="drive_file">{{ t('iamGroups.scopeTypes.drive_file') }}</option>
                </select>
              </label>

              <label v-if="attachType === 'drive'" class="field">
                <span class="field-label">{{ t('iamGroups.columns.role') }}</span>
                <select v-model="driveRoleCode" class="field-input">
                  <option v-for="role in driveRoleOptions" :key="role" :value="role">{{ role }}</option>
                </select>
              </label>

              <label v-if="attachType === 'data_access'" class="field">
                <span class="field-label">{{ t('iamGroups.columns.scope') }}</span>
                <select v-model="dataScopeType" class="field-input">
                  <option value="data_scope">{{ t('iamGroups.scopeTypes.data_scope') }}</option>
                  <option value="dataset">{{ t('iamGroups.scopeTypes.dataset') }}</option>
                  <option value="work_table">{{ t('iamGroups.scopeTypes.work_table') }}</option>
                  <option value="data_pipeline">{{ t('iamGroups.scopeTypes.data_pipeline') }}</option>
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

            <div v-if="catalogActionsForSelection.length > 0" class="iam-next-preview">
              <div>
                <strong>{{ t('iamGroups.wizard.catalogPreviewTitle') }}</strong>
                <span>{{ t('iamGroups.wizard.catalogPreviewHint', { count: n(catalogActionsForSelection.length, 'integer') }) }}</span>
              </div>
              <ul>
                <li v-for="item in catalogActionsForSelection.slice(0, 5)" :key="`${item.checkAction}:${item.scopeType}`">
                  <span class="monospace-cell">{{ item.checkAction }}</span>
                  <StatusBadge :tone="item.sensitivity === 'high_risk' ? 'warning' : item.sensitivity === 'sensitive' ? 'neutral' : 'success'">
                    {{ item.sensitivity }}
                  </StatusBadge>
                </li>
              </ul>
            </div>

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
                    <td>{{ scopeTypeLabel(candidate.scopeType) }}</td>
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
          </section>

          <section v-else-if="currentStep === 'conditions'" class="stack">
            <div class="section-heading-row">
              <div>
                <h3>{{ t('iamGroups.wizard.conditionsTitle') }}</h3>
                <p class="form-hint">{{ t('iamGroups.wizard.conditionsHint') }}</p>
              </div>
              <IamHelpIconButton topic-key="policyCondition" />
            </div>
            <IamPolicyConditionsEditor v-model="bindingConditions" />
          </section>

          <section v-else class="stack">
            <div class="section-heading-row">
              <div>
                <h3>{{ t('iamGroups.wizard.reviewTitle') }}</h3>
                <p class="form-hint">{{ t('iamGroups.wizard.reviewHint') }}</p>
              </div>
              <IamHelpIconButton topic-key="permissionBinding" />
            </div>

            <IamImpactSummary :title="t('iamGroups.impact.title')" :items="impactItems" />

            <p v-if="highRiskGrantCount + highRiskCatalogActions.length > 0" class="warning-message">
              {{ t('iamGroups.wizard.highRiskWarning') }}
            </p>

            <div v-if="selectedCandidates.length > 0" class="admin-table iam-table">
              <table>
                <thead>
                  <tr>
                    <th scope="col">{{ t('iamGroups.columns.policy') }}</th>
                    <th scope="col">{{ t('iamGroups.columns.type') }}</th>
                    <th scope="col">{{ t('iamGroups.columns.resource') }}</th>
                    <th scope="col">{{ t('iamGroups.columns.scope') }}</th>
                    <th scope="col">{{ t('iamGroups.columns.role') }}</th>
                    <th scope="col">{{ t('common.status') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="candidate in selectedCandidates" :key="candidate.key">
                    <td class="monospace-cell">{{ candidate.policyName }}</td>
                    <td>{{ candidate.type === 'tenant_role' ? t('iamGroups.permissionKinds.tenantRole') : candidate.type === 'drive' ? t('iamGroups.permissionKinds.drive') : t('iamGroups.permissionKinds.dataAccess') }}</td>
                    <td>{{ candidate.target }}</td>
                    <td>{{ scopeTypeLabel(candidate.scopeType) }}</td>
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
            <p v-else class="iam-step-blocker form-hint">{{ t('iamGroups.wizard.noSelectedGrants') }}</p>
          </section>

          <div class="iam-form-actions">
            <button class="secondary-button" :disabled="loading" type="button" @click="load">
              <RefreshCw :size="16" aria-hidden="true" />
              {{ loading ? t('common.refreshing') : t('common.refresh') }}
            </button>
            <button class="secondary-button" :disabled="currentStepIndex === 0" type="button" @click="previousStep">
              {{ t('common.back') }}
            </button>
            <button v-if="currentStep !== 'review'" class="primary-button" :disabled="!canContinue" type="button" @click="nextStep">
              {{ t('common.next') }}
            </button>
            <button v-else class="primary-button" :disabled="!canAttach" type="button" @click="attachSelected">
              <ShieldPlus :size="16" aria-hidden="true" />
              {{ saving ? t('common.saving') : t('iamGroups.attachSelected') }}
            </button>
          </div>
        </div>
      </div>
    </DataCard>
  </section>
</template>
