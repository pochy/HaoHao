<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, RefreshCw, Trash2, Wrench } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import type { ExternalRoleMappingBody, IamGroupBody, TenantIdentityMappingBody, ZitadelSyncOutputBody } from '../api/generated/types.gen'
import {
  createZitadelRoleMappingItem,
  createZitadelTenantMappingItem,
  fetchPlatformIamGroups,
  fetchZitadelIdentityDrift,
  fetchZitadelRoleMappings,
  fetchZitadelTenantMappings,
  importZitadelIamGroupItem,
  repairZitadelIdentityDriftNow,
  revokeZitadelRoleMappingItem,
  revokeZitadelTenantMappingItem,
  syncZitadelIdentityNow,
} from '../api/platform-iam'
import { fetchTenants } from '../api/tenants'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import IamHelpIconButton from '../components/IamHelpIconButton.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import type { TenantBody } from '../api/generated/types.gen'

const { t, te } = useI18n()

const loading = ref(false)
const syncing = ref(false)
const repairing = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const message = ref('')
const drift = ref<ZitadelSyncOutputBody | null>(null)
const roleMappings = ref<ExternalRoleMappingBody[]>([])
const tenantMappings = ref<TenantIdentityMappingBody[]>([])
const groups = ref<IamGroupBody[]>([])
const tenants = ref<TenantBody[]>([])
const roleForm = ref({
  externalProjectId: '',
  externalRoleKey: '',
  targetScope: 'tenant' as 'platform' | 'tenant',
  targetRoleCode: 'tenant_viewer',
})
const tenantForm = ref({
  externalOrgId: '',
  externalOrgDomain: '',
  tenantSlug: '',
})
const importForm = ref({
  externalGroupId: '',
  name: '',
  displayName: '',
  description: '',
})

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
    const tenantList = await fetchTenants()
    drift.value = loadedDrift
    roleMappings.value = loadedRoleMappings
    tenantMappings.value = loadedTenantMappings
    groups.value = loadedGroups
    tenants.value = tenantList.items ?? []
    tenantForm.value.tenantSlug ||= tenants.value[0]?.slug ?? ''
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

async function createRoleMapping() {
  if (!roleForm.value.externalRoleKey.trim() || !roleForm.value.targetRoleCode.trim()) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await createZitadelRoleMappingItem({
      externalRoleKey: roleForm.value.externalRoleKey.trim(),
      targetScope: roleForm.value.targetScope,
      targetRoleCode: roleForm.value.targetRoleCode.trim(),
      ...(roleForm.value.externalProjectId.trim() ? { externalProjectId: roleForm.value.externalProjectId.trim() } : {}),
    })
    roleForm.value.externalProjectId = ''
    roleForm.value.externalRoleKey = ''
    roleForm.value.targetRoleCode = 'tenant_viewer'
    message.value = t('iamPlatform.messages.mappingSaved')
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function createTenantMapping() {
  if (!tenantForm.value.externalOrgId.trim() || !tenantForm.value.tenantSlug) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await createZitadelTenantMappingItem({
      externalOrgId: tenantForm.value.externalOrgId.trim(),
      tenantSlug: tenantForm.value.tenantSlug,
      ...(tenantForm.value.externalOrgDomain.trim() ? { externalOrgDomain: tenantForm.value.externalOrgDomain.trim() } : {}),
    })
    tenantForm.value.externalOrgId = ''
    tenantForm.value.externalOrgDomain = ''
    message.value = t('iamPlatform.messages.mappingSaved')
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function importGroup() {
  if (!importForm.value.externalGroupId.trim()) {
    return
  }
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await importZitadelIamGroupItem({
      externalGroupId: importForm.value.externalGroupId.trim(),
      ...(importForm.value.name.trim() ? { name: importForm.value.name.trim() } : {}),
      ...(importForm.value.displayName.trim() ? { displayName: importForm.value.displayName.trim() } : {}),
      ...(importForm.value.description.trim() ? { description: importForm.value.description.trim() } : {}),
    })
    importForm.value = { externalGroupId: '', name: '', displayName: '', description: '' }
    message.value = t('iamPlatform.messages.groupImported')
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function revokeRoleMapping(mapping: ExternalRoleMappingBody) {
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await revokeZitadelRoleMappingItem(mapping.publicId)
    message.value = t('iamPlatform.messages.mappingRevoked')
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

async function revokeTenantMapping(mapping: TenantIdentityMappingBody) {
  saving.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await revokeZitadelTenantMappingItem(mapping.publicId)
    message.value = t('iamPlatform.messages.mappingRevoked')
    await load()
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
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

function driftKindLabel(value: string) {
  const key = `iamPlatform.syncHealth.driftKinds.${value}`
  return te(key) ? t(key) : value
}

function driftMessageLabel(value: string) {
  const key = `iamPlatform.syncHealth.driftMessages.${value}`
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

    <DataCard :title="t('iamPlatform.mappings.manageTitle')" :subtitle="t('iamPlatform.mappings.manageDescription')">
      <div class="section-heading-row">
        <div>
          <strong>{{ t('iamPlatform.mappings.sourceOfTruthTitle') }}</strong>
          <p class="form-hint">{{ t('iamPlatform.mappings.sourceOfTruthDescription') }}</p>
        </div>
        <IamHelpIconButton topic-key="permissionBinding" />
      </div>
      <section class="admin-form-grid">
        <form class="stack" @submit.prevent="createRoleMapping">
          <h3>{{ t('iamPlatform.mappings.roleMappingTitle') }}</h3>
          <label class="field">
            <span class="field-label">{{ t('iamPlatform.mappings.externalRoleKey') }}</span>
            <input v-model="roleForm.externalRoleKey" class="field-input" required>
          </label>
          <label class="field">
            <span class="field-label">{{ t('iamPlatform.mappings.externalProjectId') }}</span>
            <input v-model="roleForm.externalProjectId" class="field-input">
          </label>
          <label class="field">
            <span class="field-label">{{ t('iamPlatform.mappings.targetScope') }}</span>
            <select v-model="roleForm.targetScope" class="field-input">
              <option value="tenant">tenant</option>
              <option value="platform">platform</option>
            </select>
          </label>
          <label class="field">
            <span class="field-label">{{ t('iamPlatform.mappings.targetRoleCode') }}</span>
            <input v-model="roleForm.targetRoleCode" class="field-input" required>
          </label>
          <button class="primary-button" type="submit" :disabled="saving">
            <Plus :size="16" aria-hidden="true" />
            {{ t('iamPlatform.mappings.createRole') }}
          </button>
        </form>

        <form class="stack" @submit.prevent="createTenantMapping">
          <h3>{{ t('iamPlatform.mappings.tenantMappingTitle') }}</h3>
          <label class="field">
            <span class="field-label">{{ t('iamPlatform.mappings.externalOrgId') }}</span>
            <input v-model="tenantForm.externalOrgId" class="field-input" required>
          </label>
          <label class="field">
            <span class="field-label">{{ t('iamPlatform.mappings.externalOrgDomain') }}</span>
            <input v-model="tenantForm.externalOrgDomain" class="field-input">
          </label>
          <label class="field">
            <span class="field-label">{{ t('common.activeTenant') }}</span>
            <select v-model="tenantForm.tenantSlug" class="field-input" required>
              <option v-for="tenant in tenants" :key="tenant.slug" :value="tenant.slug">
                {{ tenant.displayName }} / {{ tenant.slug }}
              </option>
            </select>
          </label>
          <button class="primary-button" type="submit" :disabled="saving">
            <Plus :size="16" aria-hidden="true" />
            {{ t('iamPlatform.mappings.createTenant') }}
          </button>
        </form>

        <form class="stack" @submit.prevent="importGroup">
          <h3>{{ t('iamPlatform.mappings.importGroupTitle') }}</h3>
          <label class="field">
            <span class="field-label">{{ t('iamPlatform.mappings.externalGroupId') }}</span>
            <input v-model="importForm.externalGroupId" class="field-input" required>
          </label>
          <label class="field">
            <span class="field-label">{{ t('iamGroups.fields.name') }}</span>
            <input v-model="importForm.name" class="field-input">
          </label>
          <label class="field">
            <span class="field-label">{{ t('iamGroups.fields.displayName') }}</span>
            <input v-model="importForm.displayName" class="field-input">
          </label>
          <label class="field">
            <span class="field-label">{{ t('iamGroups.fields.description') }}</span>
            <textarea v-model="importForm.description" class="field-input" rows="3" />
          </label>
          <button class="primary-button" type="submit" :disabled="saving">
            <Plus :size="16" aria-hidden="true" />
            {{ t('iamPlatform.mappings.importGroup') }}
          </button>
        </form>
      </section>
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
                <th scope="col">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="mapping in roleMappings" :key="mapping.publicId">
                <td class="monospace-cell">{{ mapping.externalRoleKey }}</td>
                <td>{{ mapping.targetScope }} / {{ mapping.targetRoleCode }}</td>
                <td>{{ statusLabel(mapping.status) }}</td>
                <td>
                  <button class="icon-button danger" type="button" :disabled="saving || mapping.status !== 'active'" :aria-label="t('iamPlatform.mappings.revoke')" @click="revokeRoleMapping(mapping)">
                    <Trash2 :size="16" aria-hidden="true" />
                  </button>
                </td>
              </tr>
              <tr v-for="mapping in tenantMappings" :key="mapping.publicId">
                <td class="monospace-cell">{{ mapping.externalOrgId }}</td>
                <td>{{ mapping.tenantDisplayName }} / {{ mapping.tenantSlug }}</td>
                <td>{{ statusLabel(mapping.status) }}</td>
                <td>
                  <button class="icon-button danger" type="button" :disabled="saving || mapping.status !== 'active'" :aria-label="t('iamPlatform.mappings.revoke')" @click="revokeTenantMapping(mapping)">
                    <Trash2 :size="16" aria-hidden="true" />
                  </button>
                </td>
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
              <td>{{ driftKindLabel(item.kind) }}</td>
              <td>{{ item.subject || item.externalId || '-' }}</td>
              <td>{{ driftMessageLabel(item.message) }}</td>
              <td>{{ item.repairable ? t('common.enabled') : t('common.disabled') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <EmptyState v-else :title="t('iamPlatform.syncHealth.noDriftTitle')" :message="loading ? t('common.loading') : t('iamPlatform.syncHealth.noDriftMessage')" />
    </DataCard>
  </section>
</template>
