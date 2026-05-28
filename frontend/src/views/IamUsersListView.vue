<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { Plus, RefreshCw, Search, UserRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'

import { toApiErrorMessage } from '../api/client'
import type { TenantAdminMembershipBody } from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'
import { useTenantAdminStore } from '../stores/tenant-admin'

const { n, t } = useI18n()
const tenantAdminStore = useTenantAdminStore()
const { activeTenant, canUseActiveTenantIam, hasAccess, loadIamAccess } = useIamAccess()

const loading = ref(false)
const errorMessage = ref('')
const search = ref('')

const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const users = computed<TenantAdminMembershipBody[]>(() => (
  tenantAdminStore.current?.tenant.slug === activeTenantSlug.value
    ? tenantAdminStore.current.memberships ?? []
    : []
))
const filteredUsers = computed(() => {
  const needle = search.value.trim().toLowerCase()
  if (!needle) {
    return users.value
  }
  return users.value.filter((user) => [
    user.email,
    user.displayName,
    user.userPublicId,
    ...(user.roles ?? []).map((role) => role.roleCode),
  ].some((value) => value.toLowerCase().includes(needle)))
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
      return
    }
    await tenantAdminStore.loadOne(activeTenantSlug.value)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

function userLabel(user: TenantAdminMembershipBody) {
  return user.displayName || user.email
}

function activeRoleCount(user: TenantAdminMembershipBody) {
  return (user.roles ?? []).filter((role) => role.active).length
}

function userStatusLabel(user: TenantAdminMembershipBody) {
  return user.deactivated ? t('iamGroups.statuses.inactive') : t('iamGroups.statuses.active')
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
      eyebrow="IAM"
      :title="`IAM ユーザー (${n(filteredUsers.length, 'integer')})`"
      :description="activeTenant ? `${activeTenant.displayName} / ${activeTenant.slug} のユーザーを管理します。` : 'Active tenant を選択してください。'"
    >
      <template #actions>
        <button class="secondary-button" :disabled="loading" type="button" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('common.refreshing') : t('common.refresh') }}
        </button>
        <RouterLink v-if="canUseActiveTenantIam" class="primary-button link-button" to="/iam/users/new">
          <Plus :size="16" aria-hidden="true" />
          ユーザーの作成
        </RouterLink>
      </template>
    </PageHeader>

    <p v-if="errorMessage" class="error-message">
      {{ errorMessage }}
    </p>

    <DataCard>
      <div class="iam-toolbar">
        <label class="iam-search-field">
          <Search :size="17" aria-hidden="true" />
          <input v-model="search" placeholder="検索" autocomplete="off">
        </label>
      </div>

      <div v-if="filteredUsers.length > 0" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">ユーザー</th>
              <th scope="col">ロール</th>
              <th scope="col">状態</th>
              <th scope="col">User public ID</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="user in filteredUsers" :key="user.userPublicId">
              <td>
                <RouterLink class="text-link iam-group-name-link" :to="`/iam/users/${user.userPublicId}`">
                  <UserRound :size="16" aria-hidden="true" />
                  <strong>{{ userLabel(user) }}</strong>
                </RouterLink>
                <span class="cell-subtle">{{ user.email }}</span>
              </td>
              <td>{{ n(activeRoleCount(user), 'integer') }}</td>
              <td>
                <StatusBadge :tone="user.deactivated ? 'warning' : 'success'">
                  {{ userStatusLabel(user) }}
                </StatusBadge>
              </td>
              <td class="monospace-cell">{{ user.userPublicId }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <EmptyState
        v-else
        :title="loading ? t('common.loading') : '表示するユーザーがありません'"
        :message="search ? '検索条件に一致するユーザーがありません。' : 'この tenant にはまだユーザーがいません。'"
      >
        <template v-if="canUseActiveTenantIam && !search" #actions>
          <RouterLink class="primary-button link-button" to="/iam/users/new">
            <Plus :size="16" aria-hidden="true" />
            ユーザーの作成
          </RouterLink>
        </template>
      </EmptyState>
    </DataCard>
  </section>
</template>
