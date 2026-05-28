<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Archive, Check, Pencil, Plus, RefreshCw, Save, Trash2, X } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import {
  addTenantIamGroupMemberItem,
  addTenantIamGroupOwnerItem,
  approveTenantIamGroupJoinRequestItem,
  archiveTenantIamGroupItem,
  deleteTenantIamGroupDataAccessBindingItem,
  deleteTenantIamGroupDriveBindingItem,
  deleteTenantIamGroupTenantRoleBinding,
  fetchTenantIamGroupDetail,
  iamGroupPermissionRows,
  removeTenantIamGroupMemberItem,
  removeTenantIamGroupOwnerItem,
  rejectTenantIamGroupJoinRequestItem,
  updateTenantIamGroupItem,
  updateTenantIamGroupMemberExpiryItem,
  type IamGroupDetail,
  type IamGroupPermissionRow,
} from '../api/iam'
import type { IamGroupMemberBody, TenantAdminMembershipBody } from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import IamHelpIconButton from '../components/IamHelpIconButton.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'
import { useTenantAdminStore } from '../stores/tenant-admin'

type DetailTab = 'members' | 'owners' | 'permissions' | 'joinRequests'
type PrincipalKind = 'members' | 'owners'
type EditableGroupType = 'org' | 'access' | 'collaboration' | 'enforcement'

const route = useRoute()
const router = useRouter()
const { d, n, t, te } = useI18n()
const tenantAdminStore = useTenantAdminStore()
const { activeTenant, hasAccess, loadIamAccess } = useIamAccess()

const detail = ref<IamGroupDetail | null>(null)
const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const selectedMember = ref('')
const selectedOwner = ref('')
const editingGroup = ref(false)
const groupForm = ref({
  name: '',
  displayName: '',
  description: '',
  groupType: 'org' as EditableGroupType,
})
const memberExpiryEdits = ref<Record<string, string>>({})
const joinDecisionNotes = ref<Record<string, string>>({})
const joinApprovedExpiryEdits = ref<Record<string, string>>({})

const groupPublicId = computed(() => String(route.params.groupPublicId ?? ''))
const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const group = computed(() => detail.value?.group ?? null)
const canEditGroup = computed(() => group.value?.source === 'local' && group.value?.status === 'active')
const memberships = computed<TenantAdminMembershipBody[]>(() => (
  tenantAdminStore.current?.tenant.slug === activeTenantSlug.value
    ? (tenantAdminStore.current.memberships ?? []).filter((member) => !member.deactivated)
    : []
))
const memberCandidates = computed(() => candidates(detail.value?.members ?? []))
const ownerCandidates = computed(() => candidates(detail.value?.owners ?? []))
const permissions = computed(() => (detail.value ? iamGroupPermissionRows(detail.value) : []))
const permissionCount = computed(() => permissions.value.length)
const activeTab = computed<DetailTab>(() => {
  const requested = String(route.query.tab ?? 'members')
  return isDetailTab(requested) ? requested : 'members'
})
const tabs = computed(() => [
  { key: 'members' as const, label: t('iamGroups.tabs.members'), count: detail.value?.members.length ?? 0 },
  { key: 'owners' as const, label: t('iamGroups.tabs.owners'), count: detail.value?.owners.length ?? 0 },
  { key: 'permissions' as const, label: t('iamGroups.tabs.permissions'), count: permissionCount.value },
  { key: 'joinRequests' as const, label: t('iamGroups.tabs.joinRequests'), count: detail.value?.joinRequests.length ?? 0 },
])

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
      tenantAdminStore.loadOne(activeTenantSlug.value).catch(() => undefined),
    ])
    detail.value = groupDetail
    syncGroupForm()
    syncMemberExpiryEdits()
    syncJoinApprovedExpiryEdits()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

function syncGroupForm() {
  if (!group.value) {
    return
  }
  groupForm.value = {
    name: group.value.name,
    displayName: group.value.displayName ?? '',
    description: group.value.description ?? '',
    groupType: editableGroupType(group.value.groupType),
  }
}

function editableGroupType(value: string): EditableGroupType {
  return value === 'access' || value === 'collaboration' || value === 'enforcement' ? value : 'org'
}

function syncMemberExpiryEdits() {
  const next: Record<string, string> = {}
  for (const member of detail.value?.members ?? []) {
    next[member.userPublicId] = toDateTimeLocal(member.expiresAt)
  }
  memberExpiryEdits.value = next
}

function syncJoinApprovedExpiryEdits() {
  const next: Record<string, string> = {}
  for (const request of detail.value?.joinRequests ?? []) {
    next[request.publicId] = toDateTimeLocal(request.requestedExpiresAt)
  }
  joinApprovedExpiryEdits.value = next
}

function candidates(existing: IamGroupMemberBody[]) {
  const selected = new Set(existing.map((item) => item.userPublicId))
  return memberships.value.filter((member) => !selected.has(member.userPublicId))
}

function isDetailTab(value: string): value is DetailTab {
  return value === 'members' || value === 'owners' || value === 'permissions' || value === 'joinRequests'
}

function tabRoute(tab: DetailTab) {
  return {
    name: 'iam-group-detail',
    params: { groupPublicId: groupPublicId.value },
    query: tab === 'members' ? {} : { tab },
  }
}

async function addPrincipal(kind: PrincipalKind) {
  const userPublicId = kind === 'members' ? selectedMember.value : selectedOwner.value
  if (!activeTenantSlug.value || !groupPublicId.value || !userPublicId || saving.value || !canEditGroup.value) {
    return
  }

  saving.value = true
  errorMessage.value = ''
  try {
    if (kind === 'members') {
      await addTenantIamGroupMemberItem(activeTenantSlug.value, groupPublicId.value, { userPublicId })
      selectedMember.value = ''
    } else {
      await addTenantIamGroupOwnerItem(activeTenantSlug.value, groupPublicId.value, { userPublicId })
      selectedOwner.value = ''
    }
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function removePrincipal(kind: PrincipalKind, userPublicId: string) {
  if (!activeTenantSlug.value || !groupPublicId.value || saving.value || !canEditGroup.value) {
    return
  }

  saving.value = true
  errorMessage.value = ''
  try {
    if (kind === 'members') {
      await removeTenantIamGroupMemberItem(activeTenantSlug.value, groupPublicId.value, userPublicId)
    } else {
      await removeTenantIamGroupOwnerItem(activeTenantSlug.value, groupPublicId.value, userPublicId)
    }
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function archiveGroup() {
  if (!activeTenantSlug.value || !groupPublicId.value || saving.value) {
    return
  }
  if (!window.confirm(t('iamGroups.archiveConfirm'))) {
    return
  }

  saving.value = true
  errorMessage.value = ''
  try {
    await archiveTenantIamGroupItem(activeTenantSlug.value, groupPublicId.value)
    await router.push('/iam/groups')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

function startGroupEdit() {
  syncGroupForm()
  editingGroup.value = true
}

function cancelGroupEdit() {
  syncGroupForm()
  editingGroup.value = false
}

async function saveGroupEdit() {
  if (!activeTenantSlug.value || !groupPublicId.value || !canEditGroup.value || saving.value) {
    return
  }

  saving.value = true
  errorMessage.value = ''
  try {
    await updateTenantIamGroupItem(activeTenantSlug.value, groupPublicId.value, {
      name: groupForm.value.name.trim(),
      displayName: groupForm.value.displayName.trim() || undefined,
      description: groupForm.value.description.trim() || undefined,
      groupType: groupForm.value.groupType,
    })
    editingGroup.value = false
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function saveMemberExpiry(member: IamGroupMemberBody) {
  if (!activeTenantSlug.value || !groupPublicId.value || saving.value || !canEditGroup.value) {
    return
  }

  saving.value = true
  errorMessage.value = ''
  try {
    const value = memberExpiryEdits.value[member.userPublicId] ?? ''
    await updateTenantIamGroupMemberExpiryItem(activeTenantSlug.value, groupPublicId.value, member.userPublicId, {
      ...(value ? { expiresAt: fromDateTimeLocal(value) } : {}),
    })
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function decideJoinRequest(requestPublicId: string, decision: 'approve' | 'reject') {
  if (!activeTenantSlug.value || !groupPublicId.value || saving.value) {
    return
  }

  saving.value = true
  errorMessage.value = ''
  try {
    const approvedExpiresAt = joinApprovedExpiryEdits.value[requestPublicId]
    const body = {
      decisionNote: joinDecisionNotes.value[requestPublicId]?.trim() || undefined,
      ...(decision === 'approve' && approvedExpiresAt ? { approvedExpiresAt: fromDateTimeLocal(approvedExpiresAt) } : {}),
    }
    if (decision === 'approve') {
      await approveTenantIamGroupJoinRequestItem(activeTenantSlug.value, groupPublicId.value, requestPublicId, body)
    } else {
      await rejectTenantIamGroupJoinRequestItem(activeTenantSlug.value, groupPublicId.value, requestPublicId, body)
    }
    joinDecisionNotes.value[requestPublicId] = ''
    joinApprovedExpiryEdits.value[requestPublicId] = ''
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function removePermission(permission: IamGroupPermissionRow) {
  if (!activeTenantSlug.value || !groupPublicId.value || saving.value) {
    return
  }
  if (!window.confirm(t('iamGroups.permissionDeleteConfirm', { policy: permission.policyName }))) {
    return
  }

  saving.value = true
  errorMessage.value = ''
  try {
    if (permission.kind === 'tenant_role') {
      await deleteTenantIamGroupTenantRoleBinding(activeTenantSlug.value, groupPublicId.value, permission.publicId)
    } else if (permission.kind === 'drive') {
      await deleteTenantIamGroupDriveBindingItem(activeTenantSlug.value, groupPublicId.value, permission.publicId)
    } else {
      await deleteTenantIamGroupDataAccessBindingItem(activeTenantSlug.value, groupPublicId.value, permission.publicId)
    }
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

function permissionKindLabel(kind: IamGroupPermissionRow['kind']) {
  if (kind === 'tenant_role') {
    return t('iamGroups.permissionKinds.tenantRole')
  }
  if (kind === 'drive') {
    return t('iamGroups.permissionKinds.drive')
  }
  return t('iamGroups.permissionKinds.dataAccess')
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

function joinRequestStatusLabel(value: string) {
  const key = `iamJoinRequests.status.${value}`
  return te(key) ? t(key) : value
}

function scopeTypeLabel(value: string) {
  const key = `iamGroups.scopeTypes.${value}`
  return te(key) ? t(key) : value
}

function groupLabel() {
  return group.value ? group.value.displayName || group.value.name : t('iamGroups.detailFallbackTitle')
}

function formatDate(value?: string) {
  return value ? d(new Date(value), 'short') : t('common.none')
}

function toDateTimeLocal(value?: string) {
  if (!value) {
    return ''
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return ''
  }
  const pad = (part: number) => String(part).padStart(2, '0')
  return [
    date.getFullYear(),
    pad(date.getMonth() + 1),
    pad(date.getDate()),
  ].join('-') + `T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function fromDateTimeLocal(value: string) {
  return new Date(value).toISOString()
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
      :title="groupLabel()"
      :description="activeTenant ? t('iamGroups.detailDescription', { tenant: `${activeTenant.displayName} / ${activeTenant.slug}` }) : t('iamGroups.noActiveTenant')"
    >
      <template #actions>
        <RouterLink class="secondary-button link-button" to="/iam/groups">
          <ArrowLeft :size="16" aria-hidden="true" />
          {{ t('iamGroups.backToGroups') }}
        </RouterLink>
        <button class="secondary-button" :disabled="loading" type="button" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('common.refreshing') : t('common.refresh') }}
        </button>
        <button v-if="group?.status === 'active'" class="secondary-button danger" :disabled="saving" type="button" @click="archiveGroup">
          <Archive :size="16" aria-hidden="true" />
          {{ t('iamGroups.archiveGroup') }}
        </button>
      </template>
    </PageHeader>

    <p v-if="errorMessage" class="error-message">
      {{ errorMessage }}
    </p>

    <DataCard v-if="group" :title="t('iamGroups.overviewTitle')">
      <template #actions>
        <button v-if="canEditGroup && !editingGroup" class="secondary-button" :disabled="saving" type="button" @click="startGroupEdit">
          <Pencil :size="16" aria-hidden="true" />
          {{ t('common.edit') }}
        </button>
      </template>

      <p v-if="!canEditGroup" class="form-hint">
        {{ t('iamGroups.readOnlyGroupMessage') }}
      </p>

      <div v-if="editingGroup" class="admin-form">
        <label class="field">
          <span class="field-label">{{ t('iamGroups.fields.name') }}</span>
          <input v-model="groupForm.name" class="field-input" required maxlength="160">
        </label>
        <label class="field">
          <span class="field-label">{{ t('iamGroups.fields.displayName') }}</span>
          <input v-model="groupForm.displayName" class="field-input" maxlength="200">
        </label>
        <label class="field">
          <span class="field-label">{{ t('iamGroups.fields.groupType') }}</span>
          <select v-model="groupForm.groupType" class="field-input">
            <option value="org">{{ t('iamGroups.groupTypes.org') }}</option>
            <option value="access">{{ t('iamGroups.groupTypes.access') }}</option>
            <option value="collaboration">{{ t('iamGroups.groupTypes.collaboration') }}</option>
            <option value="enforcement">{{ t('iamGroups.groupTypes.enforcement') }}</option>
          </select>
        </label>
        <label class="field admin-form-wide">
          <span class="field-label">{{ t('iamGroups.fields.description') }}</span>
          <textarea v-model="groupForm.description" class="field-input" rows="3" maxlength="2000"></textarea>
        </label>
        <div class="iam-form-actions admin-form-wide">
          <button class="secondary-button" :disabled="saving" type="button" @click="cancelGroupEdit">
            <X :size="16" aria-hidden="true" />
            {{ t('common.cancel') }}
          </button>
          <button class="primary-button" :disabled="saving || !groupForm.name.trim()" type="button" @click="saveGroupEdit">
            <Save :size="16" aria-hidden="true" />
            {{ saving ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </div>

      <dl v-else class="iam-overview-grid">
        <div>
          <dt>{{ t('iamGroups.fields.name') }}</dt>
          <dd>
            <strong>{{ group.name }}</strong>
            <span>{{ group.displayName || group.name }}</span>
          </dd>
        </div>
        <div>
          <dt>
            {{ t('iamGroups.fields.groupType') }}
            <IamHelpIconButton topic-key="tenantGroup" />
          </dt>
          <dd>{{ groupTypeLabel(group.groupType) }}</dd>
        </div>
        <div>
          <dt>
            {{ t('iamGroups.fields.source') }}
            <IamHelpIconButton topic-key="externalManagedGroup" />
          </dt>
          <dd>{{ sourceLabel(group.source) }}</dd>
        </div>
        <div>
          <dt>{{ t('common.status') }}</dt>
          <dd>
            <StatusBadge :tone="group.status === 'active' ? 'success' : 'warning'">
              {{ statusLabel(group.status) }}
            </StatusBadge>
          </dd>
        </div>
        <div>
          <dt>{{ t('iamGroups.fields.permissions') }}</dt>
          <dd>{{ n(permissionCount, 'integer') }}</dd>
        </div>
        <div>
          <dt>{{ t('common.created') }}</dt>
          <dd>{{ formatDate(group.createdAt) }}</dd>
        </div>
        <div>
          <dt>{{ t('common.updated') }}</dt>
          <dd>{{ formatDate(group.updatedAt) }}</dd>
        </div>
        <div>
          <dt>{{ t('common.publicId') }}</dt>
          <dd class="monospace-cell">{{ group.publicId }}</dd>
        </div>
      </dl>
    </DataCard>

    <DataCard v-if="detail">
      <div class="section-tabs iam-tab-buttons" role="tablist" :aria-label="t('iamGroups.detailTabsLabel')">
        <RouterLink
          v-for="tab in tabs"
          :key="tab.key"
          :to="tabRoute(tab.key)"
          :class="{ active: activeTab === tab.key }"
          role="tab"
          :aria-selected="activeTab === tab.key"
        >
          {{ tab.label }}
          <span>{{ n(tab.count, 'integer') }}</span>
        </RouterLink>
      </div>

      <section v-if="activeTab === 'members'" class="stack">
        <div class="iam-principal-toolbar">
          <select v-model="selectedMember" class="field-input" :disabled="!canEditGroup">
            <option value="">{{ t('iamGroups.selectMember') }}</option>
            <option v-for="member in memberCandidates" :key="member.userPublicId" :value="member.userPublicId">
              {{ member.displayName || member.email }} / {{ member.email }}
            </option>
          </select>
          <button class="primary-button" :disabled="!selectedMember || saving || !canEditGroup" type="button" @click="addPrincipal('members')">
            <Plus :size="16" aria-hidden="true" />
            {{ t('iamGroups.addMember') }}
          </button>
        </div>
        <div v-if="detail.members.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">{{ t('common.user') }}</th>
                <th scope="col">{{ t('common.userPublicId') }}</th>
                <th scope="col">{{ t('iamGroups.columns.expires') }}</th>
                <th scope="col">{{ t('common.created') }}</th>
                <th scope="col">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="member in detail.members" :key="member.userPublicId">
                <td>
                  <strong>{{ member.displayName || member.email }}</strong>
                  <span class="cell-subtle">{{ member.email }}</span>
                </td>
                <td class="monospace-cell">{{ member.userPublicId }}</td>
                <td>
                  <div class="iam-expiry-editor">
                    <input
                      v-model="memberExpiryEdits[member.userPublicId]"
                      class="field-input"
                      type="datetime-local"
                      :disabled="!canEditGroup"
                      :aria-label="t('iamGroups.editMemberExpiry')"
                    >
                    <button class="icon-button" :disabled="saving || !canEditGroup" :aria-label="t('iamGroups.saveMemberExpiry')" type="button" @click="saveMemberExpiry(member)">
                      <Save :size="16" aria-hidden="true" />
                    </button>
                    <button class="icon-button" :disabled="saving || !canEditGroup" :aria-label="t('iamGroups.clearMemberExpiry')" type="button" @click="memberExpiryEdits[member.userPublicId] = ''; saveMemberExpiry(member)">
                      <X :size="16" aria-hidden="true" />
                    </button>
                  </div>
                  <span class="cell-subtle">{{ formatDate(member.expiresAt) }}</span>
                </td>
                <td>{{ formatDate(member.createdAt) }}</td>
                <td>
                  <button class="icon-button danger" :disabled="saving || !canEditGroup" :aria-label="t('iamGroups.removeMember')" type="button" @click="removePrincipal('members', member.userPublicId)">
                    <Trash2 :size="16" aria-hidden="true" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else :title="t('iamGroups.emptyMembersTitle')" :message="t('iamGroups.emptyMembersMessage')" />
      </section>

      <section v-else-if="activeTab === 'owners'" class="stack">
        <div class="iam-principal-toolbar">
          <select v-model="selectedOwner" class="field-input" :disabled="!canEditGroup">
            <option value="">{{ t('iamGroups.selectOwner') }}</option>
            <option v-for="member in ownerCandidates" :key="member.userPublicId" :value="member.userPublicId">
              {{ member.displayName || member.email }} / {{ member.email }}
            </option>
          </select>
          <button class="primary-button" :disabled="!selectedOwner || saving || !canEditGroup" type="button" @click="addPrincipal('owners')">
            <Plus :size="16" aria-hidden="true" />
            {{ t('iamGroups.addOwner') }}
          </button>
          <IamHelpIconButton topic-key="groupOwner" />
        </div>
        <div v-if="detail.owners.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">{{ t('common.user') }}</th>
                <th scope="col">{{ t('common.userPublicId') }}</th>
                <th scope="col">{{ t('iamGroups.columns.expires') }}</th>
                <th scope="col">{{ t('common.created') }}</th>
                <th scope="col">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="owner in detail.owners" :key="owner.userPublicId">
                <td>
                  <strong>{{ owner.displayName || owner.email }}</strong>
                  <span class="cell-subtle">{{ owner.email }}</span>
                </td>
                <td class="monospace-cell">{{ owner.userPublicId }}</td>
                <td>{{ formatDate(owner.expiresAt) }}</td>
                <td>{{ formatDate(owner.createdAt) }}</td>
                <td>
                  <button class="icon-button danger" :disabled="saving || !canEditGroup" :aria-label="t('iamGroups.removeOwner')" type="button" @click="removePrincipal('owners', owner.userPublicId)">
                    <Trash2 :size="16" aria-hidden="true" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else :title="t('iamGroups.emptyOwnersTitle')" :message="t('iamGroups.emptyOwnersMessage')" />
      </section>

      <section v-else-if="activeTab === 'permissions'" class="stack">
        <div class="iam-principal-toolbar">
          <RouterLink class="primary-button link-button" :to="`/iam/groups/${groupPublicId}/permissions/new`">
            <Plus :size="16" aria-hidden="true" />
            {{ t('iamGroups.addPermission') }}
          </RouterLink>
        </div>
        <div v-if="permissions.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">{{ t('iamGroups.columns.policy') }}</th>
                <th scope="col">{{ t('iamGroups.columns.type') }}</th>
                <th scope="col">{{ t('iamGroups.columns.resource') }}</th>
                <th scope="col">{{ t('iamGroups.columns.scope') }}</th>
                <th scope="col">{{ t('iamGroups.columns.role') }}</th>
                <th scope="col">{{ t('common.status') }}</th>
                <th scope="col">
                  {{ t('iamGroups.columns.expires') }}
                  <IamHelpIconButton topic-key="expiresAt" />
                </th>
                <th scope="col">
                  {{ t('iamPolicyConditions.title') }}
                  <IamHelpIconButton topic-key="policyCondition" />
                </th>
                <th scope="col">{{ t('common.updated') }}</th>
                <th scope="col">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="permission in permissions" :key="permission.key">
                <td class="monospace-cell">{{ permission.policyName }}</td>
                <td>{{ permissionKindLabel(permission.kind) }}</td>
                <td>{{ permission.target }}</td>
                <td>{{ scopeTypeLabel(permission.scopeType) }}</td>
                <td class="monospace-cell">{{ permission.roleCode }}</td>
                <td>
                  <StatusBadge :tone="permission.status === 'active' ? 'success' : 'warning'">
                    {{ statusLabel(permission.status) }}
                  </StatusBadge>
                </td>
                <td>
                  {{ formatDate(permission.expiresAt) }}
                </td>
                <td class="monospace-cell">{{ permission.conditions ? Object.keys(permission.conditions).join(', ') : '-' }}</td>
                <td>{{ formatDate(permission.updatedAt) }}</td>
                <td>
                  <button class="icon-button danger" :disabled="saving" :aria-label="t('iamGroups.removePermission')" type="button" @click="removePermission(permission)">
                    <Trash2 :size="16" aria-hidden="true" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else :title="t('iamGroups.emptyPermissionsTitle')" :message="t('iamGroups.emptyPermissionsMessage')">
          <template #actions>
            <RouterLink class="primary-button link-button" :to="`/iam/groups/${groupPublicId}/permissions/new`">
              <Plus :size="16" aria-hidden="true" />
              {{ t('iamGroups.addPermission') }}
            </RouterLink>
          </template>
        </EmptyState>
      </section>

      <section v-else>
        <div class="iam-principal-toolbar">
          <IamHelpIconButton topic-key="accessReview" />
        </div>
        <div v-if="detail.joinRequests.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">{{ t('common.user') }}</th>
                <th scope="col">{{ t('iamJoinRequests.fields.reason') }}</th>
                <th scope="col">{{ t('common.status') }}</th>
                <th scope="col">
                  {{ t('iamJoinRequests.fields.requestedExpiresAt') }}
                  <IamHelpIconButton topic-key="expiresAt" />
                </th>
                <th scope="col">
                  {{ t('iamJoinRequests.fields.approvedExpiresAt') }}
                  <IamHelpIconButton topic-key="expiresAt" />
                </th>
                <th scope="col">{{ t('iamGroups.columns.decisionNote') }}</th>
                <th scope="col">{{ t('common.created') }}</th>
                <th scope="col">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="request in detail.joinRequests" :key="request.publicId">
                <td>
                  <strong>{{ request.requesterDisplayName || request.requesterEmail }}</strong>
                  <span class="cell-subtle">{{ request.requesterEmail }}</span>
                </td>
                <td>{{ request.reason || '-' }}</td>
                <td>
                  <StatusBadge :tone="request.status === 'pending' ? 'warning' : 'neutral'">
                    {{ joinRequestStatusLabel(request.status) }}
                  </StatusBadge>
                </td>
                <td>{{ formatDate(request.requestedExpiresAt) }}</td>
                <td>
                  <input
                    v-if="request.status === 'pending'"
                    v-model="joinApprovedExpiryEdits[request.publicId]"
                    class="field-input"
                    type="datetime-local"
                    :aria-label="t('iamJoinRequests.fields.approvedExpiresAt')"
                  >
                  <span v-else>{{ formatDate(request.requestedExpiresAt) }}</span>
                </td>
                <td>
                  <textarea
                    v-if="request.status === 'pending'"
                    v-model="joinDecisionNotes[request.publicId]"
                    class="field-input iam-decision-note"
                    rows="2"
                    :placeholder="t('iamGroups.decisionNotePlaceholder')"
                  ></textarea>
                  <span v-else>{{ request.decisionNote || '-' }}</span>
                </td>
                <td>{{ formatDate(request.createdAt) }}</td>
                <td>
                  <div v-if="request.status === 'pending'" class="iam-row-actions">
                    <button class="icon-button" :disabled="saving" :aria-label="t('iamGroups.approveJoinRequest')" type="button" @click="decideJoinRequest(request.publicId, 'approve')">
                      <Check :size="16" aria-hidden="true" />
                    </button>
                    <button class="icon-button danger" :disabled="saving" :aria-label="t('iamGroups.rejectJoinRequest')" type="button" @click="decideJoinRequest(request.publicId, 'reject')">
                      <X :size="16" aria-hidden="true" />
                    </button>
                  </div>
                  <span v-else class="cell-subtle">{{ formatDate(request.decidedAt) }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else :title="t('iamGroups.emptyJoinRequestsTitle')" :message="t('iamGroups.emptyJoinRequestsMessage')" />
      </section>
    </DataCard>

    <EmptyState
      v-else-if="!loading"
      :title="t('iamGroups.detailNotFoundTitle')"
      :message="t('iamGroups.detailNotFoundMessage')"
    />
  </section>
</template>
