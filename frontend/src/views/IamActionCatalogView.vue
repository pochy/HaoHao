<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import { fetchTenantIamActionCatalog } from '../api/iam'
import type { IamActionCatalogItemBody } from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import PageHeader from '../components/PageHeader.vue'
import { useIamAccess } from '../composables/useIamAccess'

const { n, t } = useI18n()
const { activeTenant, hasAccess, loadIamAccess } = useIamAccess()
const items = ref<IamActionCatalogItemBody[]>([])
const loading = ref(false)
const errorMessage = ref('')
const domain = ref('')

const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const domains = computed(() => Array.from(new Set(items.value.map((item) => item.domain).filter(Boolean))))
const filteredItems = computed(() => domain.value ? items.value.filter((item) => item.domain === domain.value) : items.value)

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''
  try {
    await loadIamAccess()
    items.value = activeTenantSlug.value ? await fetchTenantIamActionCatalog(activeTenantSlug.value) : []
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <AdminAccessDenied
    v-if="!loading && !hasAccess"
    :title="t('iamActionCatalog.accessDeniedTitle')"
    :message="t('iamActionCatalog.accessDeniedMessage')"
    role-label="platform_system_superadmin / platform_system_admin / tenant_admin"
  />

  <section v-else class="stack iam-page">
    <PageHeader
      :eyebrow="t('iamActionCatalog.eyebrow')"
      :title="t('iamActionCatalog.title')"
      :description="activeTenant ? `${activeTenant.displayName} / ${activeTenant.slug}` : t('iamActionCatalog.descriptionNoTenant')"
    >
      <template #actions>
        <button class="secondary-button" type="button" :disabled="loading" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('iamActionCatalog.refreshing') : t('common.refresh') }}
        </button>
      </template>
    </PageHeader>

    <p v-if="errorMessage" class="error-message">{{ errorMessage }}</p>

    <DataCard :title="t('iamActionCatalog.actionsTitle', { count: n(filteredItems.length, 'integer') })">
      <label class="field">
        <span class="field-label">{{ t('iamActionCatalog.domain') }}</span>
        <select v-model="domain" class="field-input">
          <option value="">{{ t('common.all') }}</option>
          <option v-for="item in domains" :key="item" :value="item">{{ item }}</option>
        </select>
      </label>
      <div v-if="filteredItems.length > 0" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">{{ t('iamActionCatalog.columns.action') }}</th>
              <th scope="col">{{ t('iamActionCatalog.columns.resource') }}</th>
              <th scope="col">{{ t('iamActionCatalog.columns.binding') }}</th>
              <th scope="col">{{ t('iamActionCatalog.columns.sensitivity') }}</th>
              <th scope="col">{{ t('iamActionCatalog.columns.requiredConditions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in filteredItems" :key="item.action">
              <td class="monospace-cell">{{ item.action }}</td>
              <td class="monospace-cell">{{ item.resourceType }} / {{ item.scopeType }}</td>
              <td class="monospace-cell">{{ item.iamBindingKind || '-' }} / {{ item.iamRoleCode || item.directGrantAction || '-' }}</td>
              <td class="monospace-cell">{{ item.sensitivity }}</td>
              <td class="monospace-cell">{{ (item.requiredConditions ?? []).join(', ') || '-' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <EmptyState v-else :title="loading ? t('common.loading') : t('iamActionCatalog.emptyTitle')" :message="t('iamActionCatalog.emptyMessage')" />
    </DataCard>
  </section>
</template>
