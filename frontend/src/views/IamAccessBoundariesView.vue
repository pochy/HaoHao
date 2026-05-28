<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Plus, RefreshCw, Save, Trash2 } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import { fetchDataPipelines } from '../api/data-pipelines'
import { fetchDatasetWorkTables, fetchDatasets } from '../api/datasets'
import { fetchDriveItems, fetchDriveWorkspaces } from '../api/drive'
import {
  createTenantIamAccessBoundaryItem,
  deleteTenantIamAccessBoundaryItem,
  fetchTenantIamAccessBoundary,
  fetchTenantIamAccessBoundaries,
  fetchTenantIamActionCatalog,
  fetchTenantIamGroups,
  updateTenantIamAccessBoundaryItem,
} from '../api/iam'
import type {
  DriveItemBody,
  IamAccessBoundaryBody,
  IamAccessBoundaryWriteBodyWritable,
  IamActionCatalogItemBody,
  IamGroupBody,
  IamPolicyConditions,
} from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import ConfirmActionDialog from '../components/ConfirmActionDialog.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import IamPolicyConditionsEditor from '../components/IamPolicyConditionsEditor.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'
import { useTenantAdminStore } from '../stores/tenant-admin'

type ScopeType = IamAccessBoundaryWriteBodyWritable['scopeType']
type PrincipalType = IamAccessBoundaryWriteBodyWritable['principalType']

type ResourceOption = {
  publicId: string
  label: string
}

const scopeTypes: ScopeType[] = ['drive_workspace', 'drive_folder', 'drive_file', 'data_scope', 'dataset', 'work_table', 'data_pipeline']
const tenantAdminStore = useTenantAdminStore()
const route = useRoute()
const router = useRouter()
const { d, n, t, te } = useI18n()
const { activeTenant, hasAccess, loadIamAccess } = useIamAccess()

const items = ref<IamAccessBoundaryBody[]>([])
const catalog = ref<IamActionCatalogItemBody[]>([])
const groups = ref<IamGroupBody[]>([])
const driveWorkspaces = ref<ResourceOption[]>([])
const driveItems = ref<DriveItemBody[]>([])
const datasets = ref<ResourceOption[]>([])
const workTables = ref<ResourceOption[]>([])
const pipelines = ref<ResourceOption[]>([])
const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const name = ref('')
const principalType = ref<PrincipalType>('iam_group')
const principalPublicId = ref('')
const scopeType = ref<ScopeType>('drive_workspace')
const resourcePublicId = ref('')
const allowedActions = ref<string[]>([])
const conditions = ref<IamPolicyConditions | undefined>(undefined)
const pendingRevoke = ref<IamAccessBoundaryBody | null>(null)

const boundaryPublicId = computed(() => String(route.params.boundaryPublicId ?? ''))
const mode = computed<'list' | 'new' | 'edit'>(() => (
  route.name === 'iam-boundary-new' ? 'new' : boundaryPublicId.value ? 'edit' : 'list'
))
const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const memberships = computed(() => tenantAdminStore.current?.memberships ?? [])
const activeItems = computed(() => items.value.filter((item) => item.status !== 'revoked'))
const principalOptions = computed(() => (
  principalType.value === 'iam_group'
    ? groups.value.map((group) => ({ publicId: group.publicId, label: group.displayName || group.name }))
    : memberships.value.map((member) => ({ publicId: member.userPublicId, label: member.displayName || member.email }))
))
const resourceOptions = computed<ResourceOption[]>(() => {
  if (scopeType.value === 'data_scope') return [{ publicId: '', label: t('iamBoundaries.tenantDataScope') }]
  if (scopeType.value === 'drive_workspace') return driveWorkspaces.value
  if (scopeType.value === 'drive_file') {
    return driveItems.value
      .filter((item) => item.type === 'file' && item.file)
      .map((item) => ({ publicId: item.file?.publicId ?? '', label: item.file?.originalFilename ?? '' }))
      .filter((item) => item.publicId)
  }
  if (scopeType.value === 'drive_folder') {
    return driveItems.value
      .filter((item) => item.type === 'folder' && item.folder)
      .map((item) => ({ publicId: item.folder?.publicId ?? '', label: item.folder?.name ?? '' }))
      .filter((item) => item.publicId)
  }
  if (scopeType.value === 'dataset') return datasets.value
  if (scopeType.value === 'work_table') return workTables.value
  return pipelines.value
})
const actionOptions = computed(() => catalog.value.filter((item) => item.scopeType === scopeType.value))
const canSave = computed(() => Boolean(
  activeTenantSlug.value
  && name.value.trim()
  && principalPublicId.value
  && (scopeType.value === 'data_scope' || resourcePublicId.value)
  && allowedActions.value.length > 0
  && !saving.value,
))

watch(scopeType, () => {
  resourcePublicId.value = scopeType.value === 'data_scope' ? '' : resourceOptions.value[0]?.publicId ?? ''
  allowedActions.value = allowedActions.value.filter((action) => actionOptions.value.some((item) => item.action === action))
})

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''
  try {
    await loadIamAccess()
    if (!activeTenantSlug.value || !hasAccess.value) return
    await tenantAdminStore.loadOne(activeTenantSlug.value).catch(() => undefined)
    const [loadedItems, loadedCatalog, loadedGroups, workspaceItems, datasetItems, workTableItems, pipelineResult, driveList] = await Promise.all([
      fetchTenantIamAccessBoundaries(activeTenantSlug.value),
      fetchTenantIamActionCatalog(activeTenantSlug.value),
      fetchTenantIamGroups(activeTenantSlug.value),
      fetchDriveWorkspaces().catch(() => []),
      fetchDatasets().catch(() => []),
      fetchDatasetWorkTables().catch(() => []),
      fetchDataPipelines({ limit: 100 }).catch(() => ({ items: [], nextCursor: '' })),
      fetchDriveItems('', '', { sort: 'updated_at', direction: 'desc' }).catch(() => []),
    ])
    items.value = loadedItems
    catalog.value = loadedCatalog
    groups.value = loadedGroups
    driveWorkspaces.value = workspaceItems.map((item) => ({ publicId: item.publicId, label: item.name || item.publicId }))
    datasets.value = datasetItems.map((item) => ({ publicId: item.publicId, label: item.name || item.publicId }))
    workTables.value = workTableItems
      .filter((item) => item.publicId)
      .map((item) => ({ publicId: item.publicId ?? '', label: item.displayName || item.table }))
    pipelines.value = pipelineResult.items.map((item) => ({ publicId: item.publicId, label: item.name || item.publicId }))
    driveItems.value = driveList
    if (mode.value === 'edit') {
      const item = await fetchTenantIamAccessBoundary(activeTenantSlug.value, boundaryPublicId.value)
      fillForm(item)
    } else if (mode.value === 'new') {
      resetForm()
    }
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

function fillForm(item: IamAccessBoundaryBody) {
  name.value = item.name
  principalType.value = item.principalType
  principalPublicId.value = item.principalPublicId
  scopeType.value = item.scopeType
  resourcePublicId.value = item.resourcePublicId ?? ''
  allowedActions.value = [...(item.allowedActions ?? [])]
  conditions.value = item.conditions
}

function resetForm() {
  name.value = ''
  principalType.value = 'iam_group'
  principalPublicId.value = groups.value[0]?.publicId ?? ''
  scopeType.value = 'drive_workspace'
  resourcePublicId.value = driveWorkspaces.value[0]?.publicId ?? ''
  allowedActions.value = []
  conditions.value = undefined
}

function body(): IamAccessBoundaryWriteBodyWritable {
  return {
    name: name.value.trim(),
    principalType: principalType.value,
    principalPublicId: principalPublicId.value,
    scopeType: scopeType.value,
    resourcePublicId: scopeType.value === 'data_scope' ? undefined : resourcePublicId.value,
    allowedActions: allowedActions.value,
    conditions: conditions.value,
  }
}

async function save() {
  if (!canSave.value) return
  saving.value = true
  errorMessage.value = ''
  try {
    const saved = mode.value === 'edit'
      ? await updateTenantIamAccessBoundaryItem(activeTenantSlug.value, boundaryPublicId.value, body())
      : await createTenantIamAccessBoundaryItem(activeTenantSlug.value, body())
    await router.push(`/iam/boundaries/${saved.publicId}`)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

function openRevokeConfirm(item: IamAccessBoundaryBody) {
  pendingRevoke.value = item
}

function closeRevokeConfirm() {
  if (!saving.value) {
    pendingRevoke.value = null
  }
}

async function revokePending() {
  const item = pendingRevoke.value
  if (!item || !activeTenantSlug.value || saving.value) return
  saving.value = true
  errorMessage.value = ''
  try {
    await deleteTenantIamAccessBoundaryItem(activeTenantSlug.value, item.publicId)
    pendingRevoke.value = null
    await load()
    if (mode.value === 'edit') await router.push('/iam/boundaries')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

function formatDate(value: string) {
  return d(new Date(value), 'short')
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
    :title="t('iamBoundaries.accessDeniedTitle')"
    :message="t('iamBoundaries.accessDeniedMessage')"
    role-label="platform_system_superadmin / platform_system_admin / tenant_admin"
  />

  <section v-else class="stack iam-page">
    <PageHeader
      :eyebrow="t('iamBoundaries.eyebrow')"
      :title="mode === 'list' ? t('iamBoundaries.title') : mode === 'new' ? t('iamBoundaries.createTitle') : t('iamBoundaries.editTitle')"
      :description="activeTenant ? `${activeTenant.displayName} / ${activeTenant.slug}` : t('iamBoundaries.descriptionNoTenant')"
    >
      <template #actions>
        <RouterLink v-if="mode !== 'list'" class="secondary-button link-button" to="/iam/boundaries">
          <ArrowLeft :size="16" aria-hidden="true" />
          {{ t('iamBoundaries.backToList') }}
        </RouterLink>
        <RouterLink v-if="mode === 'list'" class="primary-button link-button" to="/iam/boundaries/new">
          <Plus :size="16" aria-hidden="true" />
          {{ t('iamBoundaries.create') }}
        </RouterLink>
        <button class="secondary-button" type="button" :disabled="loading" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('iamBoundaries.refreshing') : t('common.refresh') }}
        </button>
      </template>
    </PageHeader>

    <p v-if="errorMessage" class="error-message">{{ errorMessage }}</p>

    <DataCard v-if="mode === 'list'" :title="t('iamBoundaries.activeTitle', { count: n(activeItems.length, 'integer') })">
      <div v-if="activeItems.length > 0" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">{{ t('iamBoundaries.columns.name') }}</th>
              <th scope="col">{{ t('iamBoundaries.columns.principal') }}</th>
              <th scope="col">{{ t('iamBoundaries.columns.scope') }}</th>
              <th scope="col">{{ t('iamBoundaries.columns.actions') }}</th>
              <th scope="col">{{ t('iamBoundaries.columns.status') }}</th>
              <th scope="col">{{ t('iamBoundaries.columns.updated') }}</th>
              <th scope="col">{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in activeItems" :key="item.publicId">
              <td>
                <RouterLink class="text-link" :to="`/iam/boundaries/${item.publicId}`">
                  <strong>{{ item.name }}</strong>
                </RouterLink>
                <span class="cell-subtle">{{ item.publicId }}</span>
              </td>
              <td class="monospace-cell">{{ item.principalType }} / {{ item.principalDisplayName || item.principalPublicId }}</td>
              <td>{{ scopeTypeLabel(item.scopeType) }} / {{ item.resourceName || item.resourcePublicId || '-' }}</td>
              <td class="monospace-cell">{{ (item.allowedActions ?? []).join(', ') }}</td>
              <td><StatusBadge :tone="item.status === 'active' ? 'success' : 'warning'">{{ statusLabel(item.status) }}</StatusBadge></td>
              <td>{{ formatDate(item.updatedAt) }}</td>
              <td>
                <button class="icon-button danger" type="button" :disabled="saving" @click="openRevokeConfirm(item)">
                  <Trash2 :size="16" aria-hidden="true" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <EmptyState v-else :title="loading ? t('common.loading') : t('iamBoundaries.noBoundariesTitle')" :message="t('iamBoundaries.noBoundariesMessage')" />
    </DataCard>

    <DataCard v-else :title="t('iamBoundaries.formTitle')">
      <form class="stack" @submit.prevent="save">
        <div class="admin-form">
          <label class="field form-span">
            <span class="field-label">{{ t('iamBoundaries.fields.name') }}</span>
            <input v-model="name" class="field-input" required maxlength="160">
          </label>
          <label class="field">
            <span class="field-label">{{ t('iamBoundaries.fields.principalType') }}</span>
            <select v-model="principalType" class="field-input">
              <option value="iam_group">{{ t('iamBoundaries.principalTypes.iamGroup') }}</option>
              <option value="user">{{ t('iamBoundaries.principalTypes.user') }}</option>
            </select>
          </label>
          <label class="field">
            <span class="field-label">{{ t('iamBoundaries.fields.principal') }}</span>
            <select v-model="principalPublicId" class="field-input">
              <option value="">{{ t('iamBoundaries.selectPlaceholder') }}</option>
              <option v-for="item in principalOptions" :key="item.publicId" :value="item.publicId">{{ item.label }}</option>
            </select>
          </label>
          <label class="field">
            <span class="field-label">{{ t('iamBoundaries.fields.scope') }}</span>
            <select v-model="scopeType" class="field-input">
              <option v-for="scope in scopeTypes" :key="scope" :value="scope">{{ scopeTypeLabel(scope) }}</option>
            </select>
          </label>
          <label v-if="scopeType !== 'data_scope'" class="field">
            <span class="field-label">{{ t('iamBoundaries.fields.resource') }}</span>
            <select v-model="resourcePublicId" class="field-input">
              <option value="">{{ t('iamBoundaries.selectPlaceholder') }}</option>
              <option v-for="item in resourceOptions" :key="item.publicId" :value="item.publicId">{{ item.label }}</option>
            </select>
          </label>
        </div>

        <fieldset class="field">
          <legend class="field-label">{{ t('iamBoundaries.fields.allowedActions') }}</legend>
          <div class="iam-role-grid">
            <label v-for="item in actionOptions" :key="item.action" class="checkbox-field">
              <input v-model="allowedActions" type="checkbox" :value="item.action">
              <span>{{ item.action }}</span>
            </label>
          </div>
        </fieldset>

        <IamPolicyConditionsEditor v-model="conditions" />

        <div class="iam-form-actions">
          <button class="primary-button" type="button" :disabled="!canSave" @click="save">
            <Save :size="16" aria-hidden="true" />
            {{ saving ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </form>
    </DataCard>

    <ConfirmActionDialog
      :open="pendingRevoke !== null"
      :title="t('iamBoundaries.revokeTitle')"
      :message="pendingRevoke ? t('iamBoundaries.revokeMessage', { name: pendingRevoke.name }) : ''"
      :confirm-label="saving ? t('iamBoundaries.revoking') : t('iamBoundaries.revoke')"
      :cancel-label="t('common.cancel')"
      @cancel="closeRevokeConfirm"
      @confirm="revokePending"
    />
  </section>
</template>
