<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Archive, Plus, RefreshCw, Trash2 } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import {
  addTenantIamGroupMemberItem,
  addTenantIamGroupOwnerItem,
  archiveTenantIamGroupItem,
  deleteTenantIamGroupDataAccessBindingItem,
  deleteTenantIamGroupDriveBindingItem,
  deleteTenantIamGroupTenantRoleBinding,
  fetchTenantIamGroupDetail,
  iamGroupPermissionRows,
  removeTenantIamGroupMemberItem,
  removeTenantIamGroupOwnerItem,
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

const route = useRoute()
const router = useRouter()
const { d, n, t } = useI18n()
const tenantAdminStore = useTenantAdminStore()
const { activeTenant, hasAccess, loadIamAccess } = useIamAccess()

const detail = ref<IamGroupDetail | null>(null)
const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const selectedMember = ref('')
const selectedOwner = ref('')

const groupPublicId = computed(() => String(route.params.groupPublicId ?? ''))
const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const group = computed(() => detail.value?.group ?? null)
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
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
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
  if (!activeTenantSlug.value || !groupPublicId.value || !userPublicId || saving.value) {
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
  if (!activeTenantSlug.value || !groupPublicId.value || saving.value) {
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

function groupLabel() {
  return group.value ? group.value.displayName || group.value.name : t('iamGroups.detailFallbackTitle')
}

function formatDate(value?: string) {
  return value ? d(new Date(value), 'short') : t('common.none')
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
      <dl class="iam-overview-grid">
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
          <dd class="monospace-cell">{{ group.groupType }}</dd>
        </div>
        <div>
          <dt>
            {{ t('iamGroups.fields.source') }}
            <IamHelpIconButton topic-key="externalManagedGroup" />
          </dt>
          <dd class="monospace-cell">{{ group.source }}</dd>
        </div>
        <div>
          <dt>{{ t('common.status') }}</dt>
          <dd>
            <StatusBadge :tone="group.status === 'active' ? 'success' : 'warning'">
              {{ group.status }}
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
          <select v-model="selectedMember" class="field-input">
            <option value="">{{ t('iamGroups.selectMember') }}</option>
            <option v-for="member in memberCandidates" :key="member.userPublicId" :value="member.userPublicId">
              {{ member.displayName || member.email }} / {{ member.email }}
            </option>
          </select>
          <button class="primary-button" :disabled="!selectedMember || saving" type="button" @click="addPrincipal('members')">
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
                <td>{{ formatDate(member.expiresAt) }}</td>
                <td>{{ formatDate(member.createdAt) }}</td>
                <td>
                  <button class="icon-button danger" :disabled="saving" :aria-label="t('iamGroups.removeMember')" type="button" @click="removePrincipal('members', member.userPublicId)">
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
          <select v-model="selectedOwner" class="field-input">
            <option value="">{{ t('iamGroups.selectOwner') }}</option>
            <option v-for="member in ownerCandidates" :key="member.userPublicId" :value="member.userPublicId">
              {{ member.displayName || member.email }} / {{ member.email }}
            </option>
          </select>
          <button class="primary-button" :disabled="!selectedOwner || saving" type="button" @click="addPrincipal('owners')">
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
                  <button class="icon-button danger" :disabled="saving" :aria-label="t('iamGroups.removeOwner')" type="button" @click="removePrincipal('owners', owner.userPublicId)">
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
                  Conditions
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
                <td class="monospace-cell">{{ permission.scopeType }}</td>
                <td class="monospace-cell">{{ permission.roleCode }}</td>
                <td>
                  <StatusBadge :tone="permission.status === 'active' ? 'success' : 'warning'">
                    {{ permission.status }}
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
                <th scope="col">{{ t('common.status') }}</th>
                <th scope="col">{{ t('iamGroups.columns.expires') }}</th>
                <th scope="col">{{ t('common.created') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="request in detail.joinRequests" :key="request.publicId">
                <td>
                  <strong>{{ request.requesterDisplayName || request.requesterEmail }}</strong>
                  <span class="cell-subtle">{{ request.requesterEmail }}</span>
                </td>
                <td>
                  <StatusBadge :tone="request.status === 'pending' ? 'warning' : 'neutral'">
                    {{ request.status }}
                  </StatusBadge>
                </td>
                <td>{{ formatDate(request.requestedExpiresAt) }}</td>
                <td>{{ formatDate(request.createdAt) }}</td>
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
