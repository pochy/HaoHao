<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Archive, Plus, RefreshCw, Save, Trash2 } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import type {
  IamGroupBindingBody,
  IamGroupBody,
  IamGroupCreateBodyWritable,
  IamGroupDataAccessBindingBody,
  IamGroupDriveBindingBody,
  IamGroupMemberBody,
  IamGroupTenantPolicyBody,
  TenantBody,
} from '../api/generated/types.gen'
import {
  addPlatformIamGroupMemberItem,
  addPlatformIamGroupOwnerItem,
  archivePlatformIamGroupItem,
  createPlatformIamGroupDataAccessBindingItem,
  createPlatformIamGroupDriveBindingItem,
  createPlatformIamGroupItem,
  deletePlatformIamGroupBindingItem,
  deletePlatformIamGroupDataAccessBindingItem,
  deletePlatformIamGroupDriveBindingItem,
  fetchPlatformIamGroupBindings,
  fetchPlatformIamGroupDataAccessBindings,
  fetchPlatformIamGroupDriveBindings,
  fetchPlatformIamGroupMembers,
  fetchPlatformIamGroupOwners,
  fetchPlatformIamGroupTenantPolicies,
  fetchPlatformIamGroups,
  removePlatformIamGroupMemberItem,
  removePlatformIamGroupOwnerItem,
  replacePlatformIamGroupBindingItems,
  replacePlatformIamGroupTenantPolicyItems,
  updatePlatformIamGroupItem,
  updatePlatformIamGroupMemberExpiryItem,
} from '../api/platform-iam'
import { fetchTenants } from '../api/tenants'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import IamHelpIconButton from '../components/IamHelpIconButton.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'

type PlatformTab = 'overview' | 'members' | 'owners' | 'allowlist' | 'bindings'
type BindingKind = 'tenant' | 'drive' | 'data_access'
type DriveScopeType = 'drive_workspace' | 'drive_folder' | 'drive_file'
type DriveRoleCode = 'viewer' | 'editor' | 'owner'
type DataScopeType = 'data_scope' | 'dataset' | 'work_table' | 'data_pipeline'
type DataRoleCode = 'can_view' | 'can_query' | 'can_export' | 'can_run' | 'can_manage_permissions' | 'can_create_dataset' | 'can_create_work_table' | 'can_create_pipeline'

const { t, d, te } = useI18n()

const tenantRoleOptions = ['tenant_viewer', 'tenant_admin', 'tenant_owner', 'drive_admin', 'data_admin']
const driveScopeOptions: DriveScopeType[] = ['drive_workspace', 'drive_folder', 'drive_file']
const driveRoleOptions: DriveRoleCode[] = ['viewer', 'editor', 'owner']
const dataScopeOptions: DataScopeType[] = ['data_scope', 'dataset', 'work_table', 'data_pipeline']
const dataRoleOptions: DataRoleCode[] = ['can_view', 'can_query', 'can_export', 'can_run', 'can_manage_permissions', 'can_create_dataset', 'can_create_work_table', 'can_create_pipeline']

const groups = ref<IamGroupBody[]>([])
const tenants = ref<TenantBody[]>([])
const policies = ref<IamGroupTenantPolicyBody[]>([])
const members = ref<IamGroupMemberBody[]>([])
const owners = ref<IamGroupMemberBody[]>([])
const tenantBindings = ref<IamGroupBindingBody[]>([])
const driveBindings = ref<IamGroupDriveBindingBody[]>([])
const dataBindings = ref<IamGroupDataAccessBindingBody[]>([])
const selectedGroupPublicId = ref('')
const selectedTenantSlugs = ref<string[]>([])
const activeTab = ref<PlatformTab>('overview')
const loading = ref(false)
const loadingDetail = ref(false)
const saving = ref(false)
const creating = ref(false)
const errorMessage = ref('')
const message = ref('')

const createForm = ref<IamGroupCreateBodyWritable>({
  name: '',
  displayName: '',
  description: '',
  groupType: 'access',
})
const editForm = ref({
  name: '',
  displayName: '',
  description: '',
  groupType: 'access',
})
const principalForm = ref({
  userPublicId: '',
  expiresAt: '',
})
const tenantBindingForm = ref({
  tenantSlug: '',
  roleCode: 'tenant_viewer',
  expiresAt: '',
})
const driveBindingForm = ref({
  tenantSlug: '',
  scopeType: 'drive_workspace' as DriveScopeType,
  roleCode: 'viewer' as DriveRoleCode,
  resourcePublicId: '',
  expiresAt: '',
})
const dataBindingForm = ref({
  tenantSlug: '',
  scopeType: 'data_scope' as DataScopeType,
  roleCode: 'can_view' as DataRoleCode,
  resourcePublicId: '',
  expiresAt: '',
})
const memberExpiryEdits = ref<Record<string, string>>({})

const selectedGroup = computed(() => groups.value.find((group) => group.publicId === selectedGroupPublicId.value) ?? groups.value[0] ?? null)
const externalGroups = computed(() => groups.value.filter((group) => group.source !== 'local'))
const canEditSelectedGroup = computed(() => selectedGroup.value?.source === 'local' && selectedGroup.value.status === 'active')
const canEditTenantPolicies = computed(() => selectedGroup.value?.source !== 'local' && selectedGroup.value?.status === 'active')
const selectedTenantDisplay = computed(() => tenants.value.find((tenant) => tenant.slug === tenantBindingForm.value.tenantSlug)?.displayName ?? tenantBindingForm.value.tenantSlug)
const tabs = computed(() => [
  { key: 'overview' as const, label: t('iamPlatform.tabs.overview') },
  { key: 'members' as const, label: t('iamPlatform.tabs.members'), count: members.value.length },
  { key: 'owners' as const, label: t('iamPlatform.tabs.owners'), count: owners.value.length },
  ...(selectedGroup.value?.source !== 'local' ? [{ key: 'allowlist' as const, label: t('iamPlatform.tabs.allowlist'), count: selectedTenantSlugs.value.length }] : []),
  { key: 'bindings' as const, label: t('iamPlatform.tabs.bindings'), count: tenantBindings.value.length + driveBindings.value.length + dataBindings.value.length },
])

watch(selectedGroup, (group) => {
  if (!group) {
    return
  }
  selectedGroupPublicId.value = group.publicId
  resetEditForm(group)
  void loadGroupDetail(group.publicId)
}, { immediate: true })

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const [loadedGroups, tenantList] = await Promise.all([
      fetchPlatformIamGroups(),
      fetchTenants(),
    ])
    groups.value = loadedGroups
    tenants.value = tenantList.items ?? []
    if (!selectedGroupPublicId.value || !loadedGroups.some((group) => group.publicId === selectedGroupPublicId.value)) {
      selectedGroupPublicId.value = loadedGroups[0]?.publicId ?? ''
    }
    tenantBindingForm.value.tenantSlug ||= tenants.value[0]?.slug ?? ''
    driveBindingForm.value.tenantSlug ||= tenants.value[0]?.slug ?? ''
    dataBindingForm.value.tenantSlug ||= tenants.value[0]?.slug ?? ''
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function loadGroupDetail(groupPublicId: string) {
  loadingDetail.value = true
  errorMessage.value = ''
  try {
    const group = groups.value.find((item) => item.publicId === groupPublicId)
    if (group?.source === 'local' && activeTab.value === 'allowlist') {
      activeTab.value = 'overview'
    }
    const [loadedPolicies, loadedMembers, loadedOwners, loadedTenantBindings, loadedDriveBindings, loadedDataBindings] = await Promise.all([
      group?.source !== 'local' ? fetchPlatformIamGroupTenantPolicies(groupPublicId) : Promise.resolve([]),
      fetchPlatformIamGroupMembers(groupPublicId),
      fetchPlatformIamGroupOwners(groupPublicId),
      fetchPlatformIamGroupBindings(groupPublicId),
      fetchPlatformIamGroupDriveBindings(groupPublicId),
      fetchPlatformIamGroupDataAccessBindings(groupPublicId),
    ])
    policies.value = loadedPolicies
    members.value = loadedMembers
    owners.value = loadedOwners
    tenantBindings.value = loadedTenantBindings
    driveBindings.value = loadedDriveBindings
    dataBindings.value = loadedDataBindings
    selectedTenantSlugs.value = loadedPolicies.filter((policy) => policy.status === 'active').map((policy) => policy.tenantSlug)
    memberExpiryEdits.value = Object.fromEntries(loadedMembers.map((member) => [member.userPublicId, toDateTimeLocal(member.expiresAt)]))
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loadingDetail.value = false
  }
}

function resetEditForm(group: IamGroupBody) {
  editForm.value = {
    name: group.name,
    displayName: group.displayName,
    description: group.description,
    groupType: group.groupType,
  }
}

async function saveOverview() {
  const group = selectedGroup.value
  if (!group || saving.value || !canEditSelectedGroup.value) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const updated = await updatePlatformIamGroupItem(group.publicId, {
      name: editForm.value.name.trim(),
      displayName: editForm.value.displayName.trim() || editForm.value.name.trim(),
      description: editForm.value.description.trim(),
      groupType: editForm.value.groupType as 'org' | 'access' | 'collaboration' | 'enforcement',
    })
    groups.value = groups.value.map((item) => item.publicId === updated.publicId ? updated : item)
    message.value = t('iamPlatform.messages.groupUpdated')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function archiveSelectedGroup() {
  const group = selectedGroup.value
  if (!group || saving.value || !canEditSelectedGroup.value) {
    return
  }
  if (!window.confirm(t('iamPlatform.archive.confirm', { name: group.displayName || group.name }))) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await archivePlatformIamGroupItem(group.publicId)
    await load()
    message.value = t('iamPlatform.messages.groupArchived')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function savePolicies() {
  if (!selectedGroup.value || !canEditTenantPolicies.value) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    policies.value = await replacePlatformIamGroupTenantPolicyItems(selectedGroup.value.publicId, selectedTenantSlugs.value)
    message.value = t('iamPlatform.messages.allowlistSaved')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function createGroup() {
  creating.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const group = await createPlatformIamGroupItem({
      ...createForm.value,
      displayName: createForm.value.displayName || createForm.value.name,
    })
    groups.value = [group, ...groups.value]
    selectedGroupPublicId.value = group.publicId
    createForm.value = {
      name: '',
      displayName: '',
      description: '',
      groupType: 'access',
    }
    message.value = t('iamPlatform.messages.groupCreated')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    creating.value = false
  }
}

async function addPrincipal(kind: 'members' | 'owners') {
  const group = selectedGroup.value
  if (!group || !principalForm.value.userPublicId.trim() || saving.value || !canEditSelectedGroup.value) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const body = {
      userPublicId: principalForm.value.userPublicId.trim(),
      ...(principalForm.value.expiresAt ? { expiresAt: fromDateTimeLocal(principalForm.value.expiresAt) } : {}),
    }
    if (kind === 'members') {
      await addPlatformIamGroupMemberItem(group.publicId, body)
      message.value = t('iamPlatform.messages.memberAdded')
    } else {
      await addPlatformIamGroupOwnerItem(group.publicId, body)
      message.value = t('iamPlatform.messages.ownerAdded')
    }
    principalForm.value = { userPublicId: '', expiresAt: '' }
    await loadGroupDetail(group.publicId)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function removePrincipal(kind: 'members' | 'owners', userPublicId: string) {
  const group = selectedGroup.value
  if (!group || saving.value || !canEditSelectedGroup.value) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    if (kind === 'members') {
      await removePlatformIamGroupMemberItem(group.publicId, userPublicId)
      message.value = t('iamPlatform.messages.memberRemoved')
    } else {
      await removePlatformIamGroupOwnerItem(group.publicId, userPublicId)
      message.value = t('iamPlatform.messages.ownerRemoved')
    }
    await loadGroupDetail(group.publicId)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function saveMemberExpiry(member: IamGroupMemberBody) {
  const group = selectedGroup.value
  if (!group || saving.value || !canEditSelectedGroup.value) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const value = memberExpiryEdits.value[member.userPublicId] ?? ''
    await updatePlatformIamGroupMemberExpiryItem(group.publicId, member.userPublicId, {
      ...(value ? { expiresAt: fromDateTimeLocal(value) } : {}),
    })
    message.value = t('iamPlatform.messages.memberExpiryUpdated')
    await loadGroupDetail(group.publicId)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function saveTenantBinding() {
  const group = selectedGroup.value
  if (!group || !tenantBindingForm.value.tenantSlug || !tenantBindingForm.value.roleCode || saving.value || !canEditSelectedGroup.value) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const existing = tenantBindings.value
      .filter((binding) => binding.scopeTenantSlug === tenantBindingForm.value.tenantSlug && binding.status === 'active')
      .map((binding) => ({
        roleCode: binding.roleCode,
        expiresAt: binding.expiresAt,
        conditions: binding.conditions,
      }))
      .filter((binding) => binding.roleCode !== tenantBindingForm.value.roleCode)
    tenantBindings.value = await replacePlatformIamGroupBindingItems(group.publicId, {
      tenantSlug: tenantBindingForm.value.tenantSlug,
      items: [
        ...existing,
        {
          roleCode: tenantBindingForm.value.roleCode,
          ...(tenantBindingForm.value.expiresAt ? { expiresAt: fromDateTimeLocal(tenantBindingForm.value.expiresAt) } : {}),
        },
      ],
    })
    tenantBindingForm.value.expiresAt = ''
    message.value = t('iamPlatform.messages.bindingSaved')
    await loadGroupDetail(group.publicId)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function createResourceBinding(kind: Exclude<BindingKind, 'tenant'>) {
  const group = selectedGroup.value
  if (!group || saving.value || !canEditSelectedGroup.value) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    if (kind === 'drive') {
      await createPlatformIamGroupDriveBindingItem(group.publicId, {
        tenantSlug: driveBindingForm.value.tenantSlug,
        scopeType: driveBindingForm.value.scopeType,
        roleCode: driveBindingForm.value.roleCode,
        resourcePublicId: driveBindingForm.value.resourcePublicId.trim(),
        ...(driveBindingForm.value.expiresAt ? { expiresAt: fromDateTimeLocal(driveBindingForm.value.expiresAt) } : {}),
      })
      driveBindingForm.value.resourcePublicId = ''
      driveBindingForm.value.expiresAt = ''
    } else {
      await createPlatformIamGroupDataAccessBindingItem(group.publicId, {
        tenantSlug: dataBindingForm.value.tenantSlug,
        scopeType: dataBindingForm.value.scopeType,
        roleCode: dataBindingForm.value.roleCode,
        ...(dataBindingForm.value.resourcePublicId.trim() ? { resourcePublicId: dataBindingForm.value.resourcePublicId.trim() } : {}),
        ...(dataBindingForm.value.expiresAt ? { expiresAt: fromDateTimeLocal(dataBindingForm.value.expiresAt) } : {}),
      })
      dataBindingForm.value.resourcePublicId = ''
      dataBindingForm.value.expiresAt = ''
    }
    message.value = t('iamPlatform.messages.bindingSaved')
    await loadGroupDetail(group.publicId)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function deleteBinding(kind: BindingKind, bindingPublicId: string) {
  const group = selectedGroup.value
  if (!group || saving.value || !canEditSelectedGroup.value) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    if (kind === 'tenant') {
      await deletePlatformIamGroupBindingItem(group.publicId, bindingPublicId)
    } else if (kind === 'drive') {
      await deletePlatformIamGroupDriveBindingItem(group.publicId, bindingPublicId)
    } else {
      await deletePlatformIamGroupDataAccessBindingItem(group.publicId, bindingPublicId)
    }
    message.value = t('iamPlatform.messages.bindingRemoved')
    await loadGroupDetail(group.publicId)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

function groupTypeLabel(value: string) {
  const key = `iamGroups.groupTypes.${value}`
  return te(key) ? t(key) : value
}

function sourceLabel(value: string) {
  const key = `iamGroups.sources.${value}`
  return te(key) ? t(key) : value
}

function statusLabel(value: string) {
  const key = `iamGroups.statuses.${value}`
  return te(key) ? t(key) : value
}

function formatDate(value?: string) {
  return value ? d(new Date(value), 'short') : t('common.none')
}

function toDateTimeLocal(value?: string) {
  if (!value) {
    return ''
  }
  const date = new Date(value)
  const offsetMs = date.getTimezoneOffset() * 60 * 1000
  return new Date(date.getTime() - offsetMs).toISOString().slice(0, 16)
}

function fromDateTimeLocal(value: string) {
  return new Date(value).toISOString()
}
</script>

<template>
  <section class="stack iam-page">
    <PageHeader
      :eyebrow="t('iamPlatform.eyebrow')"
      :title="t('iamPlatform.groups.title')"
      :description="t('iamPlatform.groups.description')"
    >
      <template #actions>
        <button class="secondary-button" type="button" :disabled="loading" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('common.refreshing') : t('common.refresh') }}
        </button>
      </template>
    </PageHeader>

    <p v-if="errorMessage" class="error-message">{{ errorMessage }}</p>
    <p v-if="message" class="notice-message">{{ message }}</p>

    <section class="access-review-layout">
      <DataCard :title="t('iamPlatform.groups.listTitle', { count: groups.length })">
        <div v-if="groups.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">{{ t('iamGroups.columns.group') }}</th>
                <th scope="col">{{ t('iamGroups.columns.type') }}</th>
                <th scope="col">{{ t('iamGroups.columns.source') }}</th>
                <th scope="col">{{ t('common.status') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="group in groups"
                :key="group.publicId"
                class="access-review-row"
                :class="{ active: selectedGroup?.publicId === group.publicId }"
                @click="selectedGroupPublicId = group.publicId"
              >
                <td>
                  <strong>{{ group.displayName || group.name }}</strong>
                  <span class="cell-subtle">{{ group.publicId }}</span>
                </td>
                <td>{{ groupTypeLabel(group.groupType) }}</td>
                <td>{{ sourceLabel(group.source) }}</td>
                <td>
                  <StatusBadge :tone="group.status === 'active' ? 'success' : 'neutral'">
                    {{ statusLabel(group.status) }}
                  </StatusBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else :title="t('iamPlatform.groups.emptyTitle')" :message="loading ? t('common.loading') : t('iamPlatform.groups.emptyMessage')" />
      </DataCard>

      <aside class="panel stack">
        <template v-if="selectedGroup">
          <div class="section-heading-row">
            <div>
              <span class="status-pill">{{ sourceLabel(selectedGroup.source) }}</span>
              <h2>{{ selectedGroup.displayName || selectedGroup.name }}</h2>
              <p class="form-hint">{{ selectedGroup.publicId }}</p>
            </div>
            <IamHelpIconButton topic-key="permissionBinding" />
          </div>

          <p v-if="selectedGroup.source !== 'local'" class="notice-message">
            {{ t('iamPlatform.groups.externalReadOnly') }}
          </p>

          <div class="section-tabs iam-tab-buttons" role="tablist" :aria-label="t('iamPlatform.tabs.label')">
            <button
              v-for="tab in tabs"
              :key="tab.key"
              class="tab-button"
              type="button"
              :class="{ active: activeTab === tab.key }"
              @click="activeTab = tab.key"
            >
              {{ tab.label }}
              <span v-if="'count' in tab" class="status-pill">{{ tab.count }}</span>
            </button>
          </div>

          <p v-if="loadingDetail" class="form-hint">{{ t('common.loading') }}</p>

          <form v-if="activeTab === 'overview'" class="admin-form-grid" @submit.prevent="saveOverview">
            <label class="field">
              <span class="field-label">{{ t('iamGroups.fields.name') }}</span>
              <input v-model="editForm.name" class="field-input" required :disabled="!canEditSelectedGroup">
            </label>
            <label class="field">
              <span class="field-label">{{ t('iamGroups.fields.displayName') }}</span>
              <input v-model="editForm.displayName" class="field-input" :disabled="!canEditSelectedGroup">
            </label>
            <label class="field">
              <span class="field-label">{{ t('iamGroups.columns.type') }}</span>
              <select v-model="editForm.groupType" class="field-input" :disabled="!canEditSelectedGroup">
                <option value="access">{{ groupTypeLabel('access') }}</option>
                <option value="collaboration">{{ groupTypeLabel('collaboration') }}</option>
                <option value="enforcement">{{ groupTypeLabel('enforcement') }}</option>
                <option value="org">{{ groupTypeLabel('org') }}</option>
              </select>
            </label>
            <label class="field admin-form-wide">
              <span class="field-label">{{ t('iamGroups.fields.description') }}</span>
              <textarea v-model="editForm.description" class="field-input" rows="3" :disabled="!canEditSelectedGroup" />
            </label>
            <div class="iam-next-preview admin-form-wide">
              <div>
                <strong>{{ t('iamPlatform.impact.identityTitle') }}</strong>
                <span>{{ t('iamPlatform.impact.identityDescription') }}</span>
              </div>
              <div>
                <strong>{{ t('iamPlatform.impact.archiveTitle') }}</strong>
                <span>{{ t('iamPlatform.impact.archiveDescription') }}</span>
              </div>
            </div>
            <div class="iam-form-actions admin-form-wide">
              <button class="primary-button" type="submit" :disabled="saving || !canEditSelectedGroup">
                <Save :size="16" aria-hidden="true" />
                {{ saving ? t('common.saving') : t('common.save') }}
              </button>
              <button class="danger-button" type="button" :disabled="saving || !canEditSelectedGroup" @click="archiveSelectedGroup">
                <Archive :size="16" aria-hidden="true" />
                {{ t('iamPlatform.archive.action') }}
              </button>
            </div>
          </form>

          <section v-else-if="activeTab === 'members'" class="stack">
            <form class="admin-form-grid" @submit.prevent="addPrincipal('members')">
              <label class="field">
                <span class="field-label">{{ t('common.userPublicId') }}</span>
                <input v-model="principalForm.userPublicId" class="field-input" required :disabled="!canEditSelectedGroup">
              </label>
              <label class="field">
                <span class="field-label">{{ t('iamPlatform.fields.expiresAt') }} <IamHelpIconButton topic-key="expiresAt" /></span>
                <input v-model="principalForm.expiresAt" class="field-input" type="datetime-local" :disabled="!canEditSelectedGroup">
              </label>
              <div class="iam-form-actions admin-form-wide">
                <button class="primary-button" type="submit" :disabled="saving || !canEditSelectedGroup">
                  <Plus :size="16" aria-hidden="true" />
                  {{ t('iamPlatform.members.add') }}
                </button>
              </div>
            </form>
            <div v-if="members.length > 0" class="admin-table iam-table">
              <table>
                <thead>
                  <tr>
                    <th scope="col">{{ t('common.user') }}</th>
                    <th scope="col">{{ t('iamPlatform.fields.expiresAt') }}</th>
                    <th scope="col">{{ t('common.actions') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="member in members" :key="member.userPublicId">
                    <td>
                      <strong>{{ member.displayName || member.email }}</strong>
                      <span class="cell-subtle">{{ member.email }} / {{ member.userPublicId }}</span>
                    </td>
                    <td>
                      <div class="iam-expiry-editor">
                        <input v-model="memberExpiryEdits[member.userPublicId]" class="field-input" type="datetime-local" :disabled="!canEditSelectedGroup">
                        <button class="secondary-button compact" type="button" :disabled="saving || !canEditSelectedGroup" @click="saveMemberExpiry(member)">
                          {{ t('common.save') }}
                        </button>
                      </div>
                    </td>
                    <td>
                      <button class="icon-button danger" type="button" :disabled="saving || !canEditSelectedGroup" :aria-label="t('iamPlatform.members.remove')" @click="removePrincipal('members', member.userPublicId)">
                        <Trash2 :size="16" aria-hidden="true" />
                      </button>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <EmptyState v-else :title="t('iamPlatform.members.emptyTitle')" :message="t('iamPlatform.members.emptyMessage')" />
          </section>

          <section v-else-if="activeTab === 'owners'" class="stack">
            <form class="admin-form-grid" @submit.prevent="addPrincipal('owners')">
              <label class="field">
                <span class="field-label">{{ t('common.userPublicId') }}</span>
                <input v-model="principalForm.userPublicId" class="field-input" required :disabled="!canEditSelectedGroup">
              </label>
              <label class="field">
                <span class="field-label">{{ t('iamPlatform.fields.expiresAt') }}</span>
                <input v-model="principalForm.expiresAt" class="field-input" type="datetime-local" :disabled="!canEditSelectedGroup">
              </label>
              <div class="iam-form-actions admin-form-wide">
                <button class="primary-button" type="submit" :disabled="saving || !canEditSelectedGroup">
                  <Plus :size="16" aria-hidden="true" />
                  {{ t('iamPlatform.owners.add') }}
                </button>
              </div>
            </form>
            <div v-if="owners.length > 0" class="admin-table iam-table">
              <table>
                <thead>
                  <tr>
                    <th scope="col">{{ t('common.user') }}</th>
                    <th scope="col">{{ t('iamPlatform.fields.expiresAt') }}</th>
                    <th scope="col">{{ t('common.actions') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="owner in owners" :key="owner.userPublicId">
                    <td>
                      <strong>{{ owner.displayName || owner.email }}</strong>
                      <span class="cell-subtle">{{ owner.email }} / {{ owner.userPublicId }}</span>
                    </td>
                    <td>{{ formatDate(owner.expiresAt) }}</td>
                    <td>
                      <button class="icon-button danger" type="button" :disabled="saving || !canEditSelectedGroup" :aria-label="t('iamPlatform.owners.remove')" @click="removePrincipal('owners', owner.userPublicId)">
                        <Trash2 :size="16" aria-hidden="true" />
                      </button>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <EmptyState v-else :title="t('iamPlatform.owners.emptyTitle')" :message="t('iamPlatform.owners.emptyMessage')" />
          </section>

          <section v-else-if="activeTab === 'allowlist'" class="stack">
            <div class="section-heading-row">
              <div>
                <strong>{{ t('iamPlatform.allowlist.title') }}</strong>
                <p class="form-hint">{{ t('iamPlatform.allowlist.description') }}</p>
              </div>
              <IamHelpIconButton topic-key="permissionBinding" />
            </div>
            <div class="iam-role-grid">
              <label v-for="tenant in tenants" :key="tenant.slug" class="iam-choice-card">
                <input v-model="selectedTenantSlugs" type="checkbox" :value="tenant.slug">
                <span>
                  <strong>{{ tenant.displayName }}</strong>
                  <small>{{ tenant.slug }}</small>
                </span>
              </label>
            </div>
            <div class="iam-form-actions">
              <button class="primary-button" type="button" :disabled="saving || !canEditTenantPolicies" @click="savePolicies">
                <Save :size="16" aria-hidden="true" />
                {{ saving ? t('common.saving') : t('iamPlatform.allowlist.save') }}
              </button>
            </div>
          </section>

          <section v-else class="stack">
            <div class="iam-next-preview">
              <div>
                <strong>{{ t('iamPlatform.bindings.reviewTitle') }}</strong>
                <span>{{ t('iamPlatform.bindings.reviewDescription', { tenant: selectedTenantDisplay || t('common.none') }) }}</span>
              </div>
              <div>
                <strong>{{ t('iamPlatform.bindings.conditionTitle') }}</strong>
                <span>{{ t('iamPlatform.bindings.conditionDescription') }}</span>
              </div>
            </div>

            <DataCard :title="t('iamPlatform.bindings.tenantTitle')">
              <form class="admin-form-grid" @submit.prevent="saveTenantBinding">
                <label class="field">
                  <span class="field-label">{{ t('common.activeTenant') }}</span>
                  <select v-model="tenantBindingForm.tenantSlug" class="field-input" required>
                    <option v-for="tenant in tenants" :key="tenant.slug" :value="tenant.slug">{{ tenant.displayName }} / {{ tenant.slug }}</option>
                  </select>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('iamPlatform.fields.roleCode') }}</span>
                  <select v-model="tenantBindingForm.roleCode" class="field-input" required>
                    <option v-for="role in tenantRoleOptions" :key="role" :value="role">{{ role }}</option>
                  </select>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('iamPlatform.fields.expiresAt') }}</span>
                  <input v-model="tenantBindingForm.expiresAt" class="field-input" type="datetime-local">
                </label>
                <div class="iam-form-actions admin-form-wide">
                  <button class="primary-button" type="submit" :disabled="saving || !canEditSelectedGroup">
                    <Plus :size="16" aria-hidden="true" />
                    {{ t('iamPlatform.bindings.addTenant') }}
                  </button>
                </div>
              </form>
            </DataCard>

            <DataCard :title="t('iamPlatform.bindings.driveTitle')">
              <form class="admin-form-grid" @submit.prevent="createResourceBinding('drive')">
                <label class="field">
                  <span class="field-label">{{ t('common.activeTenant') }}</span>
                  <select v-model="driveBindingForm.tenantSlug" class="field-input" required>
                    <option v-for="tenant in tenants" :key="tenant.slug" :value="tenant.slug">{{ tenant.displayName }} / {{ tenant.slug }}</option>
                  </select>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('iamPlatform.fields.scopeType') }}</span>
                  <select v-model="driveBindingForm.scopeType" class="field-input">
                    <option v-for="scope in driveScopeOptions" :key="scope" :value="scope">{{ scope }}</option>
                  </select>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('iamPlatform.fields.roleCode') }}</span>
                  <select v-model="driveBindingForm.roleCode" class="field-input">
                    <option v-for="role in driveRoleOptions" :key="role" :value="role">{{ role }}</option>
                  </select>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('iamPlatform.fields.resourcePublicId') }}</span>
                  <input v-model="driveBindingForm.resourcePublicId" class="field-input" required>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('iamPlatform.fields.expiresAt') }}</span>
                  <input v-model="driveBindingForm.expiresAt" class="field-input" type="datetime-local">
                </label>
                <div class="iam-form-actions admin-form-wide">
                  <button class="primary-button" type="submit" :disabled="saving || !canEditSelectedGroup">
                    <Plus :size="16" aria-hidden="true" />
                    {{ t('iamPlatform.bindings.addDrive') }}
                  </button>
                </div>
              </form>
            </DataCard>

            <DataCard :title="t('iamPlatform.bindings.dataTitle')">
              <form class="admin-form-grid" @submit.prevent="createResourceBinding('data_access')">
                <label class="field">
                  <span class="field-label">{{ t('common.activeTenant') }}</span>
                  <select v-model="dataBindingForm.tenantSlug" class="field-input" required>
                    <option v-for="tenant in tenants" :key="tenant.slug" :value="tenant.slug">{{ tenant.displayName }} / {{ tenant.slug }}</option>
                  </select>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('iamPlatform.fields.scopeType') }}</span>
                  <select v-model="dataBindingForm.scopeType" class="field-input">
                    <option v-for="scope in dataScopeOptions" :key="scope" :value="scope">{{ scope }}</option>
                  </select>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('iamPlatform.fields.roleCode') }}</span>
                  <select v-model="dataBindingForm.roleCode" class="field-input">
                    <option v-for="role in dataRoleOptions" :key="role" :value="role">{{ role }}</option>
                  </select>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('iamPlatform.fields.resourcePublicId') }}</span>
                  <input v-model="dataBindingForm.resourcePublicId" class="field-input" :placeholder="t('iamPlatform.bindings.resourceOptional')">
                </label>
                <label class="field">
                  <span class="field-label">{{ t('iamPlatform.fields.expiresAt') }}</span>
                  <input v-model="dataBindingForm.expiresAt" class="field-input" type="datetime-local">
                </label>
                <div class="iam-form-actions admin-form-wide">
                  <button class="primary-button" type="submit" :disabled="saving || !canEditSelectedGroup">
                    <Plus :size="16" aria-hidden="true" />
                    {{ t('iamPlatform.bindings.addData') }}
                  </button>
                </div>
              </form>
            </DataCard>

            <div class="admin-table iam-table">
              <table>
                <thead>
                  <tr>
                    <th scope="col">{{ t('iamPlatform.fields.bindingKind') }}</th>
                    <th scope="col">{{ t('common.activeTenant') }}</th>
                    <th scope="col">{{ t('iamPlatform.fields.scopeType') }}</th>
                    <th scope="col">{{ t('iamPlatform.fields.roleCode') }}</th>
                    <th scope="col">{{ t('iamPlatform.fields.expiresAt') }}</th>
                    <th scope="col">{{ t('common.actions') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="binding in tenantBindings" :key="binding.publicId">
                    <td>{{ t('iamPlatform.bindingKinds.tenant') }}</td>
                    <td>{{ binding.scopeTenantDisplayName || binding.scopeTenantSlug }}</td>
                    <td>{{ binding.scopeType }}</td>
                    <td class="monospace-cell">{{ binding.roleCode }}</td>
                    <td>{{ formatDate(binding.expiresAt) }}</td>
                    <td>
                      <button class="icon-button danger" type="button" :disabled="saving || !canEditSelectedGroup" :aria-label="t('common.delete')" @click="deleteBinding('tenant', binding.publicId)">
                        <Trash2 :size="16" aria-hidden="true" />
                      </button>
                    </td>
                  </tr>
                  <tr v-for="binding in driveBindings" :key="binding.publicId">
                    <td>{{ t('iamPlatform.bindingKinds.drive') }}</td>
                    <td>{{ binding.scopeTenantDisplayName || binding.scopeTenantSlug }}</td>
                    <td>{{ binding.scopeType }} / {{ binding.resourceName || binding.resourcePublicId }}</td>
                    <td class="monospace-cell">{{ binding.roleCode }}</td>
                    <td>{{ formatDate(binding.expiresAt) }}</td>
                    <td>
                      <button class="icon-button danger" type="button" :disabled="saving || !canEditSelectedGroup" :aria-label="t('common.delete')" @click="deleteBinding('drive', binding.publicId)">
                        <Trash2 :size="16" aria-hidden="true" />
                      </button>
                    </td>
                  </tr>
                  <tr v-for="binding in dataBindings" :key="binding.publicId">
                    <td>{{ t('iamPlatform.bindingKinds.dataAccess') }}</td>
                    <td>{{ binding.scopeTenantDisplayName || binding.scopeTenantSlug }}</td>
                    <td>{{ binding.scopeType }} / {{ binding.resourceName || binding.resourcePublicId || t('common.all') }}</td>
                    <td class="monospace-cell">{{ binding.roleCode }}</td>
                    <td>{{ formatDate(binding.expiresAt) }}</td>
                    <td>
                      <button class="icon-button danger" type="button" :disabled="saving || !canEditSelectedGroup" :aria-label="t('common.delete')" @click="deleteBinding('data_access', binding.publicId)">
                        <Trash2 :size="16" aria-hidden="true" />
                      </button>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>
        </template>
      </aside>
    </section>

    <DataCard :title="t('iamPlatform.groups.createTitle')">
      <form class="admin-form-grid" @submit.prevent="createGroup">
        <label class="field">
          <span class="field-label">{{ t('iamGroups.fields.name') }}</span>
          <input v-model="createForm.name" class="field-input" required autocomplete="off">
        </label>
        <label class="field">
          <span class="field-label">{{ t('iamGroups.fields.displayName') }}</span>
          <input v-model="createForm.displayName" class="field-input" autocomplete="off">
        </label>
        <label class="field admin-form-wide">
          <span class="field-label">{{ t('iamGroups.fields.description') }}</span>
          <textarea v-model="createForm.description" class="field-input" rows="3" />
        </label>
        <div class="iam-form-actions admin-form-wide">
          <button class="primary-button" type="submit" :disabled="creating || !createForm.name.trim()">
            <Plus :size="16" aria-hidden="true" />
            {{ creating ? t('common.saving') : t('iamPlatform.groups.create') }}
          </button>
        </div>
      </form>
    </DataCard>

    <DataCard :title="t('iamPlatform.externalGroups.title')" :subtitle="t('iamPlatform.externalGroups.description')">
      <div v-if="externalGroups.length > 0" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">{{ t('iamGroups.columns.group') }}</th>
              <th scope="col">{{ t('iamGroups.columns.source') }}</th>
              <th scope="col">{{ t('iamGroups.columns.users') }}</th>
              <th scope="col">{{ t('common.status') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="group in externalGroups" :key="group.publicId">
              <td>{{ group.displayName || group.name }}</td>
              <td>{{ sourceLabel(group.source) }}</td>
              <td>{{ (group.members ?? []).length }}</td>
              <td>
                <StatusBadge :tone="group.status === 'active' ? 'success' : 'neutral'">
                  {{ statusLabel(group.status) }}
                </StatusBadge>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <EmptyState v-else :title="t('iamPlatform.externalGroups.emptyTitle')" :message="t('iamPlatform.externalGroups.emptyMessage')" />
    </DataCard>
  </section>
</template>
