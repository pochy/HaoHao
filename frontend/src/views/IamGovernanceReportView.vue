<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { RefreshCw } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import type {
  DirectGrantReportBody,
  DirectGrantReportItemBody,
  SensitivePermissionReportBody,
  SensitivePermissionReportItemBody,
  UnusedGroupReportBody,
  UnusedGroupReportItemBody,
} from '../api/generated/types.gen'
import {
  fetchTenantDirectGrantReport,
  fetchTenantSensitivePermissionReport,
  fetchTenantUnusedGroupReport,
  type TenantGovernanceReportFilters,
} from '../api/tenant-admin'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import IamHelpIconButton from '../components/IamHelpIconButton.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { createTenantAdminDetailContext, provideTenantAdminDetailContext } from '../tenant-admin/detail-context'

type ReportKind = 'direct-grants' | 'sensitive-permissions' | 'unused-groups'
type ReportBody = DirectGrantReportBody | SensitivePermissionReportBody | UnusedGroupReportBody
type ReportItem = DirectGrantReportItemBody | SensitivePermissionReportItemBody | UnusedGroupReportItemBody

const route = useRoute()
const { n, t } = useI18n()
const detail = createTenantAdminDetailContext()
provideTenantAdminDetailContext(detail)

const includeSystem = ref(false)
const staleDays = ref(90)
const limit = ref(200)
const loading = ref(false)
const errorMessage = ref('')
const report = ref<ReportBody | null>(null)
const selectedKey = ref('')

const activeTenant = computed(() => detail.tenant.value)
const reportKind = computed<ReportKind>(() => {
  const raw = String(route.params.reportKind ?? 'direct-grants')
  if (raw === 'sensitive-permissions' || raw === 'unused-groups') {
    return raw
  }
  return 'direct-grants'
})
const tenantSlug = computed(() => activeTenant.value?.slug ?? '')
const items = computed<ReportItem[]>(() => report.value?.items ?? [])
const selectedItem = computed(() => items.value.find((item) => itemKey(item) === selectedKey.value) ?? items.value[0] ?? null)
const filters = computed<TenantGovernanceReportFilters>(() => ({
  includeSystem: includeSystem.value,
  staleDays: staleDays.value,
  limit: limit.value,
}))
const reviewFocus = computed(() => reportKind.value === 'unused-groups' ? 'unused_groups' : 'sensitive_permissions')

watch([tenantSlug, reportKind], () => {
  void load()
})

onMounted(() => {
  void load()
})

async function load() {
  if (!tenantSlug.value) {
    return
  }
  loading.value = true
  errorMessage.value = ''
  try {
    if (reportKind.value === 'direct-grants') {
      report.value = await fetchTenantDirectGrantReport(tenantSlug.value, filters.value)
    } else if (reportKind.value === 'sensitive-permissions') {
      report.value = await fetchTenantSensitivePermissionReport(tenantSlug.value, filters.value)
    } else {
      report.value = await fetchTenantUnusedGroupReport(tenantSlug.value, filters.value)
    }
    if (!items.value.some((item) => itemKey(item) === selectedKey.value)) {
      selectedKey.value = itemKey(items.value[0])
    }
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

function itemKey(item?: ReportItem | null) {
  if (!item) {
    return ''
  }
  if ('userPublicId' in item) {
    return `${item.grantKind}:${item.userPublicId}:${item.permissionId ?? item.resourcePublicId ?? item.roleCode ?? item.source}`
  }
  if ('principalPublicId' in item) {
    return `${item.permissionKind}:${item.principalPublicId}:${item.bindingPublicId ?? item.permissionId ?? item.resourcePublicId ?? item.roleCode ?? item.source}`
  }
  return item.groupPublicId
}

function rowTitle(item: ReportItem) {
  if ('userPublicId' in item) {
    return item.displayName || item.email
  }
  if ('principalPublicId' in item) {
    return item.principalName
  }
  return item.displayName || item.name
}

function rowKind(item: ReportItem) {
  if ('userPublicId' in item) {
    return t(`iamGovernance.kinds.${item.grantKind}`)
  }
  if ('principalPublicId' in item) {
    return t(`iamGovernance.kinds.${item.permissionKind}`)
  }
  return t(`iamGroups.groupTypes.${item.groupType}`)
}

function rowResource(item: ReportItem) {
  if ('userPublicId' in item || 'principalPublicId' in item) {
    return item.resourceName || item.resourcePublicId || '-'
  }
  return item.reasons?.join(', ') || '-'
}

function rowRole(item: ReportItem) {
  if ('userPublicId' in item || 'principalPublicId' in item) {
    return item.roleCode || item.action || '-'
  }
  return n(item.effectiveBindingCount, 'integer')
}

function rowStatus(item: ReportItem) {
  if ('userPublicId' in item || 'principalPublicId' in item) {
    return item.status
  }
  if (item.syncErrorCount > 0) {
    return 'sync_error'
  }
  return item.effectiveBindingCount > 0 ? 'review' : 'unused'
}

function rowStatusLabel(item: ReportItem) {
  return t(`iamGovernance.statuses.${rowStatus(item)}`)
}

function statusTone(item: ReportItem) {
  if ('principalPublicId' in item && item.sensitivity === 'high_risk') {
    return 'warning' as const
  }
  if (!('userPublicId' in item) && !('principalPublicId' in item) && item.syncErrorCount > 0) {
    return 'warning' as const
  }
  return 'neutral' as const
}
</script>

<template>
  <section class="stack iam-page">
    <p v-if="detail.errorMessage || detail.store.errorMessage || detail.commonStore.errorMessage" class="error-message">
      {{ detail.errorMessage || detail.store.errorMessage || detail.commonStore.errorMessage }}
    </p>

    <PageHeader
      :eyebrow="t('iamGovernance.eyebrow')"
      :title="t(`iamGovernance.reports.${reportKind}.title`)"
      :description="activeTenant ? t(`iamGovernance.reports.${reportKind}.description`, { tenant: `${activeTenant.displayName} / ${activeTenant.slug}` }) : t('iamGroups.noActiveTenant')"
    >
      <template #actions>
        <button class="secondary-button" type="button" :disabled="loading" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('common.refreshing') : t('common.refresh') }}
        </button>
      </template>
    </PageHeader>

    <DataCard>
      <form class="access-review-filter-bar iam-governance-filter-bar" @submit.prevent="load">
        <label class="field">
          <span class="field-label">{{ t('tenantAdmin.fields.staleDays') }}</span>
          <input v-model.number="staleDays" class="field-input" type="number" min="1" max="3650">
        </label>
        <label class="field">
          <span class="field-label">{{ t('tenantAdmin.fields.limit') }}</span>
          <input v-model.number="limit" class="field-input" type="number" min="1" max="1000">
        </label>
        <label class="checkbox-field">
          <input v-model="includeSystem" type="checkbox">
          <span>{{ t('tenantAdmin.fields.includeSystem') }}</span>
        </label>
        <button class="primary-button compact-button" type="submit" :disabled="loading">
          {{ loading ? t('common.loading') : t('tenantAdmin.actions.applyFilters') }}
        </button>
      </form>
      <p v-if="errorMessage" class="error-message">{{ errorMessage }}</p>
    </DataCard>

    <section class="access-review-layout">
      <DataCard :title="t('iamGovernance.findingsTitle', { count: n(items.length, 'integer') })">
        <div v-if="items.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">{{ t('tenantAdmin.fields.subject') }}</th>
                <th scope="col">{{ t('tenantAdmin.fields.kind') }}</th>
                <th scope="col">{{ t('tenantAdmin.fields.resource') }}</th>
                <th scope="col">{{ t('tenantAdmin.fields.role') }}</th>
                <th scope="col">{{ t('common.status') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="item in items"
                :key="itemKey(item)"
                class="access-review-row"
                :class="{ active: itemKey(item) === itemKey(selectedItem) }"
                @click="selectedKey = itemKey(item)"
              >
                <td>
                  {{ rowTitle(item) }}
                  <span v-if="'email' in item && item.email" class="cell-subtle">{{ item.email }}</span>
                  <span v-else-if="'principalEmail' in item && item.principalEmail" class="cell-subtle">{{ item.principalEmail }}</span>
                </td>
                <td class="monospace-cell">{{ rowKind(item) }}</td>
                <td>{{ rowResource(item) }}</td>
                <td class="monospace-cell">{{ rowRole(item) }}</td>
                <td>
                  <StatusBadge :tone="statusTone(item)">
                    {{ rowStatusLabel(item) }}
                  </StatusBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else :title="t('tenantAdmin.empty.accessReviewItems')" :message="loading ? t('common.loading') : t('iamGovernance.emptyReport')" />
      </DataCard>

      <aside class="panel stack iam-governance-detail-panel">
        <template v-if="selectedItem">
          <div class="section-header">
            <div>
              <span class="status-pill">{{ rowKind(selectedItem) }}</span>
              <h2>{{ rowTitle(selectedItem) }}</h2>
            </div>
          </div>

          <dl class="metadata-grid">
            <div>
              <dt>{{ t('tenantAdmin.fields.resource') }}</dt>
              <dd>{{ rowResource(selectedItem) }}</dd>
            </div>
            <div>
              <dt>{{ t('tenantAdmin.fields.role') }}</dt>
              <dd class="monospace-cell">{{ rowRole(selectedItem) }}</dd>
            </div>
            <div>
              <dt>{{ t('common.status') }}</dt>
              <dd>{{ rowStatusLabel(selectedItem) }}</dd>
            </div>
          </dl>

          <div class="iam-governance-next-card">
            <div class="iam-governance-remediation">
              <strong>
                {{ t('iamGovernance.remediationPreviewTitle') }}
                <IamHelpIconButton v-if="reportKind === 'direct-grants'" topic-key="permissionBinding" />
              </strong>
              <span>{{ t(`iamGovernance.reports.${reportKind}.remediation`) }}</span>
            </div>
            <ol v-if="reportKind === 'direct-grants'" class="iam-governance-remediation-steps">
              <li>{{ t('iamGovernance.directGrantMigration.steps.chooseGroup') }}</li>
              <li>{{ t('iamGovernance.directGrantMigration.steps.copyBinding') }}</li>
              <li>{{ t('iamGovernance.directGrantMigration.steps.moveUser') }}</li>
              <li>{{ t('iamGovernance.directGrantMigration.steps.removeGrant') }}</li>
            </ol>
            <div class="iam-governance-action">
              <strong>{{ t('iamGovernance.nextActionTitle') }}</strong>
              <RouterLink
                v-if="reportKind !== 'direct-grants'"
                class="secondary-button compact-button link-button"
                :to="{ path: '/iam/governance/access-review', query: { focus: reviewFocus } }"
              >
                {{ t('iamGovernance.openReviewQueue') }}
              </RouterLink>
              <RouterLink v-else class="secondary-button compact-button link-button" to="/iam/groups">
                {{ t('iamGovernance.directGrantMigration.openGroups') }}
              </RouterLink>
            </div>
          </div>
        </template>
        <EmptyState v-else :title="t('tenantAdmin.empty.accessReviewItems')" :message="t('iamGovernance.emptyReport')" />
      </aside>
    </section>
  </section>
</template>
