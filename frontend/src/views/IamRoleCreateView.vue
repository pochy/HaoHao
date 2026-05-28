<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Plus, Save, Search, Trash2 } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import { fetchDataPipelines } from '../api/data-pipelines'
import { fetchDatasetWorkTables, fetchDatasets } from '../api/datasets'
import { fetchDriveItems, fetchDriveWorkspaces, searchDriveItemsByKeyword } from '../api/drive'
import { createTenantIamRoleItem, fetchTenantIamActionCatalog, fetchTenantIamGroups } from '../api/iam'
import type {
  DriveItemBody,
  DriveWorkspaceBody,
  IamActionCatalogItemBody,
  IamGroupBody,
  IamPolicyConditions,
  IamRolePolicyItemWriteBody,
} from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import IamPolicyConditionsEditor from '../components/IamPolicyConditionsEditor.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'

type CreateStep = 1 | 2 | 3
type PolicyKind = IamRolePolicyItemWriteBody['kind']

type PolicyDraft = IamRolePolicyItemWriteBody & {
  key: string
  label: string
  target: string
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
const fallbackDriveRoleOptions = ['viewer', 'editor', 'owner']
const fallbackDataAccessRoleOptions = [
  'can_view',
  'can_query',
  'can_export',
  'can_run',
  'can_manage_permissions',
  'can_create_dataset',
  'can_create_work_table',
  'can_create_pipeline',
]
const policyKindOptions: Array<{ value: PolicyKind, label: string, description: string }> = [
  { value: 'tenant_role', label: 'Tenant role', description: 'テナント管理、TODO、Docs などのアプリロールを付与します。' },
  { value: 'drive', label: 'Drive', description: 'Drive workspace、folder、file への access role を付与します。' },
  { value: 'data_access', label: 'Data Access', description: 'Dataset、work table、pipeline、tenant data scope の権限を付与します。' },
]

const router = useRouter()
const { d, n, t, te } = useI18n()
const { activeTenant, canUseActiveTenantIam, hasAccess, loadIamAccess } = useIamAccess()

const step = ref<CreateStep>(1)
const name = ref('')
const description = ref('')
const groups = ref<IamGroupBody[]>([])
const actionCatalog = ref<IamActionCatalogItemBody[]>([])
const selectedGroupIds = ref<string[]>([])
const policies = ref<PolicyDraft[]>([])
const policyKind = ref<PolicyKind>('tenant_role')
const tenantRoleCode = ref('tenant_viewer')
const driveScopeType = ref('drive_workspace')
const driveRoleCode = ref('viewer')
const driveResourcePublicId = ref('')
const driveResourceSearch = ref('')
const driveWorkspaces = ref<DriveWorkspaceBody[]>([])
const driveItems = ref<DriveItemBody[]>([])
const dataScopeType = ref('data_scope')
const dataRoleCode = ref('can_view')
const dataResourcePublicId = ref('')
const policyConditions = ref<IamPolicyConditions | undefined>(undefined)
const datasets = ref<Array<{ publicId: string, name: string, status: string }>>([])
const workTables = ref<Array<{ publicId?: string, displayName: string, table: string, status: string }>>([])
const pipelines = ref<Array<{ publicId: string, name: string, status: string }>>([])
const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')

const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const canContinueDetails = computed(() => name.value.trim().length > 0)
const canContinuePermissions = computed(() => selectedGroupIds.value.length > 0 && policies.value.length > 0)
const canCreate = computed(() => (
  canUseActiveTenantIam.value
  && canContinueDetails.value
  && canContinuePermissions.value
  && !saving.value
))
const selectedGroups = computed(() => groups.value.filter((group) => selectedGroupIds.value.includes(group.publicId)))
const driveRoleOptions = computed(() => {
  const roles = uniqueCatalogRoleCodes('drive', driveScopeType.value)
  return roles.length > 0 ? roles : fallbackDriveRoleOptions
})
const dataAccessRoleOptions = computed(() => {
  const roles = uniqueCatalogRoleCodes('data_access', dataScopeType.value)
  return roles.length > 0 ? roles : fallbackDataAccessRoleOptions
})
const canAddPolicy = computed(() => {
  if (policyKind.value === 'tenant_role') {
    return true
  }
  if (policyKind.value === 'drive') {
    return driveResourcePublicId.value.trim().length > 0
  }
  return dataScopeType.value === 'data_scope' || dataResourcePublicId.value.trim().length > 0
})
const policyAddHint = computed(() => {
  if (canAddPolicy.value) {
    return ''
  }
  if (policyKind.value === 'drive') {
    return 'Drive の対象 resource を選択してください。'
  }
  return 'Data Access の対象 resource を選択してください。'
})
const stepTwoBlocker = computed(() => {
  if (selectedGroupIds.value.length === 0 && policies.value.length === 0) {
    return '割当先グループを選択し、許可を1件以上追加してください。'
  }
  if (selectedGroupIds.value.length === 0) {
    return '割当先グループを1件以上選択してください。'
  }
  if (policies.value.length === 0) {
    return '許可を1件以上追加してください。'
  }
  return ''
})
const dataResourceOptions = computed(() => {
  if (dataScopeType.value === 'dataset') {
    return datasets.value.map((item) => ({ publicId: item.publicId, label: item.name || item.publicId, status: item.status }))
  }
  if (dataScopeType.value === 'work_table') {
    return workTables.value
      .filter((item) => item.publicId)
      .map((item) => ({ publicId: item.publicId || '', label: item.displayName || item.table, status: item.status }))
  }
  if (dataScopeType.value === 'data_pipeline') {
    return pipelines.value.map((item) => ({ publicId: item.publicId, label: item.name || item.publicId, status: item.status }))
  }
  return []
})
const driveResourceOptions = computed(() => {
  if (driveScopeType.value === 'drive_workspace') {
    return driveWorkspaces.value.map((item) => ({ publicId: item.publicId, label: item.name || item.publicId }))
  }
  return driveItems.value.map((item) => ({
    publicId: item.file?.publicId ?? item.folder?.publicId ?? '',
    label: item.file?.originalFilename || item.folder?.name || item.file?.publicId || item.folder?.publicId || '',
  }))
    .filter((item) => item.publicId)
})

watch([driveScopeType, driveResourceSearch], () => {
  if (policyKind.value === 'drive') {
    void loadDriveResources()
  }
})

watch([policyKind, driveScopeType], () => {
  driveResourcePublicId.value = ''
})

watch(dataScopeType, () => {
  dataResourcePublicId.value = ''
})

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''

  try {
    await loadIamAccess()
    if (!activeTenantSlug.value || !hasAccess.value) {
      groups.value = []
      return
    }
    const [catalogItems, groupItems, workspaceItems, datasetItems, workTableItems, pipelineResult] = await Promise.all([
      fetchTenantIamActionCatalog(activeTenantSlug.value).catch(() => []),
      fetchTenantIamGroups(activeTenantSlug.value),
      fetchDriveWorkspaces().catch(() => []),
      fetchDatasets().catch(() => []),
      fetchDatasetWorkTables().catch(() => []),
      fetchDataPipelines({ limit: 100 }).catch(() => ({ items: [], nextCursor: '' })),
    ])
    actionCatalog.value = catalogItems
    groups.value = groupItems
    driveWorkspaces.value = workspaceItems
    datasets.value = datasetItems
    workTables.value = workTableItems
    pipelines.value = pipelineResult.items
    await loadDriveResources()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

function uniqueCatalogRoleCodes(kind: string, scopeType: string) {
  return Array.from(new Set(actionCatalog.value
    .filter((item) => item.iamBindingKind === kind && item.scopeType === scopeType && item.iamRoleCode)
    .map((item) => item.iamRoleCode as string)))
}

async function loadDriveResources() {
  if (driveScopeType.value === 'drive_workspace') {
    driveItems.value = []
    return
  }
  try {
    const type = driveScopeType.value === 'drive_file' ? 'file' : 'folder'
    driveItems.value = driveResourceSearch.value.trim()
      ? await searchDriveItemsByKeyword(driveResourceSearch.value.trim(), '', { type })
      : await fetchDriveItems('', '', { type, sort: 'updated_at', direction: 'desc' })
  } catch {
    driveItems.value = []
  }
}

function nextStep() {
  if (step.value === 1 && canContinueDetails.value) {
    step.value = 2
  } else if (step.value === 2 && canContinuePermissions.value) {
    step.value = 3
  }
}

function previousStep() {
  if (step.value > 1) {
    step.value = (step.value - 1) as CreateStep
  }
}

function goToStep(next: CreateStep) {
  step.value = next
}

function addPolicy() {
  const policy = buildPolicyDraft()
  if (!policy) {
    return
  }
  if (!policies.value.some((item) => item.key === policy.key)) {
    policies.value.push(policy)
  }
  policyConditions.value = undefined
}

function buildPolicyDraft(): PolicyDraft | null {
  if (policyKind.value === 'tenant_role') {
    return {
      key: `tenant_role:${tenantRoleCode.value}`,
      kind: 'tenant_role',
      scopeType: 'tenant',
      roleCode: tenantRoleCode.value,
      conditions: policyConditions.value,
      label: tenantRoleCode.value,
      target: activeTenant.value ? `${activeTenant.value.displayName} / ${activeTenant.value.slug}` : 'tenant',
    }
  }
  if (policyKind.value === 'drive') {
    const resource = driveResourcePublicId.value
    if (!resource) {
      return null
    }
    return {
      key: `drive:${driveScopeType.value}:${driveRoleCode.value}:${resource}`,
      kind: 'drive',
      scopeType: driveScopeType.value,
      resourcePublicId: resource,
      roleCode: driveRoleCode.value,
      conditions: policyConditions.value,
      label: `Drive ${driveRoleCode.value}`,
      target: resourceLabel(resource),
    }
  }
  if (dataScopeType.value !== 'data_scope' && !dataResourcePublicId.value) {
    return null
  }
  return {
    key: `data_access:${dataScopeType.value}:${dataRoleCode.value}:${dataResourcePublicId.value || 'tenant'}`,
    kind: 'data_access',
    scopeType: dataScopeType.value,
    resourcePublicId: dataResourcePublicId.value || undefined,
    roleCode: dataRoleCode.value,
    conditions: policyConditions.value,
    label: `Data ${dataRoleCode.value}`,
    target: dataResourcePublicId.value ? resourceLabel(dataResourcePublicId.value) : 'Tenant data scope',
  }
}

function resourceLabel(publicId: string) {
  return (
    driveResourceOptions.value.find((item) => item.publicId === publicId)?.label
    ?? dataResourceOptions.value.find((item) => item.publicId === publicId)?.label
    ?? publicId
  )
}

function removePolicy(key: string) {
  policies.value = policies.value.filter((item) => item.key !== key)
}

async function submit() {
  if (!activeTenantSlug.value || !canCreate.value) {
    return
  }

  saving.value = true
  errorMessage.value = ''
  try {
    const role = await createTenantIamRoleItem(activeTenantSlug.value, {
      name: name.value.trim(),
      description: description.value.trim() || undefined,
      groupPublicIds: selectedGroupIds.value,
      policyItems: policies.value.map(({ key: _key, label: _label, target: _target, ...item }) => item),
    })
    await router.push(`/iam/roles/${role.publicId}`)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

function formatDate(value: string) {
  return d(new Date(value), 'short')
}

function groupTypeLabel(value: string) {
  const key = `iamGroups.groupTypes.${value}`
  return te(key) ? t(key) : value
}

function scopeTypeLabel(value: string) {
  const key = `iamGroups.scopeTypes.${value}`
  return te(key) ? t(key) : value
}

function statusLabel(value: string) {
  const key = `iamGroups.statuses.${value}`
  return te(key) ? t(key) : value
}
</script>

<template>
  <AdminAccessDenied
    v-if="!loading && !hasAccess"
    title="IAM role にアクセスできません"
    message="IAM role を作成するには platform_system_superadmin / platform_system_admin / tenant_admin が必要です。"
    role-label="platform_system_superadmin / platform_system_admin / tenant_admin"
  />

  <section v-else class="stack iam-page iam-create-wizard">
    <PageHeader
      eyebrow="IAM role"
      title="ロールを作成"
      :description="activeTenant ? `有効なテナント: ${activeTenant.displayName} / ${activeTenant.slug}` : '有効なテナントがありません。'"
    >
      <template #actions>
        <RouterLink class="secondary-button link-button" to="/iam/roles">
          <ArrowLeft :size="16" aria-hidden="true" />
          ロール一覧
        </RouterLink>
      </template>
    </PageHeader>

    <div class="iam-wizard-layout">
      <aside class="iam-stepper" aria-label="Create IAM role steps">
        <div class="iam-stepper-item" :class="{ active: step === 1, complete: step > 1 }">
          <span>1</span><strong>ロール詳細</strong>
        </div>
        <div class="iam-stepper-item" :class="{ active: step === 2, complete: step > 2 }">
          <span>2</span><strong>グループと許可</strong>
        </div>
        <div class="iam-stepper-item" :class="{ active: step === 3 }">
          <span>3</span><strong>確認して作成</strong>
        </div>
      </aside>

      <form class="stack iam-wizard-main" @submit.prevent="submit">
        <DataCard v-if="step === 1" title="ロールの詳細">
          <div class="admin-form">
            <label class="field form-span">
              <span class="field-label">ロール名</span>
              <input v-model="name" class="field-input" autocomplete="off" maxlength="160" required>
            </label>
            <label class="field form-span">
              <span class="field-label">説明</span>
              <textarea v-model="description" class="field-input textarea-input" rows="4" maxlength="2000" />
            </label>
          </div>
          <div class="iam-next-preview">
            <div>
              <strong>次に設定すること</strong>
              <span>このロールを割り当てる IAM group と、付与する permission item を選びます。</span>
            </div>
            <ul>
              <li>割当先グループ: 1件以上</li>
              <li>許可: Tenant role / Drive / Data Access から1件以上</li>
            </ul>
          </div>
        </DataCard>

        <template v-if="step === 2">
          <dl class="iam-overview-grid iam-role-overview">
            <div>
              <dt>割当先グループ</dt>
              <dd><strong>{{ n(selectedGroupIds.length, 'integer') }}</strong><span>1件以上必要</span></dd>
            </div>
            <div>
              <dt>許可</dt>
              <dd><strong>{{ n(policies.length, 'integer') }}</strong><span>1件以上必要</span></dd>
            </div>
            <div>
              <dt>Trusted entity</dt>
              <dd><strong>IAM group</strong><span>ユーザー直接付与はしません</span></dd>
            </div>
            <div>
              <dt>作成可否</dt>
              <dd><StatusBadge :tone="canContinuePermissions ? 'success' : 'warning'">{{ canContinuePermissions ? 'ready' : 'incomplete' }}</StatusBadge></dd>
            </div>
          </dl>

          <p v-if="stepTwoBlocker" class="info-callout iam-step-blocker">
            {{ stepTwoBlocker }}
          </p>

          <DataCard title="割当先グループ">
            <p class="form-hint">
              このロールは IAM group にのみ割り当てられます。ユーザーへ直接割り当てる場合は group を経由してください。
            </p>
            <div v-if="groups.length > 0" class="admin-table iam-table">
              <table>
                <thead>
                  <tr>
                    <th scope="col">選択</th>
                    <th scope="col">グループ名</th>
                    <th scope="col">タイプ</th>
                    <th scope="col">状態</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="group in groups" :key="group.publicId">
                    <td><input v-model="selectedGroupIds" type="checkbox" :value="group.publicId"></td>
                    <td>
                      <strong>{{ group.displayName || group.name }}</strong>
                      <span class="cell-subtle">{{ group.name }}</span>
                    </td>
                    <td>{{ groupTypeLabel(group.groupType) }}</td>
                    <td><StatusBadge :tone="group.status === 'active' ? 'success' : 'warning'">{{ statusLabel(group.status) }}</StatusBadge></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <EmptyState v-else :title="loading ? t('common.loading') : 'グループがありません'" message="先に IAM group を作成してください。" />
          </DataCard>

          <DataCard title="許可を追加">
            <div class="iam-role-grid iam-policy-kind-grid" role="group" aria-label="許可タイプ">
              <label
                v-for="option in policyKindOptions"
                :key="option.value"
                class="iam-choice-card"
                :class="{ active: policyKind === option.value }"
              >
                <input v-model="policyKind" type="radio" :value="option.value">
                <span>
                  <strong>{{ option.label }}</strong>
                  <small>{{ option.description }}</small>
                </span>
              </label>
            </div>

            <div class="admin-form">
              <template v-if="policyKind === 'tenant_role'">
                <label class="field">
                  <span class="field-label">Role</span>
                  <select v-model="tenantRoleCode" class="field-input">
                    <option v-for="role in tenantRoleOptions" :key="role" :value="role">{{ role }}</option>
                  </select>
                </label>
              </template>

              <template v-else-if="policyKind === 'drive'">
                <label class="field">
                  <span class="field-label">Scope</span>
                  <select v-model="driveScopeType" class="field-input">
                    <option value="drive_workspace">{{ scopeTypeLabel('drive_workspace') }}</option>
                    <option value="drive_folder">{{ scopeTypeLabel('drive_folder') }}</option>
                    <option value="drive_file">{{ scopeTypeLabel('drive_file') }}</option>
                  </select>
                </label>
                <label class="field">
                  <span class="field-label">Role</span>
                  <select v-model="driveRoleCode" class="field-input">
                    <option v-for="role in driveRoleOptions" :key="role" :value="role">{{ role }}</option>
                  </select>
                </label>
                <label v-if="driveScopeType !== 'drive_workspace'" class="field form-span">
                  <span class="field-label">検索</span>
                  <span class="iam-search-field">
                    <Search :size="17" aria-hidden="true" />
                    <input v-model="driveResourceSearch" placeholder="Drive folder/file を検索" autocomplete="off">
                  </span>
                </label>
                <label class="field form-span">
                  <span class="field-label">Resource</span>
                  <select v-model="driveResourcePublicId" class="field-input">
                    <option value="">選択してください</option>
                    <option v-for="item in driveResourceOptions" :key="item.publicId" :value="item.publicId">
                      {{ item.label }}
                    </option>
                  </select>
                </label>
              </template>

              <template v-else>
                <label class="field">
                  <span class="field-label">Scope</span>
                  <select v-model="dataScopeType" class="field-input">
                    <option value="data_scope">{{ scopeTypeLabel('data_scope') }}</option>
                    <option value="dataset">{{ scopeTypeLabel('dataset') }}</option>
                    <option value="work_table">{{ scopeTypeLabel('work_table') }}</option>
                    <option value="data_pipeline">{{ scopeTypeLabel('data_pipeline') }}</option>
                  </select>
                </label>
                <label class="field">
                  <span class="field-label">Role</span>
                  <select v-model="dataRoleCode" class="field-input">
                    <option v-for="role in dataAccessRoleOptions" :key="role" :value="role">{{ role }}</option>
                  </select>
                </label>
                <label v-if="dataScopeType !== 'data_scope'" class="field form-span">
                  <span class="field-label">Resource</span>
                  <select v-model="dataResourcePublicId" class="field-input">
                    <option value="">選択してください</option>
                    <option v-for="item in dataResourceOptions" :key="item.publicId" :value="item.publicId">
                      {{ item.label }} / {{ statusLabel(item.status) }}
                    </option>
                  </select>
                </label>
              </template>
            </div>

            <IamPolicyConditionsEditor v-model="policyConditions" />

            <div class="iam-form-actions">
              <span v-if="policyAddHint" class="iam-inline-hint">{{ policyAddHint }}</span>
              <button class="secondary-button" :disabled="!canAddPolicy" type="button" @click="addPolicy">
                <Plus :size="16" aria-hidden="true" />
                許可を追加
              </button>
            </div>

            <div v-if="policies.length > 0" class="admin-table iam-table">
              <table>
                <thead>
                  <tr>
                    <th scope="col">名前</th>
                    <th scope="col">タイプ</th>
                    <th scope="col">対象</th>
                    <th scope="col">条件</th>
                    <th scope="col">削除</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="policy in policies" :key="policy.key">
                    <td><strong>{{ policy.label }}</strong></td>
                    <td class="monospace-cell">{{ policy.kind }} / {{ policy.scopeType }}</td>
                    <td>{{ policy.target }}</td>
                    <td class="monospace-cell">{{ policy.conditions ? Object.keys(policy.conditions).join(', ') : '-' }}</td>
                    <td>
                      <button class="icon-button danger" type="button" @click="removePolicy(policy.key)">
                        <Trash2 :size="16" aria-hidden="true" />
                      </button>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </DataCard>
        </template>

        <template v-if="step === 3">
          <dl class="iam-overview-grid iam-role-overview">
            <div>
              <dt>作成するロール</dt>
              <dd><strong>{{ name }}</strong><span>{{ description || '説明なし' }}</span></dd>
            </div>
            <div>
              <dt>割当先</dt>
              <dd><strong>{{ n(selectedGroups.length, 'integer') }}</strong><span>IAM group</span></dd>
            </div>
            <div>
              <dt>付与する許可</dt>
              <dd><strong>{{ n(policies.length, 'integer') }}</strong><span>permission item</span></dd>
            </div>
            <div>
              <dt>対象テナント</dt>
              <dd><strong>{{ activeTenant?.displayName || '-' }}</strong><span>{{ activeTenant?.slug || '-' }}</span></dd>
            </div>
          </dl>

          <DataCard title="ロールの詳細">
            <template #actions>
              <button class="text-button" type="button" @click="goToStep(1)">編集</button>
            </template>
            <dl class="iam-summary-grid">
              <div><dt>ロール名</dt><dd>{{ name }}</dd></div>
              <div><dt>信頼されたエンティティ</dt><dd>IAM group</dd></div>
              <div><dt>説明</dt><dd>{{ description || t('common.none') }}</dd></div>
            </dl>
          </DataCard>

          <DataCard :title="`グループ (${n(selectedGroups.length, 'integer')})`">
            <template #actions>
              <button class="text-button" type="button" @click="goToStep(2)">編集</button>
            </template>
            <div class="admin-table iam-table">
              <table>
                <thead><tr><th scope="col">名前</th><th scope="col">作成日時</th></tr></thead>
                <tbody>
                  <tr v-for="group in selectedGroups" :key="group.publicId">
                    <td>{{ group.displayName || group.name }}</td>
                    <td>{{ formatDate(group.createdAt) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </DataCard>

          <DataCard :title="`許可の概要 (${n(policies.length, 'integer')})`">
            <template #actions>
              <button class="text-button" type="button" @click="goToStep(2)">編集</button>
            </template>
            <div class="admin-table iam-table">
              <table>
                <thead><tr><th scope="col">名前</th><th scope="col">タイプ</th><th scope="col">対象</th></tr></thead>
                <tbody>
                  <tr v-for="policy in policies" :key="policy.key">
                    <td>{{ policy.label }}</td>
                    <td class="monospace-cell">{{ policy.kind }} / {{ policy.scopeType }}</td>
                    <td>{{ policy.target }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </DataCard>
        </template>

        <p v-if="errorMessage" class="error-message">{{ errorMessage }}</p>

        <div class="iam-form-actions">
          <RouterLink class="secondary-button link-button" to="/iam/roles">
            {{ t('common.cancel') }}
          </RouterLink>
          <button v-if="step > 1" class="secondary-button" type="button" @click="previousStep">
            前へ
          </button>
          <button v-if="step < 3" class="primary-button" :disabled="step === 1 ? !canContinueDetails : !canContinuePermissions" type="button" @click="nextStep">
            次へ
          </button>
          <button v-else class="primary-button" :disabled="!canCreate" type="submit">
            <Save :size="16" aria-hidden="true" />
            {{ saving ? t('common.saving') : 'ロールを作成' }}
          </button>
        </div>
      </form>
    </div>
  </section>
</template>
