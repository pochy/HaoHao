<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, RefreshCw, Save } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import type { IamGroupBody, IamGroupCreateBodyWritable, IamGroupTenantPolicyBody, TenantBody } from '../api/generated/types.gen'
import {
  createPlatformIamGroupItem,
  fetchPlatformIamGroupTenantPolicies,
  fetchPlatformIamGroups,
  replacePlatformIamGroupTenantPolicyItems,
} from '../api/platform-iam'
import { fetchTenants } from '../api/tenants'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import IamHelpIconButton from '../components/IamHelpIconButton.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'

const { t, te } = useI18n()

const groups = ref<IamGroupBody[]>([])
const tenants = ref<TenantBody[]>([])
const policies = ref<IamGroupTenantPolicyBody[]>([])
const selectedGroupPublicId = ref('')
const selectedTenantSlugs = ref<string[]>([])
const loading = ref(false)
const savingPolicies = ref(false)
const creating = ref(false)
const errorMessage = ref('')
const message = ref('')
const createForm = ref<IamGroupCreateBodyWritable>({
  name: '',
  displayName: '',
  description: '',
  groupType: 'access',
})

const selectedGroup = computed(() => groups.value.find((group) => group.publicId === selectedGroupPublicId.value) ?? groups.value[0] ?? null)
const externalGroups = computed(() => groups.value.filter((group) => group.source !== 'local'))

watch(selectedGroup, (group) => {
  if (group) {
    selectedGroupPublicId.value = group.publicId
    void loadPolicies(group.publicId)
  }
}, { immediate: true })

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const [loadedGroups, tenantList] = await Promise.all([
      fetchPlatformIamGroups(),
      fetchTenants(),
    ])
    groups.value = loadedGroups
    tenants.value = tenantList.items ?? []
    selectedGroupPublicId.value = selectedGroup.value?.publicId ?? loadedGroups[0]?.publicId ?? ''
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function loadPolicies(groupPublicId: string) {
  try {
    policies.value = await fetchPlatformIamGroupTenantPolicies(groupPublicId)
    selectedTenantSlugs.value = policies.value
      .filter((policy) => policy.status === 'active')
      .map((policy) => policy.tenantSlug)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  }
}

async function savePolicies() {
  if (!selectedGroup.value) {
    return
  }
  savingPolicies.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    policies.value = await replacePlatformIamGroupTenantPolicyItems(selectedGroup.value.publicId, selectedTenantSlugs.value)
    message.value = t('iamPlatform.messages.allowlistSaved')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    savingPolicies.value = false
  }
}

async function createGroup() {
  creating.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const group = await createPlatformIamGroupItem({
      ...createForm.value,
      displayName: createForm.value.displayName || createForm.value.name,
    })
    groups.value = [group, ...groups.value]
    selectedGroupPublicId.value = group.publicId
    createForm.value = {
      name: '',
      displayName: '',
      description: '',
      groupType: 'access',
    }
    message.value = t('iamPlatform.messages.groupCreated')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    creating.value = false
  }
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
</script>

<template>
  <section class="stack iam-page">
    <PageHeader
      :eyebrow="t('iamPlatform.eyebrow')"
      :title="t('iamPlatform.groups.title')"
      :description="t('iamPlatform.groups.description')"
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

    <section class="access-review-layout">
      <DataCard :title="t('iamPlatform.groups.listTitle', { count: groups.length })">
        <div v-if="groups.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">{{ t('iamGroups.columns.group') }}</th>
                <th scope="col">{{ t('iamGroups.columns.type') }}</th>
                <th scope="col">{{ t('iamGroups.columns.source') }}</th>
                <th scope="col">{{ t('common.status') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="group in groups"
                :key="group.publicId"
                class="access-review-row"
                :class="{ active: selectedGroup?.publicId === group.publicId }"
                @click="selectedGroupPublicId = group.publicId"
              >
                <td>
                  {{ group.displayName || group.name }}
                  <span class="cell-subtle">{{ group.publicId }}</span>
                </td>
                <td>{{ groupTypeLabel(group.groupType) }}</td>
                <td>{{ sourceLabel(group.source) }}</td>
                <td>
                  <StatusBadge :tone="group.status === 'active' ? 'success' : 'neutral'">
                    {{ statusLabel(group.status) }}
                  </StatusBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else :title="t('iamPlatform.groups.emptyTitle')" :message="loading ? t('common.loading') : t('iamPlatform.groups.emptyMessage')" />
      </DataCard>

      <aside class="panel stack">
        <template v-if="selectedGroup">
          <div class="section-heading-row">
            <div>
              <span class="status-pill">{{ sourceLabel(selectedGroup.source) }}</span>
              <h2>{{ selectedGroup.displayName || selectedGroup.name }}</h2>
            </div>
            <IamHelpIconButton topic-key="permissionBinding" />
          </div>

          <p v-if="selectedGroup.source !== 'local'" class="form-hint">
            {{ t('iamPlatform.groups.externalReadOnly') }}
          </p>

          <div class="stack">
            <strong>{{ t('iamPlatform.allowlist.title') }}</strong>
            <p class="form-hint">{{ t('iamPlatform.allowlist.description') }}</p>
            <div class="iam-role-grid">
              <label v-for="tenant in tenants" :key="tenant.slug" class="iam-choice-card">
                <input v-model="selectedTenantSlugs" type="checkbox" :value="tenant.slug">
                <span>
                  <strong>{{ tenant.displayName }}</strong>
                  <small>{{ tenant.slug }}</small>
                </span>
              </label>
            </div>
            <div class="iam-form-actions">
              <button class="primary-button" type="button" :disabled="savingPolicies" @click="savePolicies">
                <Save :size="16" aria-hidden="true" />
                {{ savingPolicies ? t('common.saving') : t('iamPlatform.allowlist.save') }}
              </button>
            </div>
          </div>
        </template>
      </aside>
    </section>

    <DataCard :title="t('iamPlatform.groups.createTitle')">
      <form class="admin-form-grid" @submit.prevent="createGroup">
        <label class="field">
          <span class="field-label">{{ t('iamGroups.fields.name') }}</span>
          <input v-model="createForm.name" class="field-input" required autocomplete="off">
        </label>
        <label class="field">
          <span class="field-label">{{ t('iamGroups.fields.displayName') }}</span>
          <input v-model="createForm.displayName" class="field-input" autocomplete="off">
        </label>
        <label class="field admin-form-wide">
          <span class="field-label">{{ t('iamGroups.fields.description') }}</span>
          <textarea v-model="createForm.description" class="field-input" rows="3" />
        </label>
        <div class="iam-form-actions admin-form-wide">
          <button class="primary-button" type="submit" :disabled="creating || !createForm.name.trim()">
            <Plus :size="16" aria-hidden="true" />
            {{ creating ? t('common.saving') : t('iamPlatform.groups.create') }}
          </button>
        </div>
      </form>
    </DataCard>

    <DataCard :title="t('iamPlatform.externalGroups.title')" :subtitle="t('iamPlatform.externalGroups.description')">
      <div v-if="externalGroups.length > 0" class="admin-table iam-table">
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
            <tr v-for="group in externalGroups" :key="group.publicId">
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
  </section>
</template>
