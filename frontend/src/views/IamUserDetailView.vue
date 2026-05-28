<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { ArrowLeft, KeyRound, Plus, RefreshCw, Search, Trash2, UsersRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'

import { toApiErrorMessage } from '../api/client'
import {
  type EffectivePermissionCheckQuery,
  addTenantIamGroupMemberItem,
  fetchTenantEffectivePermissions,
  fetchTenantIamActionCatalog,
  fetchTenantIamGroupDetail,
  fetchTenantIamGroups,
  removeTenantIamGroupMemberItem,
} from '../api/iam'
import type {
  EffectivePermissionReportBody,
  EffectiveResourcePermissionBody,
  EffectiveRoleSourceBody,
  IamActionCatalogItemBody,
  IamGroupBody,
  TenantAdminMembershipBody,
  TenantAdminRoleBindingBody,
} from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'
import { useTenantAdminStore } from '../stores/tenant-admin'

type DetailTab = 'permissions' | 'groups' | 'roles'

const route = useRoute()
const { n, t, te } = useI18n()
const tenantAdminStore = useTenantAdminStore()
const { activeTenant, hasAccess, loadIamAccess } = useIamAccess()

const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const message = ref('')
const allGroups = ref<IamGroupBody[]>([])
const groups = ref<IamGroupBody[]>([])
const addingGroups = ref(false)
const groupSearch = ref('')
const selectedGroupPublicIds = ref<string[]>([])
const effectivePermissions = ref<EffectivePermissionReportBody | null>(null)
const actionCatalog = ref<IamActionCatalogItemBody[]>([])
const checkResourceType = ref('')
const checkResourcePublicId = ref('')
const checkAction = ref('')

const userPublicId = computed(() => String(route.params.userPublicId ?? ''))
const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const memberships = computed<TenantAdminMembershipBody[]>(() => (
  tenantAdminStore.current?.tenant.slug === activeTenantSlug.value
    ? tenantAdminStore.current.memberships ?? []
    : []
))
const user = computed(() => memberships.value.find((item) => item.userPublicId === userPublicId.value) ?? null)
const activeTab = computed<DetailTab>(() => {
  const requested = String(route.query.tab ?? 'permissions')
  return requested === 'groups' || requested === 'roles' ? requested : 'permissions'
})
const tabs = computed(() => [
  { key: 'permissions' as const, label: '許可', count: permissionRows.value.length },
  { key: 'groups' as const, label: 'グループ', count: groups.value.length },
  { key: 'roles' as const, label: 'Tenant roles', count: user.value?.roles?.length ?? 0 },
])
const permissionRows = computed(() => [
  ...(effectivePermissions.value?.tenantRoles ?? []).map((role) => ({
    key: `role:${role.source}:${role.roleCode}:${role.groupPublicId ?? ''}`,
    name: role.roleCode,
    type: 'Tenant role',
    source: roleSource(role),
    effective: role.effective,
    reason: role.reason,
  })),
  ...(effectivePermissions.value?.resourcePermissions ?? []).map((permission) => ({
    key: `resource:${permission.permissionId}`,
    name: permissionName(permission),
    type: permission.permissionKind,
    source: permissionSource(permission),
    effective: permission.effective,
    reason: permission.reason,
  })),
])
const currentGroupPublicIds = computed(() => new Set(groups.value.map((group) => group.publicId)))
const availableGroups = computed(() => allGroups.value.filter((group) => (
  group.status === 'active' && !currentGroupPublicIds.value.has(group.publicId)
)))
const filteredAvailableGroups = computed(() => {
  const query = groupSearch.value.trim().toLowerCase()
  if (!query) {
    return availableGroups.value
  }
  return availableGroups.value.filter((group) => [
    group.displayName,
    group.name,
    group.groupType,
    group.publicId,
  ].some((value) => String(value ?? '').toLowerCase().includes(query)))
})
const canAddGroups = computed(() => selectedGroupPublicIds.value.length > 0 && !saving.value)

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''
  message.value = ''

  try {
    await loadIamAccess()
    if (!activeTenantSlug.value || !hasAccess.value || !userPublicId.value) {
      return
    }
    await tenantAdminStore.loadOne(activeTenantSlug.value)
    const [groupItems, report] = await Promise.all([
      loadGroupMemberships(),
      fetchTenantEffectivePermissions(activeTenantSlug.value, userPublicId.value).catch(() => null),
    ])
    actionCatalog.value = await fetchTenantIamActionCatalog(activeTenantSlug.value).catch(() => [])
    allGroups.value = groupItems.all
    groups.value = groupItems.current
    effectivePermissions.value = report
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function runPermissionCheck() {
  if (!activeTenantSlug.value || !userPublicId.value) {
    return
  }
  const check: EffectivePermissionCheckQuery = {
    checkResourceType: checkResourceType.value.trim(),
    checkResourcePublicId: checkResourcePublicId.value.trim(),
    checkAction: checkAction.value.trim(),
  }
  if (!check.checkResourceType || !check.checkAction) {
    return
  }
  loading.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    effectivePermissions.value = await fetchTenantEffectivePermissions(activeTenantSlug.value, userPublicId.value, check)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function loadGroupMemberships() {
  if (!activeTenantSlug.value) {
    return { all: [], current: [] }
  }
  const items = await fetchTenantIamGroups(activeTenantSlug.value)
  const details = await Promise.all(items.map((group) => (
    fetchTenantIamGroupDetail(activeTenantSlug.value, group.publicId).catch(() => null)
  )))
  const current = details
    .filter((detail): detail is NonNullable<typeof detail> => Boolean(detail))
    .filter((detail) => detail.members.some((member) => member.userPublicId === userPublicId.value))
    .map((detail) => detail.group)

  return { all: items, current }
}

async function addSelectedGroups() {
  if (!activeTenantSlug.value || !user.value || !canAddGroups.value) {
    return
  }

  const groupPublicIds = [...selectedGroupPublicIds.value]
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await Promise.all(groupPublicIds.map((groupPublicId) => (
      addTenantIamGroupMemberItem(activeTenantSlug.value, groupPublicId, {
        userPublicId: user.value!.userPublicId,
      })
    )))
    selectedGroupPublicIds.value = []
    groupSearch.value = ''
    addingGroups.value = false
    await load()
    message.value = `${n(groupPublicIds.length, 'integer')} 件のグループに追加しました。`
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function removeGroupMembership(group: IamGroupBody) {
  if (!activeTenantSlug.value || !user.value || saving.value) {
    return
  }
  if (!window.confirm(`${userLabel(user.value)} を ${group.displayName || group.name} から削除します。続行しますか？`)) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await removeTenantIamGroupMemberItem(activeTenantSlug.value, group.publicId, user.value.userPublicId)
    await load()
    message.value = `${group.displayName || group.name} から削除しました。`
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function requestPasswordReset() {
  if (!activeTenantSlug.value || !user.value || saving.value) {
    return
  }
  if (!window.confirm(`${userLabel(user.value)} のパスワード再設定を開始します。続行しますか？`)) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const result = await tenantAdminStore.requestPasswordReset(activeTenantSlug.value, user.value.userPublicId)
    message.value = `Password reset を開始しました: ${(result.channels ?? []).join(', ') || 'no channel'}`
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function revokeRole(role: TenantAdminRoleBindingBody) {
  if (!activeTenantSlug.value || !user.value || saving.value || role.source !== 'local' || !role.active) {
    return
  }
  if (!window.confirm(`${userLabel(user.value)} から ${role.roleCode} を削除します。続行しますか？`)) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await tenantAdminStore.revokeRole(activeTenantSlug.value, user.value.userPublicId, role.roleCode)
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

function tabRoute(tab: DetailTab) {
  return {
    name: 'iam-user-detail',
    params: { userPublicId: userPublicId.value },
    query: tab === 'permissions' ? {} : { tab },
  }
}

function userLabel(item: TenantAdminMembershipBody) {
  return item.displayName || item.email
}

function groupTypeLabel(value: string) {
  const key = `iamGroups.groupTypes.${value}`
  return te(key) ? t(key) : value
}

function statusLabel(value: string) {
  const key = `iamGroups.statuses.${value}`
  return te(key) ? t(key) : value
}

function userStatusLabel() {
  return user.value?.deactivated ? statusLabel('inactive') : statusLabel('active')
}

function effectiveStatusLabel(effective: boolean) {
  return effective ? statusLabel('effective') : statusLabel('inactive')
}

function roleSource(role: EffectiveRoleSourceBody) {
  return role.groupName ? `${role.source} / ${role.groupName}` : role.source
}

function permissionName(permission: EffectiveResourcePermissionBody) {
  return permission.resourceName || permission.resourcePublicId || permission.resourceType
}

function permissionSource(permission: EffectiveResourcePermissionBody) {
  return permission.groupName ? `${permission.source} / ${permission.groupName}` : permission.source
}

function checkTone(decision?: string) {
  if (decision === 'allowed') {
    return 'success'
  }
  if (decision === 'denied') {
    return 'danger'
  }
  return 'warning'
}
</script>

<template>
  <AdminAccessDenied
    v-if="!loading && !hasAccess"
    title="IAM user access denied"
    message="IAM users can be managed by platform_system_superadmin, platform_system_admin, or tenant_admin."
    role-label="platform_system_superadmin / platform_system_admin / tenant_admin"
  />

  <section v-else class="stack iam-page">
    <PageHeader
      eyebrow="IAM ユーザー"
      :title="user ? userLabel(user) : 'User detail'"
      :description="activeTenant ? `${activeTenant.displayName} / ${activeTenant.slug} のユーザー詳細です。` : 'Active tenant を選択してください。'"
    >
      <template #actions>
        <RouterLink class="secondary-button link-button" to="/iam/users">
          <ArrowLeft :size="16" aria-hidden="true" />
          ユーザー一覧
        </RouterLink>
        <button class="secondary-button" :disabled="loading" type="button" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('common.refreshing') : t('common.refresh') }}
        </button>
        <button class="secondary-button" :disabled="!user || saving" type="button" @click="requestPasswordReset">
          <KeyRound :size="16" aria-hidden="true" />
          Password reset
        </button>
      </template>
    </PageHeader>

    <p v-if="message" class="success-message">
      {{ message }}
    </p>
    <p v-if="errorMessage" class="error-message">
      {{ errorMessage }}
    </p>

    <DataCard v-if="user" title="概要">
      <dl class="iam-overview-grid">
        <div>
          <dt>Email</dt>
          <dd>{{ user.email }}</dd>
        </div>
        <div>
          <dt>User public ID</dt>
          <dd class="monospace-cell">{{ user.userPublicId }}</dd>
        </div>
        <div>
          <dt>状態</dt>
          <dd>
            <StatusBadge :tone="user.deactivated ? 'warning' : 'success'">
              {{ userStatusLabel() }}
            </StatusBadge>
          </dd>
        </div>
      </dl>
    </DataCard>

    <nav class="iam-tab-buttons" aria-label="IAM user detail tabs">
      <RouterLink
        v-for="tab in tabs"
        :key="tab.key"
        :class="{ active: activeTab === tab.key }"
        :to="tabRoute(tab.key)"
      >
        {{ tab.label }}
        <span>{{ n(tab.count, 'integer') }}</span>
      </RouterLink>
    </nav>

    <DataCard v-if="activeTab === 'permissions'" title="許可ポリシー">
      <form class="iam-check-form" @submit.prevent="runPermissionCheck">
        <label class="field">
          <span class="field-label">Resource type</span>
          <input v-model="checkResourceType" class="field-input" type="text" list="iam-check-resource-types" placeholder="drive_file / dataset / data_pipeline">
        </label>
        <label class="field">
          <span class="field-label">Resource public ID</span>
          <input v-model="checkResourcePublicId" class="field-input" type="text" placeholder="UUID">
        </label>
        <label class="field">
          <span class="field-label">Action</span>
          <input v-model="checkAction" class="field-input" type="text" list="iam-check-actions" placeholder="data.dataset.view / can_export">
        </label>
        <datalist id="iam-check-resource-types">
          <option v-for="item in actionCatalog" :key="`resource:${item.action}`" :value="item.resourceType" />
        </datalist>
        <datalist id="iam-check-actions">
          <option v-for="item in actionCatalog" :key="item.action" :value="item.action" />
        </datalist>
        <button class="secondary-button" type="submit" :disabled="loading || !checkResourceType || !checkAction">
          判定
        </button>
      </form>

      <section v-if="effectivePermissions?.check" class="iam-check-result">
        <div class="section-header">
          <div>
            <span :class="['status-pill', checkTone(effectivePermissions.check.decision)]">{{ effectivePermissions.check.decision }}</span>
            <h3>{{ effectivePermissions.check.resourceType }} / {{ effectivePermissions.check.action }}</h3>
          </div>
        </div>
        <dl class="iam-overview-grid">
          <div>
            <dt>Allowed</dt>
            <dd>{{ effectivePermissions.check.allowed ? 'true' : 'false' }}</dd>
          </div>
          <div>
            <dt>Denied by</dt>
            <dd class="monospace-cell">{{ effectivePermissions.check.deniedBy || '-' }}</dd>
          </div>
          <div>
            <dt>Boundary</dt>
            <dd class="monospace-cell">{{ effectivePermissions.check.boundaryDecision || 'not_applicable' }}</dd>
          </div>
          <div>
            <dt>Catalog</dt>
            <dd class="monospace-cell">{{ effectivePermissions.check.matchedActionCatalogItem?.action || effectivePermissions.check.catalogAction || '-' }}</dd>
          </div>
        </dl>
        <div v-if="(effectivePermissions.check.conditionDecisions ?? []).length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">Condition</th>
                <th scope="col">Decision</th>
                <th scope="col">Source</th>
                <th scope="col">Reason</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="decision in effectivePermissions.check.conditionDecisions ?? []" :key="`${decision.condition}:${decision.source}:${decision.permissionId}`">
                <td class="monospace-cell">{{ decision.condition }}</td>
                <td>{{ decision.decision }}</td>
                <td class="monospace-cell">{{ decision.source || '-' }}</td>
                <td class="monospace-cell">{{ decision.reason }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-if="(effectivePermissions.check.matchedSources ?? []).length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">Matched source</th>
                <th scope="col">Role/action</th>
                <th scope="col">{{ t('iamPolicyConditions.title') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="source in effectivePermissions.check.matchedSources ?? []" :key="`${source.source}:${source.permissionId}:${source.bindingPublicId}`">
                <td>{{ permissionSource(source) }}</td>
                <td class="monospace-cell">{{ source.roleCode || source.action }}</td>
                <td class="monospace-cell">{{ source.conditions?.requiresStepUp ? 'step_up' : '-' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <div v-if="permissionRows.length > 0" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">名前</th>
              <th scope="col">タイプ</th>
              <th scope="col">経由</th>
              <th scope="col">状態</th>
              <th scope="col">理由</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="permission in permissionRows" :key="permission.key">
              <td>{{ permission.name }}</td>
              <td>{{ permission.type }}</td>
              <td>{{ permission.source }}</td>
              <td>
                <StatusBadge :tone="permission.effective ? 'success' : 'warning'">
                  {{ effectiveStatusLabel(permission.effective) }}
                </StatusBadge>
              </td>
              <td class="monospace-cell">{{ permission.reason }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <EmptyState v-else title="表示する許可がありません" message="このユーザーに有効な tenant role または resource permission がありません。" />
    </DataCard>

    <DataCard v-else-if="activeTab === 'groups'" title="ユーザーグループのメンバーシップ">
      <div class="iam-toolbar">
        <p class="muted-text">
          ユーザーは IAM group を通じて tenant role と resource permission を継承します。
        </p>
        <div class="action-row">
          <button class="secondary-button" :disabled="loading" type="button" @click="load">
            <RefreshCw :size="16" aria-hidden="true" />
            {{ loading ? t('common.refreshing') : t('common.refresh') }}
          </button>
          <button class="primary-button" :disabled="saving" type="button" @click="addingGroups = true">
            <Plus :size="16" aria-hidden="true" />
            ユーザーをグループに追加
          </button>
        </div>
      </div>

      <section v-if="addingGroups" class="stack">
        <div class="section-header">
          <div>
            <h3>その他のグループ ({{ n(availableGroups.length, 'integer') }})</h3>
            <p class="muted-text">
              {{ user ? userLabel(user) : 'このユーザー' }} を追加するグループを選択します。
            </p>
          </div>
          <RouterLink class="secondary-button link-button" to="/iam/groups/new">
            <Plus :size="16" aria-hidden="true" />
            グループを作成
          </RouterLink>
        </div>

        <label class="iam-search-field">
          <Search :size="16" aria-hidden="true" />
          <input v-model="groupSearch" type="search" placeholder="検索" autocomplete="off">
        </label>

        <div v-if="filteredAvailableGroups.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">
                  <span class="sr-only">選択</span>
                </th>
                <th scope="col">グループ名</th>
                <th scope="col">タイプ</th>
                <th scope="col">状態</th>
                <th scope="col">作成日</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="group in filteredAvailableGroups" :key="group.publicId">
                <td>
                  <input
                    v-model="selectedGroupPublicIds"
                    :value="group.publicId"
                    type="checkbox"
                    :aria-label="`${group.displayName || group.name} を選択`"
                  >
                </td>
                <td>
                  <RouterLink class="text-link iam-group-name-link" :to="`/iam/groups/${group.publicId}`">
                    <UsersRound :size="16" aria-hidden="true" />
                    <strong>{{ group.displayName || group.name }}</strong>
                  </RouterLink>
                  <span class="cell-subtle">{{ group.name }}</span>
                </td>
                <td>{{ groupTypeLabel(group.groupType) }}</td>
                <td>
                  <StatusBadge :tone="group.status === 'active' ? 'success' : 'warning'">
                    {{ statusLabel(group.status) }}
                  </StatusBadge>
                </td>
                <td>{{ group.createdAt ? new Date(group.createdAt).toLocaleString() : '-' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else title="追加できるグループがありません" message="このユーザーが未所属の active group はありません。" />

        <div class="iam-form-actions">
          <button class="secondary-button" :disabled="saving" type="button" @click="addingGroups = false">
            キャンセル
          </button>
          <button class="primary-button" :disabled="!canAddGroups" type="button" @click="addSelectedGroups">
            ユーザーをグループに追加
          </button>
        </div>
      </section>

      <div v-if="groups.length > 0" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">グループ名</th>
              <th scope="col">タイプ</th>
              <th scope="col">状態</th>
              <th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="group in groups" :key="group.publicId">
              <td>
                <RouterLink class="text-link iam-group-name-link" :to="`/iam/groups/${group.publicId}`">
                  <UsersRound :size="16" aria-hidden="true" />
                  <strong>{{ group.displayName || group.name }}</strong>
                </RouterLink>
                <span class="cell-subtle">{{ group.name }}</span>
              </td>
              <td>{{ groupTypeLabel(group.groupType) }}</td>
              <td>
                <StatusBadge :tone="group.status === 'active' ? 'success' : 'warning'">
                  {{ statusLabel(group.status) }}
                </StatusBadge>
              </td>
              <td>
                <button class="icon-button danger" :disabled="saving" type="button" :aria-label="`${group.displayName || group.name} から削除`" @click="removeGroupMembership(group)">
                  <Trash2 :size="16" aria-hidden="true" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <EmptyState v-else title="表示するグループがありません" message="このユーザーは IAM group に所属していません。" />
    </DataCard>

    <DataCard v-else title="Tenant roles">
      <div v-if="user?.roles?.length" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">Role</th>
              <th scope="col">Source</th>
              <th scope="col">状態</th>
              <th scope="col"></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="role in user.roles" :key="`${role.roleCode}:${role.source}`">
              <td class="monospace-cell">{{ role.roleCode }}</td>
              <td class="monospace-cell">{{ role.source }}</td>
              <td>
                <StatusBadge :tone="role.active ? 'success' : 'warning'">
                  {{ statusLabel(role.active ? 'active' : 'inactive') }}
                </StatusBadge>
              </td>
              <td>
                <button
                  class="secondary-button danger compact-button"
                  :disabled="role.source !== 'local' || !role.active || saving"
                  type="button"
                  @click="revokeRole(role)"
                >
                  <Trash2 :size="14" aria-hidden="true" />
                  削除
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <EmptyState v-else title="Tenant role がありません" message="このユーザーには direct tenant role がありません。" />
    </DataCard>
  </section>
</template>
