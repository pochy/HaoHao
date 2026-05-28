<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { ArrowLeft, Check, ChevronLeft, ChevronRight, KeyRound, Plus, Search, UserRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'

import { toApiErrorMessage } from '../api/client'
import { fetchTenantIamGroups } from '../api/iam'
import { createTenantUser } from '../api/tenant-admin'
import type { IamGroupBody, TenantAdminUserCreateBody } from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import PageHeader from '../components/PageHeader.vue'
import { useIamAccess } from '../composables/useIamAccess'

type CreateStep = 1 | 2 | 3

const tenantRoleOptions = [
  'tenant_user',
  'tenant_viewer',
  'tenant_contractor',
  'tenant_admin',
  'docs_reader',
  'todo_user',
  'data_pipeline_user',
  'customer_signal_user',
]

const { n, t, te } = useI18n()
const { activeTenant, canUseActiveTenantIam, hasAccess, loadIamAccess } = useIamAccess()

const step = ref<CreateStep>(1)
const email = ref('')
const displayName = ref('')
const selectedRoleCodes = ref<string[]>(['tenant_user'])
const selectedGroupPublicIds = ref<string[]>([])
const groupSearch = ref('')
const groups = ref<IamGroupBody[]>([])
const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const created = ref<TenantAdminUserCreateBody | null>(null)

const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const canContinueDetails = computed(() => email.value.trim().includes('@'))
const canCreate = computed(() => (
  canUseActiveTenantIam.value
  && canContinueDetails.value
  && selectedRoleCodes.value.length > 0
  && !saving.value
))
const filteredGroups = computed(() => {
  const needle = groupSearch.value.trim().toLowerCase()
  if (!needle) {
    return groups.value
  }
  return groups.value.filter((group) => [
    group.name,
    group.displayName,
    group.description,
    group.groupType,
  ].some((value) => value.toLowerCase().includes(needle)))
})

watch(selectedRoleCodes, (roles) => {
  if (roles.length === 0) {
    selectedRoleCodes.value = ['tenant_user']
  }
})

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''

  try {
    await loadIamAccess()
    if (activeTenantSlug.value && hasAccess.value) {
      groups.value = await fetchTenantIamGroups(activeTenantSlug.value)
    }
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

function goNext() {
  if (step.value === 1 && canContinueDetails.value) {
    step.value = 2
  } else if (step.value === 2) {
    step.value = 3
  }
}

function goBack() {
  if (step.value > 1) {
    step.value = (step.value - 1) as CreateStep
  }
}

async function submit() {
  if (!activeTenantSlug.value || !canCreate.value) {
    return
  }

  saving.value = true
  errorMessage.value = ''
  created.value = null

  try {
    created.value = await createTenantUser(activeTenantSlug.value, {
      email: email.value.trim(),
      displayName: displayName.value.trim() || undefined,
      roleCodes: selectedRoleCodes.value,
      groupPublicIds: selectedGroupPublicIds.value,
    })
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

function roleChecked(roleCode: string) {
  return selectedRoleCodes.value.includes(roleCode)
}

function toggleRole(roleCode: string) {
  selectedRoleCodes.value = roleChecked(roleCode)
    ? selectedRoleCodes.value.filter((item) => item !== roleCode)
    : [...selectedRoleCodes.value, roleCode]
}

function groupLabel(group: IamGroupBody) {
  return group.displayName || group.name
}

function groupTypeLabel(value: string) {
  const key = `iamGroups.groupTypes.${value}`
  return te(key) ? t(key) : value
}

function sourceLabel(value: string) {
  const key = `iamGroups.sources.${value}`
  return te(key) ? t(key) : value
}

function selectedGroupLabel(groupPublicId: string) {
  const group = groups.value.find((item) => item.publicId === groupPublicId)
  return group ? groupLabel(group) : groupPublicId
}
</script>

<template>
  <AdminAccessDenied
    v-if="!loading && !hasAccess"
    title="IAM user access denied"
    message="IAM users can be managed by platform_system_superadmin, platform_system_admin, or tenant_admin."
    role-label="platform_system_superadmin / platform_system_admin / tenant_admin"
  />

  <section v-else class="stack iam-page iam-create-wizard">
    <PageHeader
      eyebrow="IAM ユーザー"
      title="ユーザーの作成"
      :description="activeTenant ? `${activeTenant.displayName} / ${activeTenant.slug} に Zitadel user と tenant membership を作成します。` : 'Active tenant を選択してください。'"
    >
      <template #actions>
        <RouterLink class="secondary-button link-button" to="/iam/users">
          <ArrowLeft :size="16" aria-hidden="true" />
          ユーザー一覧
        </RouterLink>
      </template>
    </PageHeader>

    <div class="iam-wizard-layout">
      <aside class="iam-stepper" aria-label="Create IAM user steps">
        <div class="iam-stepper-item" :class="{ active: step === 1, complete: step > 1 }">
          <span>1</span>
          <strong>ユーザーの詳細を指定</strong>
        </div>
        <div class="iam-stepper-item" :class="{ active: step === 2, complete: step > 2 }">
          <span>2</span>
          <strong>許可を設定</strong>
        </div>
        <div class="iam-stepper-item" :class="{ active: step === 3 }">
          <span>3</span>
          <strong>確認して作成</strong>
        </div>
      </aside>

      <form class="stack iam-wizard-main" @submit.prevent="submit">
        <p v-if="errorMessage" class="error-message">
          {{ errorMessage }}
        </p>

        <DataCard v-if="created" title="ユーザーを作成しました">
          <div class="stack">
            <p>
              {{ created.user.displayName || created.user.email }} を {{ activeTenant?.displayName }} に追加しました。
            </p>
            <div v-if="created.generatedPassword" class="iam-secret-box">
              <KeyRound :size="18" aria-hidden="true" />
              <div>
                <strong>初期パスワード</strong>
                <code>{{ created.generatedPassword }}</code>
                <small>この値は再表示されません。</small>
              </div>
            </div>
            <div class="iam-form-actions">
              <RouterLink class="secondary-button link-button" to="/iam/users">
                ユーザー一覧
              </RouterLink>
              <RouterLink class="primary-button link-button" :to="`/iam/users/${created.user.userPublicId}`">
                詳細を表示
              </RouterLink>
            </div>
          </div>
        </DataCard>

        <template v-else>
          <DataCard v-if="step === 1" title="ユーザーの詳細">
            <div class="admin-form">
              <label class="field form-span">
                <span class="field-label">Email</span>
                <input v-model="email" class="field-input" autocomplete="email" type="email" required>
              </label>
              <label class="field form-span">
                <span class="field-label">表示名</span>
                <input v-model="displayName" class="field-input" autocomplete="name" maxlength="200">
              </label>
              <div class="info-callout form-span">
                <UserRound :size="18" aria-hidden="true" />
                <span>Zitadel に human user を作成し、HaoHao の user identity と tenant membership を作成します。</span>
              </div>
            </div>
          </DataCard>

          <DataCard v-else-if="step === 2" title="許可を設定">
            <div class="stack">
              <section class="stack">
                <h3 class="compact-section-title">Tenant roles</h3>
                <div class="iam-role-grid">
                  <label v-for="role in tenantRoleOptions" :key="role" class="iam-choice-card" :class="{ active: roleChecked(role) }">
                    <input type="checkbox" :checked="roleChecked(role)" @change="toggleRole(role)">
                    <span>
                      <strong>{{ role }}</strong>
                      <small>Direct tenant role</small>
                    </span>
                  </label>
                </div>
              </section>

              <section class="stack">
                <div class="section-header">
                  <div>
                    <h3 class="compact-section-title">ユーザーグループ</h3>
                    <p class="form-hint">{{ n(selectedGroupPublicIds.length, 'integer') }} group selected</p>
                  </div>
                  <RouterLink class="secondary-button link-button" to="/iam/groups/new">
                    <Plus :size="16" aria-hidden="true" />
                    グループを作成
                  </RouterLink>
                </div>
                <label class="iam-search-field">
                  <Search :size="17" aria-hidden="true" />
                  <input v-model="groupSearch" placeholder="検索" autocomplete="off">
                </label>
                <div v-if="filteredGroups.length > 0" class="iam-member-picker">
                  <label v-for="group in filteredGroups" :key="group.publicId" class="iam-member-picker-row">
                    <input v-model="selectedGroupPublicIds" type="checkbox" :value="group.publicId">
                    <span>
                      <strong>{{ groupLabel(group) }}</strong>
                      <small>{{ groupTypeLabel(group.groupType) }} / {{ sourceLabel(group.source) }}</small>
                    </span>
                  </label>
                </div>
                <p v-else class="form-hint">
                  {{ loading ? t('common.loading') : '選択できるグループがありません。' }}
                </p>
              </section>
            </div>
          </DataCard>

          <DataCard v-else title="確認して作成">
            <div class="stack">
              <dl class="iam-overview-grid">
                <div>
                  <dt>Email</dt>
                  <dd>{{ email }}</dd>
                </div>
                <div>
                  <dt>表示名</dt>
                  <dd>{{ displayName || email }}</dd>
                </div>
                <div>
                  <dt>Tenant roles</dt>
                  <dd>{{ selectedRoleCodes.join(', ') }}</dd>
                </div>
                <div>
                  <dt>Groups</dt>
                  <dd>{{ n(selectedGroupPublicIds.length, 'integer') }}</dd>
                </div>
              </dl>
              <div class="admin-table iam-table">
                <table>
                  <thead>
                    <tr>
                      <th scope="col">名前</th>
                      <th scope="col">タイプ</th>
                      <th scope="col">次として使用</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="role in selectedRoleCodes" :key="role">
                      <td class="monospace-cell">{{ role }}</td>
                      <td>Tenant role</td>
                      <td>Direct permission</td>
                    </tr>
                    <tr v-for="groupPublicId in selectedGroupPublicIds" :key="groupPublicId">
                      <td>{{ selectedGroupLabel(groupPublicId) }}</td>
                      <td>グループ</td>
                      <td>Permission group</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </DataCard>

          <div class="iam-form-actions">
            <RouterLink class="secondary-button link-button" to="/iam/users">
              {{ t('common.cancel') }}
            </RouterLink>
            <button v-if="step > 1" class="secondary-button" type="button" @click="goBack">
              <ChevronLeft :size="16" aria-hidden="true" />
              前へ
            </button>
            <button v-if="step < 3" class="primary-button" :disabled="step === 1 && !canContinueDetails" type="button" @click="goNext">
              次へ
              <ChevronRight :size="16" aria-hidden="true" />
            </button>
            <button v-else class="primary-button" :disabled="!canCreate" type="submit">
              <Check :size="16" aria-hidden="true" />
              {{ saving ? t('common.saving') : 'ユーザーの作成' }}
            </button>
          </div>
        </template>
      </form>
    </div>
  </section>
</template>
