<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw, Wrench } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import type { TenantAdminDriveSyncOutputBody, ZitadelSyncOutputBody } from '../api/generated/types.gen'
import { repairZitadelIdentityDriftNow, fetchZitadelIdentityDrift } from '../api/platform-iam'
import {
  fetchTenantAdminDataAccessDrift,
  fetchTenantAdminDriveDrift,
  repairTenantAdminDataAccessSync,
  repairTenantAdminDriveSync,
} from '../api/tenant-admin'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import IamHelpIconButton from '../components/IamHelpIconButton.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'

type SyncDomainKey = 'drive' | 'dataAccess' | 'externalIdentity'
type SyncOutput = TenantAdminDriveSyncOutputBody | ZitadelSyncOutputBody
type SyncRow = {
  key: string
  title: string
  subtitle: string
  status: string
  error?: string
  repairable?: boolean
}

const { t, te } = useI18n()
const { activeTenant, loadIamAccess } = useIamAccess()

const drive = ref<TenantAdminDriveSyncOutputBody | null>(null)
const dataAccess = ref<TenantAdminDriveSyncOutputBody | null>(null)
const externalIdentity = ref<ZitadelSyncOutputBody | null>(null)
const driveResult = ref<TenantAdminDriveSyncOutputBody | null>(null)
const dataAccessResult = ref<TenantAdminDriveSyncOutputBody | null>(null)
const externalIdentityResult = ref<ZitadelSyncOutputBody | null>(null)
const loading = ref<Record<SyncDomainKey, boolean>>({
  drive: false,
  dataAccess: false,
  externalIdentity: false,
})
const repairing = ref<Record<SyncDomainKey, boolean>>({
  drive: false,
  dataAccess: false,
  externalIdentity: false,
})
const errors = ref<Record<SyncDomainKey, string>>({
  drive: '',
  dataAccess: '',
  externalIdentity: '',
})

const tenantSlug = computed(() => activeTenant.value?.slug ?? '')
const loadingAny = computed(() => Object.values(loading.value).some(Boolean))

onMounted(() => {
  void loadAll()
})

async function loadAll() {
  await loadIamAccess()
  if (tenantSlug.value) {
    await Promise.all([loadDomain('drive'), loadDomain('dataAccess'), loadDomain('externalIdentity')])
    return
  }
  await loadDomain('externalIdentity')
}

async function loadDomain(domain: SyncDomainKey) {
  loading.value = { ...loading.value, [domain]: true }
  errors.value = { ...errors.value, [domain]: '' }
  try {
    if (domain === 'drive') {
      drive.value = await fetchTenantAdminDriveDrift(tenantSlug.value)
      return
    }
    if (domain === 'dataAccess') {
      dataAccess.value = await fetchTenantAdminDataAccessDrift(tenantSlug.value)
      return
    }
    externalIdentity.value = await fetchZitadelIdentityDrift()
  } catch (error) {
    errors.value = { ...errors.value, [domain]: toApiErrorMessage(error) }
  } finally {
    loading.value = { ...loading.value, [domain]: false }
  }
}

async function repairDomain(domain: SyncDomainKey) {
  repairing.value = { ...repairing.value, [domain]: true }
  errors.value = { ...errors.value, [domain]: '' }
  try {
    if (domain === 'drive') {
      driveResult.value = await repairTenantAdminDriveSync(tenantSlug.value)
      drive.value = driveResult.value
      return
    }
    if (domain === 'dataAccess') {
      dataAccessResult.value = await repairTenantAdminDataAccessSync(tenantSlug.value)
      dataAccess.value = dataAccessResult.value
      return
    }
    externalIdentityResult.value = await repairZitadelIdentityDriftNow()
    externalIdentity.value = externalIdentityResult.value
  } catch (error) {
    errors.value = { ...errors.value, [domain]: toApiErrorMessage(error) }
  } finally {
    repairing.value = { ...repairing.value, [domain]: false }
  }
}

function outputFor(domain: SyncDomainKey): SyncOutput | null {
  if (domain === 'drive') {
    return drive.value
  }
  if (domain === 'dataAccess') {
    return dataAccess.value
  }
  return externalIdentity.value
}

function resultFor(domain: SyncDomainKey): SyncOutput | null {
  if (domain === 'drive') {
    return driveResult.value
  }
  if (domain === 'dataAccess') {
    return dataAccessResult.value
  }
  return externalIdentityResult.value
}

function driftCount(output: SyncOutput | null) {
  if (!output) {
    return 0
  }
  if ('driftCount' in output) {
    return output.driftCount
  }
  return output.items?.length ?? 0
}

function statusTone(domain: SyncDomainKey) {
  const output = outputFor(domain)
  if (!output) {
    return 'neutral'
  }
  return driftCount(output) > 0 ? 'warning' : 'success'
}

function statusText(domain: SyncDomainKey) {
  const output = outputFor(domain)
  if (!output) {
    return t('iamSyncHealth.status.unavailable')
  }
  return driftCount(output) > 0 ? t('iamSyncHealth.status.drift') : t('iamSyncHealth.status.clean')
}

function previewLabel(domain: SyncDomainKey) {
  if (outputFor(domain)) {
    return t('iamSyncHealth.previewReady')
  }
  return errors.value[domain] ? t('iamSyncHealth.previewUnavailable') : t('common.loading')
}

function repairButtonLabel(domain: SyncDomainKey) {
  const output = outputFor(domain)
  if (!output) {
    return t('iamSyncHealth.repairUnavailable')
  }
  if (driftCount(output) === 0) {
    return t('iamSyncHealth.noRepairNeeded')
  }
  return t('iamSyncHealth.repair')
}

function syncItemStatusLabel(value: string) {
  const key = `iamSyncHealth.status.${value}`
  return te(key) ? t(key) : value
}

function repairedCount(output: SyncOutput | null) {
  if (!output) {
    return 0
  }
  if ('repairedCount' in output) {
    return output.repairedCount
  }
  return output.items?.filter((item) => !item.error).length ?? 0
}

function rowsFor(domain: SyncDomainKey): SyncRow[] {
  const output = outputFor(domain)
  if (!output) {
    return []
  }
  if ('driftCount' in output) {
    return (output.items ?? []).map((item) => ({
      key: `${domain}:${item.kind}:${item.externalId ?? ''}:${item.subject ?? ''}:${item.message}`,
      title: `${item.kind} / ${item.message}`,
      subtitle: [item.externalId, item.subject, item.targetScope, item.roleCode].filter(Boolean).join(' / '),
      status: item.repairable ? t('iamSyncHealth.repairable') : t('iamSyncHealth.manualReview'),
      repairable: item.repairable,
    }))
  }
  return (output.items ?? []).map((item) => ({
    key: `${domain}:${item.kind}:${item.publicId}:${item.action}:${item.status}`,
    title: `${item.kind} / ${item.action}`,
    subtitle: item.publicId,
    status: syncItemStatusLabel(item.status),
    error: item.error,
    repairable: !item.error,
  }))
}

function resultLabel(domain: SyncDomainKey) {
  const result = resultFor(domain)
  return t('iamSyncHealth.resultSummary', {
    count: repairedCount(result),
    total: result ? rowsFor(domain).length : 0,
  })
}
</script>

<template>
  <section class="stack iam-page">
    <PageHeader
      :eyebrow="t('iamGroups.eyebrow')"
      :title="t('iamSyncHealth.title')"
      :description="activeTenant ? t('iamSyncHealth.description', { tenant: `${activeTenant.displayName} / ${activeTenant.slug}` }) : t('iamSyncHealth.descriptionNoTenant')"
    >
      <template #actions>
        <button class="secondary-button" type="button" :disabled="loadingAny" @click="loadAll">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loadingAny ? t('common.refreshing') : t('common.refresh') }}
        </button>
        <IamHelpIconButton topic-key="syncHealth" />
      </template>
    </PageHeader>

    <section class="iam-sync-health-grid">
      <DataCard
        v-for="domain in (['drive', 'dataAccess', 'externalIdentity'] as SyncDomainKey[])"
        :key="domain"
        :title="t(`iamSyncHealth.domains.${domain}.title`)"
        :subtitle="t(`iamSyncHealth.domains.${domain}.description`)"
      >
        <div class="stack iam-sync-health-card">
          <p v-if="errors[domain]" class="error-message">{{ errors[domain] }}</p>

          <dl class="iam-overview-grid iam-sync-health-summary">
            <div>
              <dt>{{ t('iamSyncHealth.fields.drift') }}</dt>
              <dd>{{ driftCount(outputFor(domain)) }}</dd>
            </div>
            <div>
              <dt>{{ t('common.status') }}</dt>
              <dd>
                <StatusBadge :tone="statusTone(domain)">
                  {{ statusText(domain) }}
                </StatusBadge>
              </dd>
            </div>
            <div>
              <dt>{{ t('iamSyncHealth.fields.preview') }}</dt>
              <dd>{{ previewLabel(domain) }}</dd>
            </div>
            <div>
              <dt>{{ t('iamSyncHealth.fields.authority') }}</dt>
              <dd>{{ t(`iamSyncHealth.domains.${domain}.authority`) }}</dd>
            </div>
          </dl>

          <div class="iam-form-actions">
            <button class="secondary-button" type="button" :disabled="loading[domain]" @click="loadDomain(domain)">
              <RefreshCw :size="16" aria-hidden="true" />
              {{ loading[domain] ? t('common.refreshing') : t('iamSyncHealth.checkDrift') }}
            </button>
            <button
              class="primary-button"
              type="button"
              :disabled="repairing[domain] || driftCount(outputFor(domain)) === 0"
              @click="repairDomain(domain)"
            >
              <Wrench :size="16" aria-hidden="true" />
              {{ repairing[domain] ? t('common.saving') : repairButtonLabel(domain) }}
            </button>
          </div>

          <p v-if="resultFor(domain)" class="notice-message">{{ resultLabel(domain) }}</p>

          <div v-if="rowsFor(domain).length > 0" class="admin-table iam-table">
            <table>
              <thead>
                <tr>
                  <th scope="col">{{ t('iamSyncHealth.fields.item') }}</th>
                  <th scope="col">{{ t('iamSyncHealth.fields.target') }}</th>
                  <th scope="col">{{ t('common.status') }}</th>
                  <th scope="col">{{ t('iamSyncHealth.fields.error') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in rowsFor(domain)" :key="item.key">
                  <td>{{ item.title }}</td>
                  <td class="monospace-cell">{{ item.subtitle || '-' }}</td>
                  <td>{{ item.status }}</td>
                  <td>{{ item.error || '-' }}</td>
                </tr>
              </tbody>
            </table>
          </div>

          <EmptyState
            v-else
            :title="errors[domain] ? t('iamSyncHealth.unavailableTitle') : t('iamSyncHealth.emptyTitle')"
            :message="loading[domain] ? t('common.loading') : errors[domain] ? t('iamSyncHealth.unavailableMessage') : t('iamSyncHealth.emptyMessage')"
          />
        </div>
      </DataCard>
    </section>
  </section>
</template>
