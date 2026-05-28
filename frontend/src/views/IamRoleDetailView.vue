<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Archive, ArrowLeft, RefreshCw, Shield, X } from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import { archiveTenantIamRoleItem, fetchTenantIamRoleDetail } from '../api/iam'
import type { IamRoleDetailBody } from '../api/generated/types.gen'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'

type DetailTab = 'permissions' | 'groups'

const route = useRoute()
const router = useRouter()
const { d, n, t, te } = useI18n()
const { activeTenant, hasAccess, loadIamAccess } = useIamAccess()

const detail = ref<IamRoleDetailBody | null>(null)
const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const showArchiveConfirm = ref(false)

const rolePublicId = computed(() => String(route.params.rolePublicId ?? ''))
const activeTenantSlug = computed(() => activeTenant.value?.slug ?? '')
const policies = computed(() => detail.value?.policies ?? [])
const assignments = computed(() => detail.value?.assignments ?? [])
const activeAssignments = computed(() => assignments.value.filter((item) => item.status === 'active'))
const activeTab = computed<DetailTab>(() => {
  const requested = String(route.query.tab ?? 'permissions')
  return requested === 'groups' ? 'groups' : 'permissions'
})
const tabs = computed(() => [
  { key: 'permissions' as const, label: '許可', count: policies.value.length },
  { key: 'groups' as const, label: 'グループ', count: activeAssignments.value.length },
])

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''

  try {
    await loadIamAccess()
    if (!activeTenantSlug.value || !hasAccess.value || !rolePublicId.value) {
      detail.value = null
      return
    }
    detail.value = await fetchTenantIamRoleDetail(activeTenantSlug.value, rolePublicId.value)
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function archiveRole() {
  if (!activeTenantSlug.value || !rolePublicId.value || saving.value) {
    return
  }

  saving.value = true
  errorMessage.value = ''
  try {
    await archiveTenantIamRoleItem(activeTenantSlug.value, rolePublicId.value)
    await router.push('/iam/roles')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    saving.value = false
  }
}

function tabRoute(tab: DetailTab) {
  return {
    name: 'iam-role-detail',
    params: { rolePublicId: rolePublicId.value },
    query: tab === 'permissions' ? {} : { tab },
  }
}

function policyTarget(policy: NonNullable<IamRoleDetailBody['policies']>[number]) {
  if (policy.kind === 'tenant_role') {
    return activeTenant.value ? `${activeTenant.value.displayName} / ${activeTenant.value.slug}` : 'Tenant'
  }
  if (policy.scopeType === 'data_scope') {
    return 'Tenant data scope'
  }
  return policy.resourcePublicId || policy.scopeType
}

function statusLabel(value: string) {
  const key = `iamGroups.statuses.${value}`
  return te(key) ? t(key) : value
}

function scopeTypeLabel(value: string) {
  const key = `iamGroups.scopeTypes.${value}`
  return te(key) ? t(key) : value
}

function openArchiveConfirm() {
  showArchiveConfirm.value = true
}

function closeArchiveConfirm() {
  if (!saving.value) {
    showArchiveConfirm.value = false
  }
}

function formatDate(value?: string) {
  return value ? d(new Date(value), 'short') : t('common.none')
}
</script>

<template>
  <AdminAccessDenied
    v-if="!loading && !hasAccess"
    title="IAM role にアクセスできません"
    message="IAM role を管理するには platform_system_superadmin / platform_system_admin / tenant_admin が必要です。"
    role-label="platform_system_superadmin / platform_system_admin / tenant_admin"
  />

  <section v-else class="stack iam-page">
    <PageHeader
      eyebrow="IAM role"
      :title="detail?.name || 'IAM role'"
      :description="detail?.description || 'IAM group に割り当てる permission bundle です。'"
    >
      <template #actions>
        <RouterLink class="secondary-button link-button" to="/iam/roles">
          <ArrowLeft :size="16" aria-hidden="true" />
          ロール一覧
        </RouterLink>
        <button class="secondary-button" :disabled="loading" type="button" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('common.refreshing') : t('common.refresh') }}
        </button>
        <button class="danger-button" :disabled="saving || !detail" type="button" @click="openArchiveConfirm">
          <Archive :size="16" aria-hidden="true" />
          削除
        </button>
      </template>
    </PageHeader>

    <p v-if="errorMessage" class="error-message">{{ errorMessage }}</p>

    <template v-if="detail">
      <dl class="iam-overview-grid iam-role-overview">
        <div>
          <dt>割当グループ</dt>
          <dd><strong>{{ n(activeAssignments.length, 'integer') }}</strong><span>active な IAM group</span></dd>
        </div>
        <div>
          <dt>許可</dt>
          <dd><strong>{{ n(policies.length, 'integer') }}</strong><span>このロールが付与する permission</span></dd>
        </div>
        <div>
          <dt>状態</dt>
          <dd><StatusBadge :tone="detail.status === 'active' ? 'success' : 'warning'">{{ statusLabel(detail.status) }}</StatusBadge></dd>
        </div>
        <div>
          <dt>Trusted entity</dt>
          <dd><strong>{{ detail.trustedEntityType }}</strong><span>割当先の種類</span></dd>
        </div>
      </dl>

      <DataCard title="識別情報">
        <dl class="iam-summary-grid">
          <div><dt>ARN</dt><dd class="monospace-cell">haohao:iam:role/{{ detail.publicId }}</dd></div>
          <div><dt>信頼されたエンティティ</dt><dd>{{ detail.trustedEntityType }}</dd></div>
          <div><dt>状態</dt><dd><StatusBadge :tone="detail.status === 'active' ? 'success' : 'warning'">{{ statusLabel(detail.status) }}</StatusBadge></dd></div>
          <div><dt>作成日時</dt><dd>{{ formatDate(detail.createdAt) }}</dd></div>
          <div><dt>更新日時</dt><dd>{{ formatDate(detail.updatedAt) }}</dd></div>
        </dl>
      </DataCard>

      <div class="iam-tabs" role="tablist" aria-label="IAM role detail tabs">
        <RouterLink
          v-for="tab in tabs"
          :key="tab.key"
          class="iam-tab"
          :class="{ active: activeTab === tab.key }"
          :to="tabRoute(tab.key)"
        >
          {{ tab.label }} ({{ n(tab.count, 'integer') }})
        </RouterLink>
      </div>

      <DataCard v-if="activeTab === 'permissions'" :title="`許可ポリシー (${n(policies.length, 'integer')})`">
        <div v-if="policies.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">権限</th>
                <th scope="col">種類</th>
                <th scope="col">スコープ</th>
                <th scope="col">対象</th>
                <th scope="col">条件</th>
                <th scope="col">作成日時</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="policy in policies" :key="`${policy.kind}:${policy.scopeType}:${policy.roleCode}:${policy.resourcePublicId || 'tenant'}`">
                <td>
                  <strong>{{ policy.roleCode }}</strong>
                  <span class="cell-subtle">{{ policy.kind }}</span>
                </td>
                <td class="monospace-cell">{{ policy.kind }}</td>
                <td>{{ scopeTypeLabel(policy.scopeType) }}</td>
                <td>{{ policyTarget(policy) }}</td>
                <td class="monospace-cell">{{ policy.conditions ? Object.keys(policy.conditions).join(', ') : '-' }}</td>
                <td>{{ formatDate(policy.createdAt) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else title="許可がありません" message="このロールには permission item がありません。" />
      </DataCard>

      <DataCard v-else :title="`信頼されたグループ (${n(assignments.length, 'integer')})`">
        <div v-if="assignments.length > 0" class="admin-table iam-table">
          <table>
            <thead>
              <tr>
                <th scope="col">グループ名</th>
                <th scope="col">状態</th>
                <th scope="col">作成日時</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="assignment in assignments" :key="assignment.groupPublicId">
                <td>
                  <RouterLink class="text-link iam-group-name-link" :to="`/iam/groups/${assignment.groupPublicId}`">
                    <Shield :size="16" aria-hidden="true" />
                    <strong>{{ assignment.groupDisplayName || assignment.groupName }}</strong>
                  </RouterLink>
                  <span class="cell-subtle">{{ assignment.groupName }}</span>
                </td>
                <td><StatusBadge :tone="assignment.status === 'active' ? 'success' : 'warning'">{{ statusLabel(assignment.status) }}</StatusBadge></td>
                <td>{{ formatDate(assignment.createdAt) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <EmptyState v-else title="グループがありません" message="このロールは IAM group に割り当てられていません。" />
      </DataCard>
    </template>

    <EmptyState v-else :title="loading ? t('common.loading') : 'ロールが見つかりません'" message="指定された IAM role は存在しないか、現在のテナントから参照できません。" />

    <div v-if="showArchiveConfirm && detail" class="iam-confirm-overlay" role="presentation">
      <section class="iam-confirm-panel" role="dialog" aria-modal="true" aria-labelledby="archive-role-title">
        <div class="iam-confirm-header">
          <div>
            <p class="eyebrow">Danger zone</p>
            <h2 id="archive-role-title">ロールを削除</h2>
          </div>
          <button class="icon-button" :disabled="saving" type="button" aria-label="閉じる" @click="closeArchiveConfirm">
            <X :size="16" aria-hidden="true" />
          </button>
        </div>
        <p>
          <strong>{{ detail.name }}</strong> を削除します。ロールが作成した group permission も削除されます。
        </p>
        <dl class="iam-confirm-impact">
          <div><dt>影響するグループ</dt><dd>{{ n(activeAssignments.length, 'integer') }}</dd></div>
          <div><dt>削除される許可</dt><dd>{{ n(policies.length, 'integer') }}</dd></div>
        </dl>
        <div class="iam-form-actions">
          <button class="secondary-button" :disabled="saving" type="button" @click="closeArchiveConfirm">
            {{ t('common.cancel') }}
          </button>
          <button class="danger-button" :disabled="saving" type="button" @click="archiveRole">
            <Archive :size="16" aria-hidden="true" />
            {{ saving ? t('common.saving') : '削除する' }}
          </button>
        </div>
      </section>
    </div>
  </section>
</template>
