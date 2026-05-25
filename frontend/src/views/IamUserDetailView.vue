<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { ArrowLeft, KeyRound, RefreshCw, Trash2, UsersRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'

import { toApiErrorMessage } from '../api/client'
import { fetchTenantEffectivePermissions, fetchTenantIamGroupDetail, fetchTenantIamGroups } from '../api/iam'
import type {
  EffectivePermissionReportBody,
  EffectiveResourcePermissionBody,
  EffectiveRoleSourceBody,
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
const { n, t } = useI18n()
const tenantAdminStore = useTenantAdminStore()
const { activeTenant, hasAccess, loadIamAccess } = useIamAccess()

const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const message = ref('')
const groups = ref<IamGroupBody[]>([])
const effectivePermissions = ref<EffectivePermissionReportBody | null>(null)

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
      loadUserGroups(),
      fetchTenantEffectivePermissions(activeTenantSlug.value, userPublicId.value).catch(() => null),
    ])
    groups.value = groupItems
    effectivePermissions.value = report
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function loadUserGroups() {
  if (!activeTenantSlug.value) {
    return []
  }
  const items = await fetchTenantIamGroups(activeTenantSlug.value)
  const details = await Promise.all(items.map((group) => (
    fetchTenantIamGroupDetail(activeTenantSlug.value, group.publicId).catch(() => null)
  )))
  return details
    .filter((detail): detail is NonNullable<typeof detail> => Boolean(detail))
    .filter((detail) => detail.members.some((member) => member.userPublicId === userPublicId.value))
    .map((detail) => detail.group)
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

function roleSource(role: EffectiveRoleSourceBody) {
  return role.groupName ? `${role.source} / ${role.groupName}` : role.source
}

function permissionName(permission: EffectiveResourcePermissionBody) {
  return permission.resourceName || permission.resourcePublicId || permission.resourceType
}

function permissionSource(permission: EffectiveResourcePermissionBody) {
  return permission.groupName ? `${permission.source} / ${permission.groupName}` : permission.source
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
              {{ user.deactivated ? 'inactive' : 'active' }}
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
                  {{ permission.effective ? 'effective' : 'inactive' }}
                </StatusBadge>
              </td>
              <td class="monospace-cell">{{ permission.reason }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <EmptyState v-else title="表示する許可がありません" message="このユーザーに有効な tenant role または resource permission がありません。" />
    </DataCard>

    <DataCard v-else-if="activeTab === 'groups'" title="グループ">
      <div v-if="groups.length > 0" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">グループ名</th>
              <th scope="col">タイプ</th>
              <th scope="col">状態</th>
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
              <td class="monospace-cell">{{ group.groupType }}</td>
              <td>
                <StatusBadge :tone="group.status === 'active' ? 'success' : 'warning'">
                  {{ group.status }}
                </StatusBadge>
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
                  {{ role.active ? 'active' : 'inactive' }}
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
