<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Plus, RefreshCw, Search, Shield } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import { fetchTenantIamRoles } from '../api/iam'
import type { IamRoleBody } from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'

const { d, n, t } = useI18n()
const { activeTenant, canUseActiveTenantIam, hasAccess, loadIamAccess } = useIamAccess()

const roles = ref<IamRoleBody[]>([])
const loading = ref(false)
const errorMessage = ref('')
const search = ref('')

const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const filteredRoles = computed(() => {
  const needle = search.value.trim().toLowerCase()
  if (!needle) {
    return roles.value
  }
  return roles.value.filter((role) => [
    role.name,
    role.description,
    role.trustedEntityType,
    role.status,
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
      roles.value = []
      return
    }
    roles.value = await fetchTenantIamRoles(activeTenantSlug.value)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

function formatDate(value: string) {
  return d(new Date(value), 'short')
}
</script>

<template>
  <AdminAccessDenied
    v-if="!loading && !hasAccess"
    title="IAM role にアクセスできません"
    message="IAM role を管理するには platform_system_superadmin / platform_system_admin / tenant_admin が必要です。"
    role-label="platform_system_superadmin / platform_system_admin / tenant_admin"
  />

  <section v-else class="stack iam-page">
    <PageHeader
      eyebrow="IAM"
      :title="`ロール (${n(filteredRoles.length, 'integer')})`"
      :description="activeTenant ? `有効なテナント: ${activeTenant.displayName} / ${activeTenant.slug}` : '有効なテナントがありません。'"
    >
      <template #actions>
        <button class="secondary-button" :disabled="loading" type="button" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('common.refreshing') : t('common.refresh') }}
        </button>
        <RouterLink v-if="canUseActiveTenantIam" class="primary-button link-button" to="/iam/roles/new">
          <Plus :size="16" aria-hidden="true" />
          ロールを作成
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
          <input v-model="search" placeholder="ロールを検索" autocomplete="off">
        </label>
      </div>

      <div v-if="filteredRoles.length > 0" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">ロール名</th>
              <th scope="col">信頼されたエンティティ</th>
              <th scope="col">グループ</th>
              <th scope="col">許可</th>
              <th scope="col">{{ t('common.status') }}</th>
              <th scope="col">{{ t('common.updated') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="role in filteredRoles" :key="role.publicId">
              <td>
                <RouterLink class="text-link iam-group-name-link" :to="`/iam/roles/${role.publicId}`">
                  <Shield :size="16" aria-hidden="true" />
                  <strong>{{ role.name }}</strong>
                </RouterLink>
                <span class="cell-subtle">{{ role.description || role.publicId }}</span>
              </td>
              <td class="monospace-cell">{{ role.trustedEntityType }}</td>
              <td>{{ n(role.groupCount, 'integer') }}</td>
              <td>{{ n(role.policyCount, 'integer') }}</td>
              <td>
                <StatusBadge :tone="role.status === 'active' ? 'success' : 'warning'">
                  {{ role.status }}
                </StatusBadge>
              </td>
              <td>{{ formatDate(role.updatedAt) }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <EmptyState
        v-else
        :title="loading ? t('common.loading') : 'ロールがありません'"
        :message="search ? '検索条件に一致するロールはありません。' : 'IAM group に割り当てる permission bundle を作成できます。'"
      >
        <template v-if="canUseActiveTenantIam && !search" #actions>
          <RouterLink class="primary-button link-button" to="/iam/roles/new">
            <Plus :size="16" aria-hidden="true" />
            ロールを作成
          </RouterLink>
        </template>
      </EmptyState>
    </DataCard>
  </section>
</template>
