<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw, Send, X } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import type { IamGroupBody, IamGroupJoinRequestBody } from '../api/generated/types.gen'
import {
  cancelTenantIamGroupJoinRequestItem,
  createTenantIamGroupJoinRequestItem,
  fetchMyTenantIamGroupJoinRequests,
  fetchTenantIamGroups,
} from '../api/iam'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import IamHelpIconButton from '../components/IamHelpIconButton.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'

type RequestStatus = 'all' | 'pending' | 'approved' | 'rejected' | 'cancelled'

const { t } = useI18n()
const { activeTenant, loadIamAccess } = useIamAccess()

const groups = ref<IamGroupBody[]>([])
const requests = ref<IamGroupJoinRequestBody[]>([])
const selectedGroupPublicId = ref('')
const requestReason = ref('')
const requestedExpiresAt = ref('')
const status = ref<RequestStatus>('all')
const loading = ref(false)
const submitting = ref(false)
const cancelling = ref('')
const errorMessage = ref('')
const message = ref('')

const tenantSlug = computed(() => activeTenant.value?.slug ?? '')
const requestableGroups = computed(() => groups.value.filter((group) => group.status === 'active' && group.source === 'local'))
const selectedGroup = computed(() => requestableGroups.value.find((group) => group.publicId === selectedGroupPublicId.value) ?? requestableGroups.value[0] ?? null)
const pendingRequestGroupIds = computed(() => new Set(requests.value.filter((item) => item.status === 'pending').map((item) => item.groupPublicId)))

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await loadIamAccess()
    if (!tenantSlug.value) {
      return
    }
    const [loadedGroups, loadedRequests] = await Promise.all([
      fetchTenantIamGroups(tenantSlug.value),
      fetchMyTenantIamGroupJoinRequests(tenantSlug.value, status.value),
    ])
    groups.value = loadedGroups
    requests.value = loadedRequests
    selectedGroupPublicId.value = selectedGroup.value?.publicId ?? requestableGroups.value[0]?.publicId ?? ''
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function submitRequest() {
  const group = selectedGroup.value
  if (!tenantSlug.value || !group) {
    return
  }
  submitting.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await createTenantIamGroupJoinRequestItem(tenantSlug.value, group.publicId, {
      reason: requestReason.value.trim() || undefined,
      requestedExpiresAt: requestedExpiresAt.value ? `${requestedExpiresAt.value}T00:00:00Z` : undefined,
    })
    requestReason.value = ''
    requestedExpiresAt.value = ''
    await load()
    message.value = t('iamJoinRequests.messages.created')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    submitting.value = false
  }
}

async function cancelRequest(request: IamGroupJoinRequestBody) {
  if (!tenantSlug.value || request.status !== 'pending') {
    return
  }
  cancelling.value = request.publicId
  errorMessage.value = ''
  message.value = ''
  try {
    await cancelTenantIamGroupJoinRequestItem(tenantSlug.value, request.groupPublicId, request.publicId)
    await load()
    message.value = t('iamJoinRequests.messages.cancelled')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    cancelling.value = ''
  }
}
</script>

<template>
  <section class="stack iam-page">
    <PageHeader
      :eyebrow="t('iamGroups.eyebrow')"
      :title="t('iamJoinRequests.title')"
      :description="activeTenant ? t('iamJoinRequests.description', { tenant: `${activeTenant.displayName} / ${activeTenant.slug}` }) : t('iamGroups.noActiveTenant')"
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
      <DataCard :title="t('iamJoinRequests.requestTitle')" :subtitle="t('iamJoinRequests.requestSubtitle')">
        <form class="stack" @submit.prevent="submitRequest">
          <label class="field">
            <span class="field-label">
              {{ t('iamGroups.columns.group') }}
              <IamHelpIconButton topic-key="permissionBinding" />
            </span>
            <select v-model="selectedGroupPublicId" class="field-input" required>
              <option v-for="group in requestableGroups" :key="group.publicId" :value="group.publicId">
                {{ group.displayName || group.name }}
              </option>
            </select>
          </label>

          <label class="field">
            <span class="field-label">{{ t('iamJoinRequests.fields.reason') }}</span>
            <textarea v-model="requestReason" class="field-input" rows="4" maxlength="1000" :placeholder="t('iamJoinRequests.reasonPlaceholder')" />
          </label>

          <label class="field">
            <span class="field-label">{{ t('iamJoinRequests.fields.requestedExpiresAt') }}</span>
            <input v-model="requestedExpiresAt" class="field-input" type="date">
          </label>

          <div class="iam-next-preview">
            <div>
              <strong>{{ selectedGroup?.displayName || selectedGroup?.name || t('common.none') }}</strong>
              <span>{{ selectedGroup?.description || t('iamJoinRequests.noGroupDescription') }}</span>
            </div>
            <div>
              <strong>{{ t('iamJoinRequests.approverContextTitle') }}</strong>
              <span>{{ t('iamJoinRequests.approverContextDescription') }}</span>
            </div>
          </div>

          <div class="iam-form-actions">
            <button class="primary-button" type="submit" :disabled="submitting || !selectedGroup || pendingRequestGroupIds.has(selectedGroup.publicId)">
              <Send :size="16" aria-hidden="true" />
              {{ submitting ? t('common.saving') : t('iamJoinRequests.requestAccess') }}
            </button>
          </div>
        </form>
      </DataCard>

      <DataCard :title="t('iamJoinRequests.myRequestsTitle')">
        <form class="iam-toolbar" @submit.prevent="load">
          <label class="field">
            <span class="field-label">{{ t('common.status') }}</span>
            <select v-model="status" class="field-input">
              <option value="all">{{ t('tenantAdmin.accessReview.focus.all') }}</option>
              <option value="pending">pending</option>
              <option value="approved">approved</option>
              <option value="rejected">rejected</option>
              <option value="cancelled">cancelled</option>
            </select>
          </label>
          <button class="secondary-button" type="submit" :disabled="loading">{{ t('tenantAdmin.actions.applyFilters') }}</button>
        </form>

        <div v-if="requests.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">{{ t('iamGroups.columns.group') }}</th>
                <th scope="col">{{ t('iamJoinRequests.fields.reason') }}</th>
                <th scope="col">{{ t('common.status') }}</th>
                <th scope="col">{{ t('iamGroups.columns.expires') }}</th>
                <th scope="col">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="request in requests" :key="request.publicId">
                <td>{{ request.groupDisplayName || request.groupName }}</td>
                <td>{{ request.reason || '-' }}</td>
                <td>
                  <StatusBadge :tone="request.status === 'approved' ? 'success' : request.status === 'pending' ? 'warning' : 'neutral'">
                    {{ request.status }}
                  </StatusBadge>
                </td>
                <td>{{ request.requestedExpiresAt ? request.requestedExpiresAt.slice(0, 10) : '-' }}</td>
                <td>
                  <button
                    v-if="request.status === 'pending'"
                    class="icon-button danger"
                    type="button"
                    :disabled="cancelling === request.publicId"
                    :aria-label="t('iamJoinRequests.cancelRequest')"
                    @click="cancelRequest(request)"
                  >
                    <X :size="16" aria-hidden="true" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else :title="t('iamJoinRequests.emptyTitle')" :message="loading ? t('common.loading') : t('iamJoinRequests.emptyMessage')" />
      </DataCard>
    </section>
  </section>
</template>
