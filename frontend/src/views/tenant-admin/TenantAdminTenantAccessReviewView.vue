<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'

import { toApiErrorMessage } from '../../api/client'
import type {
  AccessReviewAttestationBody,
  AccessReviewDecisionWriteBodyWritable,
  AccessReviewRemediationBody,
  AccessReviewReportBody,
  AccessReviewReportItemBody,
  IamGroupBody,
} from '../../api/generated/types.gen'
import { fetchTenantIamGroups } from '../../api/iam'
import {
  applyTenantAccessReviewRemediationAction,
  createTenantAccessReviewAttestation,
  fetchTenantAccessReviewAttestations,
  fetchTenantAccessReviewRemediation,
  fetchTenantAccessReviewReport,
  saveTenantAccessReviewDecision,
  type AccessReviewFocus,
  type TenantAccessReviewFilters,
} from '../../api/tenant-admin'
import { useTenantAdminDetailContext } from '../../tenant-admin/detail-context'

type DecisionStatus = NonNullable<AccessReviewReportItemBody['decisionStatus']>

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { formatDate, tenant } = useTenantAdminDetailContext()

const focus = ref<AccessReviewFocus>(routeFocus())
const includeSystem = ref(false)
const staleDays = ref(90)
const limit = ref(200)
const report = ref<AccessReviewReportBody | null>(null)
const attestations = ref<AccessReviewAttestationBody[]>([])
const selectedFingerprint = ref(routeFingerprint())
const decisionStatus = ref<DecisionStatus>('approved')
const decisionNote = ref('')
const nextReviewDate = ref('')
const attestationNote = ref('')
const remediation = ref<AccessReviewRemediationBody | null>(null)
const iamGroups = ref<IamGroupBody[]>([])
const targetGroupPublicId = ref('')
const loading = ref(false)
const savingDecision = ref(false)
const submittingAttestation = ref(false)
const loadingRemediation = ref(false)
const applyingRemediation = ref(false)
const errorMessage = ref('')
const message = ref('')

const reviewItems = computed(() => report.value?.items ?? [])
const summary = computed(() => report.value?.summary ?? null)
const selectedItem = computed(() => (
  reviewItems.value.find((item) => item.fingerprint === selectedFingerprint.value) ?? reviewItems.value[0] ?? null
))

const filters = computed<TenantAccessReviewFilters>(() => ({
  focus: focus.value,
  includeSystem: includeSystem.value,
  staleDays: staleDays.value,
  limit: limit.value,
}))

const decisionOptions: DecisionStatus[] = [
  'approved',
  'remediation_required',
  'remediated',
  'dismissed',
]

watch(selectedItem, (item) => {
  decisionStatus.value = item?.decisionStatus ?? 'approved'
  decisionNote.value = item?.decisionNote ?? ''
  nextReviewDate.value = dateInputValue(item?.nextReviewAt)
  targetGroupPublicId.value = ''
  void loadRemediation()
}, { immediate: true })

watch(tenant, () => {
  void loadAll()
})

watch(() => route.fullPath, () => {
  const nextFocus = routeFocus()
  const nextFingerprint = routeFingerprint()
  if (focus.value !== nextFocus) {
    focus.value = nextFocus
    void loadAll()
  }
  if (nextFingerprint && selectedFingerprint.value !== nextFingerprint) {
    selectedFingerprint.value = nextFingerprint
  }
})

onMounted(() => {
  void loadAll()
})

async function loadAll() {
  const slug = tenant.value?.slug
  if (!slug) {
    return
  }
  loading.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const [loadedReport, loadedAttestations] = await Promise.all([
      fetchTenantAccessReviewReport(slug, filters.value),
      fetchTenantAccessReviewAttestations(slug, 10),
    ])
    report.value = loadedReport
    attestations.value = loadedAttestations
    if (!reviewItems.value.some((item) => item.fingerprint === selectedFingerprint.value)) {
      selectedFingerprint.value = reviewItems.value[0]?.fingerprint ?? ''
    }
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function loadRemediation() {
  const slug = tenant.value?.slug
  const item = selectedItem.value
  remediation.value = null
  if (!slug || !item) {
    return
  }
  loadingRemediation.value = true
  try {
    const loaded = await fetchTenantAccessReviewRemediation(slug, item.fingerprint, filters.value)
    remediation.value = loaded
    if (item.reviewKind === 'overbroad_grant' && iamGroups.value.length === 0) {
      iamGroups.value = await fetchTenantIamGroups(slug)
    }
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loadingRemediation.value = false
  }
}

async function applyRemediation(action: NonNullable<AccessReviewRemediationBody['action']>) {
  const slug = tenant.value?.slug
  const item = selectedItem.value
  if (!slug || !item) {
    return
  }
  applyingRemediation.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const result = await applyTenantAccessReviewRemediationAction(slug, item.fingerprint, filters.value, {
      action,
      targetGroupPublicId: targetGroupPublicId.value || undefined,
      decisionNote: decisionNote.value.trim() || undefined,
    })
    remediation.value = result
    await loadAll()
    selectedFingerprint.value = item.fingerprint
    message.value = t('tenantAdmin.messages.accessReviewRemediationApplied')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    applyingRemediation.value = false
  }
}

async function saveDecision() {
  const slug = tenant.value?.slug
  const item = selectedItem.value
  if (!slug || !item) {
    return
  }
  savingDecision.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    const body: AccessReviewDecisionWriteBodyWritable = {
      decisionStatus: decisionStatus.value,
      decisionNote: decisionNote.value.trim() || undefined,
      nextReviewAt: nextReviewDate.value ? `${nextReviewDate.value}T00:00:00Z` : undefined,
    }
    await saveTenantAccessReviewDecision(slug, item.fingerprint, filters.value, body)
    await loadAll()
    selectedFingerprint.value = item.fingerprint
    message.value = t('tenantAdmin.messages.accessReviewDecisionSaved')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    savingDecision.value = false
  }
}

async function submitAttestation() {
  const slug = tenant.value?.slug
  if (!slug) {
    return
  }
  submittingAttestation.value = true
  errorMessage.value = ''
  message.value = ''
  try {
    await createTenantAccessReviewAttestation(slug, {
      ...filters.value,
      note: attestationNote.value.trim() || undefined,
    })
    attestationNote.value = ''
    await loadAll()
    message.value = t('tenantAdmin.messages.accessReviewAttestationSubmitted')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    submittingAttestation.value = false
  }
}

function dateInputValue(value?: string) {
  return value ? value.slice(0, 10) : ''
}

function routeFocus(): AccessReviewFocus {
  const raw = String(route.query.focus ?? 'all')
  if (
    raw === 'sensitive_permissions'
    || raw === 'unused_groups'
    || raw === 'boundary_violations'
    || raw === 'condition_missing'
    || raw === 'overbroad_grants'
    || raw === 'break_glass_usage'
  ) {
    return raw
  }
  return 'all'
}

function routeFingerprint() {
  return String(route.params.fingerprint ?? route.query.fingerprint ?? '')
}

function selectItem(item: AccessReviewReportItemBody) {
  selectedFingerprint.value = item.fingerprint
  void router.replace({
    name: 'iam-access-review-detail',
    params: { fingerprint: item.fingerprint },
    query: { focus: focus.value },
  })
}

function itemContext(item: AccessReviewReportItemBody) {
  return [
    item.permissionKind,
    item.resourceType,
    item.roleCode,
    item.action,
  ].filter(Boolean).join(' / ') || item.reviewKind
}

function decisionLabel(status?: string) {
  return status ? t(`tenantAdmin.accessReview.decisions.${status}`) : t('tenantAdmin.accessReview.decisions.pending')
}

function priorityClass(priority: string) {
  return priority === 'high' ? 'danger' : 'warning'
}

function remediationMessage(value?: string) {
  return value ? t(`tenantAdmin.accessReview.remediationMessages.${value}`) : ''
}

function remediationStatusLabel(value?: string) {
  return value ? t(`tenantAdmin.accessReview.remediationStatus.${value}`) : ''
}
</script>

<template>
  <section class="panel stack">
    <div class="section-header">
      <div>
        <span class="status-pill">{{ t('tenantAdmin.sections.accessReview') }}</span>
        <h2>{{ t('tenantAdmin.headings.accessReviewQueue') }}</h2>
      </div>
      <button class="secondary-button compact-button" type="button" :disabled="loading" @click="loadAll">
        {{ t('tenantAdmin.actions.reload') }}
      </button>
    </div>

    <form class="access-review-filter-bar" @submit.prevent="loadAll">
      <label class="field">
        <span class="field-label">{{ t('tenantAdmin.fields.focus') }}</span>
        <select v-model="focus" class="field-input">
          <option value="all">{{ t('tenantAdmin.accessReview.focus.all') }}</option>
          <option value="sensitive_permissions">{{ t('tenantAdmin.accessReview.focus.sensitive_permissions') }}</option>
          <option value="unused_groups">{{ t('tenantAdmin.accessReview.focus.unused_groups') }}</option>
          <option value="boundary_violations">{{ t('tenantAdmin.accessReview.focus.boundary_violations') }}</option>
          <option value="condition_missing">{{ t('tenantAdmin.accessReview.focus.condition_missing') }}</option>
          <option value="overbroad_grants">{{ t('tenantAdmin.accessReview.focus.overbroad_grants') }}</option>
          <option value="break_glass_usage">{{ t('tenantAdmin.accessReview.focus.break_glass_usage') }}</option>
        </select>
      </label>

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

      <button class="primary-button" type="submit" :disabled="loading">
        {{ loading ? t('common.loading') : t('tenantAdmin.actions.applyFilters') }}
      </button>
    </form>

    <p v-if="errorMessage" class="error-message">{{ errorMessage }}</p>
    <p v-if="message" class="notice-message">{{ message }}</p>

    <dl v-if="summary" class="metadata-grid access-review-summary">
      <div>
        <dt>{{ t('tenantAdmin.metrics.totalRecords') }}</dt>
        <dd>{{ summary.total }}</dd>
      </div>
      <div>
        <dt>{{ t('tenantAdmin.fields.highPriority') }}</dt>
        <dd>{{ summary.highPriorityCount }}</dd>
      </div>
      <div>
        <dt>{{ t('tenantAdmin.fields.reviewed') }}</dt>
        <dd>{{ summary.reviewedItemCount }}</dd>
      </div>
      <div>
        <dt>{{ t('tenantAdmin.fields.pending') }}</dt>
        <dd>{{ summary.pendingItemCount }}</dd>
      </div>
      <div>
        <dt>{{ t('tenantAdmin.accessReview.focus.boundary_violations') }}</dt>
        <dd>{{ summary.boundaryViolationItemCount ?? 0 }}</dd>
      </div>
      <div>
        <dt>{{ t('tenantAdmin.accessReview.focus.condition_missing') }}</dt>
        <dd>{{ summary.conditionMissingItemCount ?? 0 }}</dd>
      </div>
      <div>
        <dt>{{ t('tenantAdmin.accessReview.focus.overbroad_grants') }}</dt>
        <dd>{{ summary.overbroadGrantItemCount ?? 0 }}</dd>
      </div>
      <div>
        <dt>{{ t('tenantAdmin.accessReview.focus.break_glass_usage') }}</dt>
        <dd>{{ summary.breakGlassUsageItemCount ?? 0 }}</dd>
      </div>
    </dl>
  </section>

  <section class="access-review-layout">
    <div class="panel stack">
      <div class="section-header">
        <div>
          <span class="status-pill">{{ t('tenantAdmin.labels.governance') }}</span>
          <h2>{{ t('tenantAdmin.headings.reviewItems') }}</h2>
        </div>
      </div>

      <div v-if="reviewItems.length > 0" class="admin-table">
        <table>
          <thead>
            <tr>
              <th scope="col">{{ t('tenantAdmin.fields.priority') }}</th>
              <th scope="col">{{ t('tenantAdmin.fields.finding') }}</th>
              <th scope="col">{{ t('tenantAdmin.fields.subject') }}</th>
              <th scope="col">{{ t('tenantAdmin.fields.decision') }}</th>
              <th scope="col">{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in reviewItems"
              :key="item.fingerprint"
              class="access-review-row"
              :class="{ active: selectedItem?.fingerprint === item.fingerprint }"
              @click="selectItem(item)"
            >
              <td>
                <span :class="['status-pill', priorityClass(item.priority)]">{{ item.priority }}</span>
              </td>
              <td>
                {{ item.finding }}
                <span class="cell-subtle">{{ itemContext(item) }}</span>
              </td>
              <td>
                {{ item.subjectName }}
                <span class="cell-subtle">{{ item.subjectType }} / {{ item.subjectPublicId }}</span>
              </td>
              <td>
                {{ decisionLabel(item.decisionStatus) }}
                <span v-if="item.decidedAt" class="cell-subtle">{{ formatDate(item.decidedAt) }}</span>
              </td>
              <td>
                <RouterLink
                  class="secondary-button link-button compact-button"
                  :to="{ name: 'iam-access-review-detail', params: { fingerprint: item.fingerprint }, query: { focus } }"
                  @click.stop
                >
                  {{ t('tenantAdmin.actions.openDetail') }}
                </RouterLink>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-else class="empty-state">
        <p>{{ loading ? t('common.loading') : t('tenantAdmin.empty.accessReviewItems') }}</p>
      </div>
    </div>

    <aside class="panel stack">
      <template v-if="selectedItem">
        <div class="section-header">
          <div>
            <span :class="['status-pill', priorityClass(selectedItem.priority)]">{{ selectedItem.priority }}</span>
            <h2>{{ selectedItem.finding }}</h2>
          </div>
        </div>

        <dl class="metadata-grid">
          <div>
            <dt>{{ t('tenantAdmin.fields.kind') }}</dt>
            <dd>{{ t(`tenantAdmin.accessReview.reviewKind.${selectedItem.reviewKind}`) }}</dd>
          </div>
          <div>
            <dt>{{ t('tenantAdmin.fields.subject') }}</dt>
            <dd>{{ selectedItem.subjectName }}</dd>
          </div>
          <div>
            <dt>{{ t('tenantAdmin.fields.resource') }}</dt>
            <dd>{{ selectedItem.resourceName || selectedItem.groupName || selectedItem.resourcePublicId || '-' }}</dd>
          </div>
          <div>
            <dt>{{ t('tenantAdmin.fields.currentDecision') }}</dt>
            <dd>{{ decisionLabel(selectedItem.decisionStatus) }}</dd>
          </div>
        </dl>

        <div>
          <strong>{{ t('tenantAdmin.fields.recommendation') }}</strong>
          <p class="form-hint">{{ selectedItem.recommendation }}</p>
        </div>

        <div v-if="(selectedItem.reasons ?? []).length > 0">
          <strong>{{ t('tenantAdmin.fields.reason') }}</strong>
          <ul class="access-review-reason-list">
            <li v-for="reason in selectedItem.reasons ?? []" :key="reason">{{ reason }}</li>
          </ul>
        </div>

        <dl class="metadata-grid">
          <div v-if="selectedItem.catalogAction">
            <dt>Catalog</dt>
            <dd class="monospace-cell">{{ selectedItem.catalogAction }}</dd>
          </div>
          <div v-if="(selectedItem.requiredConditions ?? []).length > 0">
            <dt>Required conditions</dt>
            <dd class="monospace-cell">{{ (selectedItem.requiredConditions ?? []).join(', ') }}</dd>
          </div>
          <div v-if="selectedItem.sensitivity">
            <dt>Sensitivity</dt>
            <dd class="monospace-cell">{{ selectedItem.sensitivity }}</dd>
          </div>
        </dl>

        <div class="access-review-remediation stack">
          <div class="section-header compact-section-header">
            <div>
              <span class="status-pill">{{ t('tenantAdmin.labels.remediation') }}</span>
              <h3>{{ t('tenantAdmin.headings.accessReviewRemediation') }}</h3>
            </div>
            <span v-if="remediation" class="status-pill">{{ remediationStatusLabel(remediation.status) }}</span>
          </div>

          <p v-if="loadingRemediation" class="form-hint">{{ t('common.loading') }}</p>
          <template v-else-if="remediation">
            <p class="form-hint">{{ remediationMessage(remediation.message) }}</p>

            <label v-if="selectedItem.reviewKind === 'overbroad_grant' && remediation.action === 'create_group_binding'" class="field">
              <span class="field-label">{{ t('tenantAdmin.fields.targetGroup') }}</span>
              <select v-model="targetGroupPublicId" class="field-input">
                <option value="">{{ t('tenantAdmin.placeholders.selectGroup') }}</option>
                <option v-for="group in iamGroups" :key="group.publicId" :value="group.publicId">
                  {{ group.displayName || group.name }}
                </option>
              </select>
            </label>

            <dl v-if="remediation.preparedBoundary" class="metadata-grid">
              <div>
                <dt>{{ t('tenantAdmin.fields.principal') }}</dt>
                <dd class="monospace-cell">{{ remediation.preparedBoundary.principalType }} / {{ remediation.preparedBoundary.principalPublicId }}</dd>
              </div>
              <div>
                <dt>{{ t('tenantAdmin.fields.scope') }}</dt>
                <dd class="monospace-cell">{{ remediation.preparedBoundary.scopeType }} / {{ remediation.preparedBoundary.resourcePublicId || '-' }}</dd>
              </div>
              <div>
                <dt>{{ t('tenantAdmin.fields.allowedActions') }}</dt>
                <dd class="monospace-cell">{{ (remediation.preparedBoundary.allowedActions ?? []).join(', ') }}</dd>
              </div>
            </dl>

            <ul v-if="(remediation.safetyNotes ?? []).length > 0" class="access-review-reason-list">
              <li v-for="note in remediation.safetyNotes ?? []" :key="note">{{ remediationMessage(note) }}</li>
            </ul>

            <div class="action-row">
              <button
                v-if="remediation.action === 'add_required_condition' && remediation.status === 'available'"
                class="primary-button"
                type="button"
                :disabled="applyingRemediation"
                @click="applyRemediation('add_required_condition')"
              >
                {{ applyingRemediation ? t('common.saving') : t('tenantAdmin.actions.addRequiredCondition') }}
              </button>
              <button
                v-if="remediation.action === 'create_group_binding' && (remediation.status === 'available' || remediation.status === 'requires_input')"
                class="primary-button"
                type="button"
                :disabled="applyingRemediation || !targetGroupPublicId"
                @click="applyRemediation('create_group_binding')"
              >
                {{ applyingRemediation ? t('common.saving') : t('tenantAdmin.actions.createGroupBinding') }}
              </button>
              <button
                v-if="remediation.action === 'archive_group' && remediation.status === 'available'"
                class="danger-button"
                type="button"
                :disabled="applyingRemediation"
                @click="applyRemediation('archive_group')"
              >
                {{ applyingRemediation ? t('common.saving') : t('tenantAdmin.actions.archiveGroup') }}
              </button>
              <button
                v-if="selectedItem.reviewKind === 'break_glass_usage'"
                class="secondary-button"
                type="button"
                :disabled="applyingRemediation"
                @click="applyRemediation('mark_remediated')"
              >
                {{ applyingRemediation ? t('common.saving') : t('tenantAdmin.actions.markRemediated') }}
              </button>
            </div>
          </template>
        </div>

        <form class="stack" @submit.prevent="saveDecision">
          <label class="field">
            <span class="field-label">{{ t('tenantAdmin.fields.decision') }}</span>
            <select v-model="decisionStatus" class="field-input">
              <option v-for="status in decisionOptions" :key="status" :value="status">
                {{ decisionLabel(status) }}
              </option>
            </select>
          </label>

          <label class="field">
            <span class="field-label">{{ t('tenantAdmin.fields.nextReviewAt') }}</span>
            <input v-model="nextReviewDate" class="field-input" type="date">
          </label>

          <label class="field">
            <span class="field-label">{{ t('tenantAdmin.fields.note') }}</span>
            <textarea v-model="decisionNote" class="field-input" rows="4" maxlength="2000" />
          </label>

          <div class="action-row">
            <button class="primary-button" type="submit" :disabled="savingDecision">
              {{ savingDecision ? t('common.saving') : t('tenantAdmin.actions.saveDecision') }}
            </button>
          </div>
        </form>
      </template>

      <div v-else class="empty-state">
        <p>{{ t('tenantAdmin.empty.accessReviewItems') }}</p>
      </div>
    </aside>
  </section>

  <section class="panel stack">
    <div class="section-header">
      <div>
        <span class="status-pill">{{ t('tenantAdmin.labels.attestation') }}</span>
        <h2>{{ t('tenantAdmin.headings.accessReviewAttestation') }}</h2>
      </div>
    </div>

    <form class="stack" @submit.prevent="submitAttestation">
      <label class="field">
        <span class="field-label">{{ t('tenantAdmin.fields.note') }}</span>
        <textarea v-model="attestationNote" class="field-input" rows="3" maxlength="4000" />
      </label>
      <div class="action-row">
        <button class="primary-button" type="submit" :disabled="submittingAttestation || !summary">
          {{ submittingAttestation ? t('common.saving') : t('tenantAdmin.actions.submitAttestation') }}
        </button>
      </div>
    </form>

    <div v-if="attestations.length > 0" class="list-stack">
      <article v-for="item in attestations" :key="item.publicId" class="list-item">
        <div>
          <strong>{{ formatDate(item.submittedAt) }}</strong>
          <span class="cell-subtle">
            {{ item.focus }} / {{ t('tenantAdmin.fields.reviewed') }} {{ item.reviewedCount }} / {{ t('tenantAdmin.fields.pending') }} {{ item.pendingCount }}
          </span>
          <span v-if="item.note" class="cell-subtle">{{ item.note }}</span>
        </div>
      </article>
    </div>

    <div v-else class="empty-state">
      <p>{{ t('tenantAdmin.empty.accessReviewAttestations') }}</p>
    </div>
  </section>
</template>
