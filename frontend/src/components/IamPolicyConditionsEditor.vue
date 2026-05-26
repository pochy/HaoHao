<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'

import type { IamPolicyConditions } from '../api/generated/types.gen'

const props = defineProps<{
  modelValue?: IamPolicyConditions
}>()

const emit = defineEmits<{
  'update:modelValue': [value: IamPolicyConditions | undefined]
}>()

const expiresAt = ref('')
const requiresStepUp = ref(false)
const allowedClientIpCidrs = ref('')
const resourceClassifications = ref('')
const resourceTags = ref('')
const allowedTriggerKinds = ref<string[]>([])
const jsonMode = ref(false)
const jsonDraft = ref('')
const jsonError = ref('')
let syncing = false

const triggerKindOptions = ['manual', 'scheduled']
const hasConditions = computed(() => Boolean(
  expiresAt.value
  || requiresStepUp.value
  || allowedClientIpCidrs.value.trim()
  || resourceClassifications.value.trim()
  || resourceTags.value.trim()
  || allowedTriggerKinds.value.length > 0,
))

watch(() => props.modelValue, (value) => {
  if (syncing) return
  setFormValue(value)
}, { immediate: true, deep: true })

watch([
  expiresAt,
  requiresStepUp,
  allowedClientIpCidrs,
  resourceClassifications,
  resourceTags,
  allowedTriggerKinds,
], () => {
  if (syncing || jsonMode.value) return
  emitStructured()
}, { deep: true })

function lines(value: string) {
  return Array.from(new Set(value
    .split(/\r?\n|,/)
    .map((item) => item.trim())
    .filter(Boolean)))
}

function structuredValue(): IamPolicyConditions | undefined {
  const value: IamPolicyConditions = {}
  if (expiresAt.value) value.expiresAt = new Date(expiresAt.value).toISOString()
  if (requiresStepUp.value) value.requiresStepUp = true
  const cidrs = lines(allowedClientIpCidrs.value)
  if (cidrs.length > 0) value.allowedClientIpCidrs = cidrs
  const classifications = lines(resourceClassifications.value)
  if (classifications.length > 0) value.resourceClassifications = classifications
  const tags = lines(resourceTags.value)
  if (tags.length > 0) value.resourceTags = tags
  if (allowedTriggerKinds.value.length > 0) value.allowedTriggerKinds = [...allowedTriggerKinds.value]
  return Object.keys(value).length > 0 ? value : undefined
}

function emitStructured() {
  emitModelValue(structuredValue())
}

function applyJson() {
  jsonError.value = ''
  try {
    const parsed = JSON.parse(jsonDraft.value || '{}') as IamPolicyConditions
    emitModelValue(Object.keys(parsed).length > 0 ? parsed : undefined)
    jsonMode.value = false
  } catch (error) {
    jsonError.value = error instanceof Error ? error.message : 'Invalid JSON'
  }
}

function clearConditions() {
  setFormValue(undefined)
  emitModelValue(undefined)
}

function setFormValue(value: IamPolicyConditions | undefined) {
  syncing = true
  expiresAt.value = value?.expiresAt ? value.expiresAt.slice(0, 16) : ''
  requiresStepUp.value = Boolean(value?.requiresStepUp)
  allowedClientIpCidrs.value = (value?.allowedClientIpCidrs ?? []).join('\n')
  resourceClassifications.value = (value?.resourceClassifications ?? []).join('\n')
  resourceTags.value = (value?.resourceTags ?? []).join('\n')
  allowedTriggerKinds.value = [...(value?.allowedTriggerKinds ?? [])]
  jsonDraft.value = JSON.stringify(value ?? {}, null, 2)
  void nextTick(() => {
    syncing = false
  })
}

function emitModelValue(value: IamPolicyConditions | undefined) {
  const normalized = normalizeConditions(value)
  jsonDraft.value = JSON.stringify(normalized ?? {}, null, 2)
  if (sameConditions(normalized, props.modelValue)) return
  emit('update:modelValue', normalized)
}

function normalizeConditions(value: IamPolicyConditions | undefined): IamPolicyConditions | undefined {
  if (!value) return undefined
  const normalized: IamPolicyConditions = {}
  if (value.expiresAt) normalized.expiresAt = value.expiresAt
  if (value.requiresStepUp) normalized.requiresStepUp = true
  if (value.allowedClientIpCidrs?.length) normalized.allowedClientIpCidrs = [...value.allowedClientIpCidrs]
  if (value.resourceClassifications?.length) normalized.resourceClassifications = [...value.resourceClassifications]
  if (value.resourceTags?.length) normalized.resourceTags = [...value.resourceTags]
  if (value.allowedTriggerKinds?.length) normalized.allowedTriggerKinds = [...value.allowedTriggerKinds]
  return Object.keys(normalized).length > 0 ? normalized : undefined
}

function sameConditions(left: IamPolicyConditions | undefined, right: IamPolicyConditions | undefined) {
  return JSON.stringify(normalizeConditions(left) ?? {}) === JSON.stringify(normalizeConditions(right) ?? {})
}
</script>

<template>
  <section class="stack">
    <div class="section-header compact-section-header">
      <div>
        <span class="status-pill">Conditions</span>
        <h3>条件</h3>
      </div>
      <div class="action-row">
        <button class="secondary-button compact-button" type="button" @click="jsonMode = !jsonMode">
          {{ jsonMode ? 'フォーム' : 'JSON' }}
        </button>
        <button class="secondary-button compact-button" type="button" :disabled="!hasConditions" @click="clearConditions">
          クリア
        </button>
      </div>
    </div>

    <template v-if="!jsonMode">
      <div class="admin-form">
        <label class="field">
          <span class="field-label">Expires at</span>
          <input v-model="expiresAt" class="field-input" type="datetime-local">
        </label>
        <label class="checkbox-field">
          <input v-model="requiresStepUp" type="checkbox">
          <span>Step-up を要求</span>
        </label>
        <label class="field form-span">
          <span class="field-label">Allowed client IP CIDRs</span>
          <textarea v-model="allowedClientIpCidrs" class="field-input textarea-input" rows="3" placeholder="203.0.113.0/24" />
        </label>
        <label class="field">
          <span class="field-label">Resource classifications</span>
          <textarea v-model="resourceClassifications" class="field-input textarea-input" rows="3" placeholder="internal&#10;public" />
        </label>
        <label class="field">
          <span class="field-label">Resource tags</span>
          <textarea v-model="resourceTags" class="field-input textarea-input" rows="3" placeholder="project:alpha" />
        </label>
        <fieldset class="field form-span">
          <legend class="field-label">Allowed trigger kinds</legend>
          <label v-for="kind in triggerKindOptions" :key="kind" class="checkbox-field">
            <input v-model="allowedTriggerKinds" type="checkbox" :value="kind">
            <span>{{ kind }}</span>
          </label>
        </fieldset>
      </div>
    </template>

    <template v-else>
      <label class="field">
        <span class="field-label">Conditions JSON</span>
        <textarea v-model="jsonDraft" class="field-input textarea-input monospace-cell" rows="10" />
      </label>
      <p v-if="jsonError" class="error-message">{{ jsonError }}</p>
      <div class="action-row">
        <button class="primary-button" type="button" @click="applyJson">JSON を適用</button>
      </div>
    </template>
  </section>
</template>
