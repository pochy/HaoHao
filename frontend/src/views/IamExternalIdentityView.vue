<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw, Wrench } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import type { ExternalRoleMappingBody, IamGroupBody, TenantIdentityMappingBody, ZitadelSyncOutputBody } from '../api/generated/types.gen'
import {
  fetchPlatformIamGroups,
  fetchZitadelIdentityDrift,
  fetchZitadelRoleMappings,
  fetchZitadelTenantMappings,
  repairZitadelIdentityDriftNow,
  syncZitadelIdentityNow,
} from '../api/platform-iam'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import IamHelpIconButton from '../components/IamHelpIconButton.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'

const { t, te } = useI18n()

const loading = ref(false)
const syncing = ref(false)
const repairing = ref(false)
const errorMessage = ref('')
const message = ref('')
const drift = ref<ZitadelSyncOutputBody | null>(null)
const roleMappings = ref<ExternalRoleMappingBody[]>([])
const tenantMappings = ref<TenantIdentityMappingBody[]>([])
const groups = ref<IamGroupBody[]>([])

const managedGroups = computed(() => groups.value.filter((group) => group.source !== 'local'))

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const [loadedDrift, loadedRoleMappings, loadedTenantMappings, loadedGroups] = await Promise.all([
      fetchZitadelIdentityDrift(),
      fetchZitadelRoleMappings(),
      fetchZitadelTenantMappings(),
      fetchPlatformIamGroups(),
    ])
    drift.value = loadedDrift
    roleMappings.value = loadedRoleMappings
    tenantMappings.value = loadedTenantMappings
    groups.value = loadedGroups
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function syncNow() {
  syncing.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    drift.value = await syncZitadelIdentityNow()
    message.value = t('iamPlatform.messages.syncStarted')
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    syncing.value = false
  }
}

async function repairNow() {
  repairing.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    drift.value = await repairZitadelIdentityDriftNow()
    message.value = t('iamPlatform.messages.repairApplied')
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    repairing.value = false
  }
}

function sourceLabel(value: string) {
  const key = `iamGroups.sources.${value}`
  return te(key) ? t(key) : value
}

function statusLabel(value: string) {
  const key = `iamGroups.statuses.${value}`
  return te(key) ? t(key) : value
}
</script>

<template>
  <section class="stack iam-page">
    <PageHeader
      :eyebrow="t('iamPlatform.eyebrow')"
      :title="t('iamPlatform.externalIdentity.title')"
      :description="t('iamPlatform.externalIdentity.description')"
    >
      <template #actions>
        <button class="secondary-button" type="button" :disabled="loading" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('common.refreshing') : t('common.refresh') }}
        </button>
      </template>
    </PageHeader>

    <p v-if="errorMessage" class="error-message">{{ errorMessage }}</p>
    <p v-if="message" class="notice-message">{{ message }}</p>

    <DataCard :title="t('iamPlatform.syncHealth.title')" :subtitle="t('iamPlatform.syncHealth.description')">
      <div class="section-heading-row">
        <dl class="metadata-grid access-review-summary">
          <div>
            <dt>{{ t('iamPlatform.syncHealth.drift') }}</dt>
            <dd>{{ drift?.driftCount ?? 0 }}</dd>
          </div>
          <div>
            <dt>{{ t('iamPlatform.syncHealth.groups') }}</dt>
            <dd>{{ drift?.groupCount ?? 0 }}</dd>
          </div>
          <div>
            <dt>{{ t('iamPlatform.syncHealth.members') }}</dt>
            <dd>{{ drift?.memberCount ?? 0 }}</dd>
          </div>
          <div>
            <dt>{{ t('iamPlatform.syncHealth.roles') }}</dt>
            <dd>{{ drift?.roleAssignmentCount ?? 0 }}</dd>
          </div>
        </dl>
        <IamHelpIconButton topic-key="permissionBinding" />
      </div>

      <div class="iam-form-actions">
        <button class="secondary-button" type="button" :disabled="syncing" @click="syncNow">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ syncing ? t('common.refreshing') : t('iamPlatform.syncHealth.sync') }}
        </button>
        <button class="primary-button" type="button" :disabled="repairing || !drift?.driftCount" @click="repairNow">
          <Wrench :size="16" aria-hidden="true" />
          {{ repairing ? t('common.saving') : t('iamPlatform.syncHealth.repair') }}
        </button>
      </div>
    </DataCard>

    <section class="access-review-layout">
      <DataCard :title="t('iamPlatform.externalGroups.title')" :subtitle="t('iamPlatform.externalGroups.readOnlyDescription')">
        <div v-if="managedGroups.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">{{ t('iamGroups.columns.group') }}</th>
                <th scope="col">{{ t('iamGroups.columns.source') }}</th>
                <th scope="col">{{ t('iamGroups.columns.users') }}</th>
                <th scope="col">{{ t('common.status') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="group in managedGroups" :key="group.publicId">
                <td>{{ group.displayName || group.name }}</td>
                <td>{{ sourceLabel(group.source) }}</td>
                <td>{{ (group.members ?? []).length }}</td>
                <td>
                  <StatusBadge :tone="group.status === 'active' ? 'success' : 'neutral'">
                    {{ statusLabel(group.status) }}
                  </StatusBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else :title="t('iamPlatform.externalGroups.emptyTitle')" :message="t('iamPlatform.externalGroups.emptyMessage')" />
      </DataCard>

      <aside class="panel stack">
        <div class="section-header">
          <div>
            <span class="status-pill">Zitadel</span>
            <h2>{{ t('iamPlatform.mappings.title') }}</h2>
          </div>
        </div>
        <div class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">{{ t('iamPlatform.mappings.external') }}</th>
                <th scope="col">{{ t('iamPlatform.mappings.target') }}</th>
                <th scope="col">{{ t('common.status') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="mapping in roleMappings" :key="mapping.publicId">
                <td class="monospace-cell">{{ mapping.externalRoleKey }}</td>
                <td>{{ mapping.targetScope }} / {{ mapping.targetRoleCode }}</td>
                <td>{{ statusLabel(mapping.status) }}</td>
              </tr>
              <tr v-for="mapping in tenantMappings" :key="mapping.publicId">
                <td class="monospace-cell">{{ mapping.externalOrgId }}</td>
                <td>{{ mapping.tenantDisplayName }} / {{ mapping.tenantSlug }}</td>
                <td>{{ statusLabel(mapping.status) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </aside>
    </section>

    <DataCard :title="t('iamPlatform.syncHealth.driftItems')">
      <div v-if="(drift?.items ?? []).length > 0" class="admin-table iam-table">
        <table>
          <thead>
            <tr>
              <th scope="col">{{ t('tenantAdmin.fields.kind') }}</th>
              <th scope="col">{{ t('tenantAdmin.fields.subject') }}</th>
              <th scope="col">{{ t('tenantAdmin.fields.reason') }}</th>
              <th scope="col">{{ t('iamPlatform.syncHealth.repairable') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in drift?.items ?? []" :key="`${item.kind}:${item.externalId}:${item.subject}`">
              <td>{{ item.kind }}</td>
              <td>{{ item.subject || item.externalId || '-' }}</td>
              <td>{{ item.message }}</td>
              <td>{{ item.repairable ? 'yes' : 'no' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <EmptyState v-else :title="t('iamPlatform.syncHealth.noDriftTitle')" :message="loading ? t('common.loading') : t('iamPlatform.syncHealth.noDriftMessage')" />
    </DataCard>
  </section>
</template>
