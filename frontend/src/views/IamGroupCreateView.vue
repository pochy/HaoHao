<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Save } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import { addTenantIamGroupMemberItem, createTenantIamGroupItem } from '../api/iam'
import type { IamGroupCreateBody, TenantAdminMembershipBody } from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import PageHeader from '../components/PageHeader.vue'
import { useIamAccess } from '../composables/useIamAccess'
import { useTenantAdminStore } from '../stores/tenant-admin'

type GroupType = IamGroupCreateBody['groupType']

const router = useRouter()
const { t } = useI18n()
const tenantAdminStore = useTenantAdminStore()
const { activeTenant, canUseActiveTenantIam, hasAccess, loadIamAccess } = useIamAccess()

const name = ref('')
const displayName = ref('')
const description = ref('')
const groupType = ref<GroupType>('org')
const selectedMembers = ref<string[]>([])
const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')

const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const memberships = computed<TenantAdminMembershipBody[]>(() => (
  tenantAdminStore.current?.tenant.slug === activeTenantSlug.value
    ? (tenantAdminStore.current.memberships ?? []).filter((member) => !member.deactivated)
    : []
))
const canSubmit = computed(() => (
  canUseActiveTenantIam.value
  && name.value.trim().length > 0
  && !saving.value
))

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''

  try {
    await loadIamAccess()
    if (activeTenantSlug.value && hasAccess.value) {
      await tenantAdminStore.loadOne(activeTenantSlug.value).catch(() => undefined)
    }
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function submit() {
  if (!canSubmit.value || !activeTenantSlug.value) {
    return
  }

  saving.value = true
  errorMessage.value = ''

  try {
    const group = await createTenantIamGroupItem(activeTenantSlug.value, {
      name: name.value.trim(),
      displayName: displayName.value.trim() || undefined,
      description: description.value.trim() || undefined,
      groupType: groupType.value,
    })

    await Promise.all(selectedMembers.value.map((userPublicId) => (
      addTenantIamGroupMemberItem(activeTenantSlug.value, group.publicId, { userPublicId })
    )))

    await router.push(`/iam/groups/${group.publicId}`)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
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
      :title="t('iamGroups.createTitle')"
      :description="activeTenant ? t('iamGroups.createDescription', { tenant: `${activeTenant.displayName} / ${activeTenant.slug}` }) : t('iamGroups.noActiveTenant')"
    >
      <template #actions>
        <RouterLink class="secondary-button link-button" to="/iam/groups">
          <ArrowLeft :size="16" aria-hidden="true" />
          {{ t('iamGroups.backToGroups') }}
        </RouterLink>
      </template>
    </PageHeader>

    <form class="stack" @submit.prevent="submit">
      <DataCard :title="t('iamGroups.createBasicsTitle')">
        <div class="admin-form">
          <label class="field">
            <span class="field-label">{{ t('iamGroups.fields.name') }}</span>
            <input v-model="name" class="field-input" autocomplete="off" maxlength="128" required>
          </label>

          <label class="field">
            <span class="field-label">{{ t('iamGroups.fields.displayName') }}</span>
            <input v-model="displayName" class="field-input" autocomplete="off" maxlength="160">
          </label>

          <label class="field">
            <span class="field-label">{{ t('iamGroups.fields.groupType') }}</span>
            <select v-model="groupType" class="field-input">
              <option value="org">{{ t('iamGroups.groupTypes.org') }}</option>
              <option value="access">{{ t('iamGroups.groupTypes.access') }}</option>
              <option value="collaboration">{{ t('iamGroups.groupTypes.collaboration') }}</option>
              <option value="enforcement">{{ t('iamGroups.groupTypes.enforcement') }}</option>
            </select>
          </label>

          <label class="field form-span">
            <span class="field-label">{{ t('iamGroups.fields.description') }}</span>
            <textarea v-model="description" class="field-input textarea-input" rows="4" />
          </label>
        </div>
      </DataCard>

      <DataCard :title="t('iamGroups.initialMembersTitle')" :subtitle="t('iamGroups.initialMembersSubtitle')">
        <div v-if="memberships.length > 0" class="iam-member-picker">
          <label v-for="member in memberships" :key="member.userPublicId" class="iam-member-picker-row">
            <input v-model="selectedMembers" type="checkbox" :value="member.userPublicId">
            <span>
              <strong>{{ member.displayName || member.email }}</strong>
              <small>{{ member.email }}</small>
            </span>
          </label>
        </div>
        <p v-else class="form-hint">
          {{ loading ? t('common.loading') : t('iamGroups.noMembersAvailable') }}
        </p>
      </DataCard>

      <p v-if="errorMessage" class="error-message">
        {{ errorMessage }}
      </p>

      <div class="iam-form-actions">
        <RouterLink class="secondary-button link-button" to="/iam/groups">
          {{ t('common.cancel') }}
        </RouterLink>
        <button class="primary-button" :disabled="!canSubmit" type="submit">
          <Save :size="16" aria-hidden="true" />
          {{ saving ? t('common.saving') : t('iamGroups.createGroup') }}
        </button>
      </div>
    </form>
  </section>
</template>
