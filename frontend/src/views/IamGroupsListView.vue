<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Plus, RefreshCw, Search, UsersRound } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import { fetchTenantIamGroupDetail, fetchTenantIamGroups } from '../api/iam'
import type { IamGroupBody } from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'
import { useTenantAdminStore } from '../stores/tenant-admin'

const { d, n, t, te } = useI18n()
const tenantAdminStore = useTenantAdminStore()
const { activeTenant, canUseActiveTenantIam, hasAccess, loadIamAccess } = useIamAccess()

const groups = ref<IamGroupBody[]>([])
const permissionCounts = ref<Record<string, number>>({})
const loading = ref(false)
const errorMessage = ref('')
const search = ref('')

const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const activeMemberships = computed(() => (
  tenantAdminStore.current?.tenant.slug === activeTenantSlug.value
    ? tenantAdminStore.current.memberships ?? []
    : []
))
const filteredGroups = computed(() => {
  const needle = search.value.trim().toLowerCase()
  if (!needle) {
    return groups.value
  }
  return groups.value.filter((group) => [
    group.name,
    group.displayName,
    group.description,
    group.groupType,
    group.source,
    group.status,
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
      groups.value = []
      return
    }

    const [items] = await Promise.all([
      fetchTenantIamGroups(activeTenantSlug.value),
      tenantAdminStore.loadOne(activeTenantSlug.value).catch(() => undefined),
    ])
    const details = await Promise.all(items.map((group) => (
      fetchTenantIamGroupDetail(activeTenantSlug.value, group.publicId)
    )))
    groups.value = details.map((item) => item.group)
    permissionCounts.value = Object.fromEntries(details.map((item) => [
      item.group.publicId,
      item.tenantBindings.length + item.driveBindings.length + item.dataAccessBindings.length,
    ]))
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

function groupLabel(group: IamGroupBody) {
  return group.displayName || group.name
}

function memberCount(group: IamGroupBody) {
  return group.members?.length ?? 0
}

function ownerCount(group: IamGroupBody) {
  return group.owners?.length ?? 0
}

function permissionCount(group: IamGroupBody) {
  return permissionCounts.value[group.publicId] ?? 0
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

function formatDate(value: string) {
  return d(new Date(value), 'short')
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
      :title="t('iamGroups.listTitle', { count: n(filteredGroups.length, 'integer') })"
      :description="activeTenant ? t('iamGroups.listDescription', { tenant: `${activeTenant.displayName} / ${activeTenant.slug}` }) : t('iamGroups.noActiveTenant')"
    >
      <template #actions>
        <button class="secondary-button" :disabled="loading" type="button" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('common.refreshing') : t('common.refresh') }}
        </button>
        <RouterLink
          v-if="canUseActiveTenantIam"
          class="primary-button link-button"
          to="/iam/groups/new"
        >
          <Plus :size="16" aria-hidden="true" />
          {{ t('iamGroups.createGroup') }}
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
          <input v-model="search" :placeholder="t('iamGroups.searchPlaceholder')" autocomplete="off">
        </label>
        <span class="status-pill">
          {{ t('iamGroups.membersAvailable', { count: n(activeMemberships.length, 'integer') }) }}
        </span>
      </div>

      <div v-if="filteredGroups.length > 0" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">{{ t('iamGroups.columns.group') }}</th>
              <th scope="col">{{ t('iamGroups.columns.type') }}</th>
              <th scope="col">{{ t('iamGroups.columns.users') }}</th>
              <th scope="col">{{ t('iamGroups.columns.permissions') }}</th>
              <th scope="col">{{ t('iamGroups.columns.source') }}</th>
              <th scope="col">{{ t('common.status') }}</th>
              <th scope="col">{{ t('common.updated') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="group in filteredGroups" :key="group.publicId">
              <td>
                <RouterLink class="text-link iam-group-name-link" :to="`/iam/groups/${group.publicId}`">
                  <UsersRound :size="16" aria-hidden="true" />
                  <strong>{{ groupLabel(group) }}</strong>
                </RouterLink>
                <span class="cell-subtle">{{ group.name }}</span>
              </td>
              <td>{{ groupTypeLabel(group.groupType) }}</td>
              <td>{{ t('iamGroups.userOwnerCount', { users: n(memberCount(group), 'integer'), owners: n(ownerCount(group), 'integer') }) }}</td>
              <td>{{ n(permissionCount(group), 'integer') }}</td>
              <td>{{ sourceLabel(group.source) }}</td>
              <td>
                <StatusBadge :tone="group.status === 'active' ? 'success' : 'warning'">
                  {{ statusLabel(group.status) }}
                </StatusBadge>
              </td>
              <td>{{ formatDate(group.updatedAt) }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <EmptyState
        v-else
        :title="loading ? t('common.loading') : t('iamGroups.emptyTitle')"
        :message="search ? t('iamGroups.emptyFilteredMessage') : t('iamGroups.emptyMessage')"
      >
        <template v-if="canUseActiveTenantIam && !search" #actions>
          <RouterLink class="primary-button link-button" to="/iam/groups/new">
            <Plus :size="16" aria-hidden="true" />
            {{ t('iamGroups.createGroup') }}
          </RouterLink>
        </template>
      </EmptyState>
    </DataCard>
  </section>
</template>
