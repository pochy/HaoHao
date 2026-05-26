<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'

import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import MetricTile from '../components/MetricTile.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useMachineClientStore } from '../stores/machine-clients'
import type { MachineClientBody } from '../api/generated/types.gen'

const store = useMachineClientStore()
const { d, t } = useI18n()

onMounted(async () => {
  await store.loadList()
})

function formatDate(value: string) {
  return d(new Date(value), 'short')
}

function formatScopes(item: MachineClientBody) {
  return item.allowedScopes?.join(' ') || t('common.none')
}
</script>

<template>
  <AdminAccessDenied
    v-if="store.status === 'forbidden'"
    :title="t('machineClients.accessDeniedTitle')"
    :message="t('machineClients.accessDeniedMessage')"
    role-label="platform_system_superadmin / platform_system_admin / machine_client_admin"
  />

  <section v-else class="stack">
    <PageHeader
      :eyebrow="t('machineClients.eyebrow')"
      :title="t('machineClients.title')"
      :description="t('machineClients.description')"
    >
      <template #actions>
      <div class="action-row">
        <button class="secondary-button" :disabled="store.status === 'loading'" type="button" @click="store.loadList()">
          {{ store.status === 'loading' ? t('machineClients.refreshing') : t('machineClients.refresh') }}
        </button>
        <RouterLink class="primary-button link-button" to="/iam/machine-clients/new">
          {{ t('machineClients.new') }}
        </RouterLink>
      </div>
      </template>
    </PageHeader>

    <div class="metric-grid">
      <MetricTile :label="t('machineClients.fields.client')" :value="store.items.length" :hint="t('machineClients.totalHint')" />
      <MetricTile :label="t('common.active')" :value="store.items.filter((item) => item.active).length" :hint="t('machineClients.activeHint')" />
      <MetricTile :label="t('machineClients.inactive')" :value="store.items.filter((item) => !item.active).length" :hint="t('machineClients.inactiveHint')" />
      <MetricTile :label="t('common.status')" :value="store.status" :hint="t('machineClients.statusHint')" />
    </div>

    <p v-if="store.errorMessage" class="error-message">
      {{ store.errorMessage }}
    </p>

    <p v-if="store.status === 'loading'">
      {{ t('machineClients.loading') }}
    </p>

    <DataCard v-else-if="store.items.length > 0" :title="t('machineClients.listTitle')">
    <div class="admin-table">
      <table>
        <thead>
          <tr>
            <th scope="col">{{ t('machineClients.fields.client') }}</th>
            <th scope="col">{{ t('machineClients.fields.providerClientId') }}</th>
            <th scope="col">{{ t('machineClients.fields.defaultTenant') }}</th>
            <th scope="col">{{ t('machineClients.fields.scopes') }}</th>
            <th scope="col">{{ t('machineClients.fields.state') }}</th>
            <th scope="col">{{ t('machineClients.fields.updated') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in store.items" :key="item.id">
            <td>
              <RouterLink class="text-link" :to="{ name: 'iam-machine-client-detail', params: { id: item.id } }">
                {{ item.displayName }}
              </RouterLink>
              <span class="cell-subtle">{{ item.provider }}</span>
            </td>
            <td class="monospace-cell">{{ item.providerClientId }}</td>
            <td>{{ item.defaultTenant?.displayName ?? t('common.none') }}</td>
            <td>{{ formatScopes(item) }}</td>
            <td>
              <StatusBadge :tone="item.active ? 'success' : 'danger'">
                {{ item.active ? t('common.active') : t('machineClients.inactive') }}
              </StatusBadge>
            </td>
            <td>{{ formatDate(item.updatedAt) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    </DataCard>

    <EmptyState v-else-if="store.status === 'ready'" :title="t('machineClients.emptyTitle')" :message="t('machineClients.emptyMessage')">
      <template #actions>
        <RouterLink class="primary-button link-button" to="/iam/machine-clients/new">
          {{ t('machineClients.newTitle') }}
        </RouterLink>
      </template>
    </EmptyState>
  </section>
</template>
