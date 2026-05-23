<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import {
  changeAccountPassword,
  fetchAccount,
  startAccountEmailChange,
  updateAccountProfile,
  verifyAccountEmail,
  type AccountBody,
} from '../api/account'
import { toApiErrorMessage } from '../api/client'
import DataCard from '../components/DataCard.vue'
import PageHeader from '../components/PageHeader.vue'
import { useSessionStore } from '../stores/session'
import { colorThemes, getStoredColorTheme, saveColorTheme } from '../theme'

const { t } = useI18n()
const sessionStore = useSessionStore()

const account = ref<AccountBody | null>(null)
const loading = ref(true)
const busy = ref(false)
const message = ref('')
const errorMessage = ref('')

const displayName = ref('')
const currentPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const newEmail = ref('')
const verificationCode = ref('')
const awaitingEmailVerification = ref(false)
const selectedColorTheme = ref(getStoredColorTheme())

const passwordReady = computed(() => (
  currentPassword.value.trim() !== '' &&
  newPassword.value.length >= 8 &&
  newPassword.value === confirmPassword.value
))

onMounted(load)

async function load() {
  loading.value = true
  errorMessage.value = ''
  try {
    account.value = await fetchAccount()
    displayName.value = account.value.user.displayName
    newEmail.value = ''
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

async function saveProfile() {
  busy.value = true
  message.value = ''
  errorMessage.value = ''
  try {
    const data = await updateAccountProfile(displayName.value)
    sessionStore.setUser(data.user)
    await load()
    message.value = t('account.profileSaved')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    busy.value = false
  }
}

async function savePassword() {
  busy.value = true
  message.value = ''
  errorMessage.value = ''
  try {
    await changeAccountPassword(currentPassword.value, newPassword.value)
    currentPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    message.value = t('account.passwordChanged')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    busy.value = false
  }
}

async function startEmailChange() {
  busy.value = true
  message.value = ''
  errorMessage.value = ''
  try {
    await startAccountEmailChange(newEmail.value)
    awaitingEmailVerification.value = true
    message.value = t('account.emailVerificationSent')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    busy.value = false
  }
}

async function verifyEmail() {
  busy.value = true
  message.value = ''
  errorMessage.value = ''
  try {
    const data = await verifyAccountEmail(verificationCode.value)
    sessionStore.setUser(data.user)
    awaitingEmailVerification.value = false
    verificationCode.value = ''
    await load()
    message.value = t('account.emailChanged')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    busy.value = false
  }
}

function onColorThemeChange(event: Event) {
  const target = event.target as HTMLSelectElement
  selectedColorTheme.value = saveColorTheme(target.value)
}
</script>

<template>
  <section class="stack">
    <PageHeader
      :eyebrow="t('account.eyebrow')"
      :title="t('account.title')"
      :description="t('account.description')"
    />

    <p v-if="loading">{{ t('common.loading') }}</p>
    <p v-if="message">{{ message }}</p>
    <p v-if="errorMessage" class="error-message">{{ errorMessage }}</p>

    <div v-if="account" class="split-grid">
      <DataCard :title="t('account.profileTitle')" :subtitle="t('account.profileSubtitle')">
        <form class="stack" @submit.prevent="saveProfile">
          <label class="field">
            <span class="field-label">{{ t('account.displayName') }}</span>
            <input v-model="displayName" class="field-input" autocomplete="name" :disabled="busy || !account.capabilities.canEditProfile" required>
          </label>
          <button class="primary-button" type="submit" :disabled="busy || !account.capabilities.canEditProfile || !displayName.trim()">
            {{ t('account.saveProfile') }}
          </button>
          <p v-if="!account.capabilities.canEditProfile" class="cell-subtle">{{ t('account.managedExternally') }}</p>
        </form>
      </DataCard>

      <DataCard :title="t('account.appearanceTitle')" :subtitle="t('account.appearanceSubtitle')">
        <label class="field">
          <span class="field-label">{{ t('account.colorTheme') }}</span>
          <select class="field-input" :value="selectedColorTheme" @change="onColorThemeChange">
            <option v-for="theme in colorThemes" :key="theme.id" :value="theme.id">
              {{ theme.label }}
            </option>
          </select>
        </label>
        <div class="theme-preview" aria-hidden="true">
          <span class="theme-preview-swatch theme-preview-bg"></span>
          <span class="theme-preview-swatch theme-preview-panel"></span>
          <span class="theme-preview-swatch theme-preview-accent"></span>
          <span class="theme-preview-swatch theme-preview-success"></span>
          <span class="theme-preview-swatch theme-preview-warning"></span>
          <span class="theme-preview-swatch theme-preview-danger"></span>
        </div>
      </DataCard>

      <DataCard :title="t('account.emailTitle')" :subtitle="account.user.email">
        <form class="stack" @submit.prevent="startEmailChange">
          <label class="field">
            <span class="field-label">{{ t('account.newEmail') }}</span>
            <input v-model="newEmail" class="field-input" autocomplete="email" type="email" :disabled="busy || !account.capabilities.canChangeEmail" required>
          </label>
          <button class="primary-button" type="submit" :disabled="busy || !account.capabilities.canChangeEmail || !newEmail.trim()">
            {{ t('account.sendVerification') }}
          </button>
        </form>

        <form v-if="awaitingEmailVerification" class="stack account-nested-form" @submit.prevent="verifyEmail">
          <label class="field">
            <span class="field-label">{{ t('account.verificationCode') }}</span>
            <input v-model="verificationCode" class="field-input" autocomplete="one-time-code" required>
          </label>
          <button class="secondary-button" type="submit" :disabled="busy || !verificationCode.trim()">
            {{ t('account.verifyEmail') }}
          </button>
        </form>
        <p v-if="!account.capabilities.canChangeEmail" class="cell-subtle">{{ t('account.managedExternally') }}</p>
      </DataCard>

      <DataCard :title="t('account.passwordTitle')" :subtitle="t('account.passwordSubtitle')">
        <form class="stack" @submit.prevent="savePassword">
          <label class="field">
            <span class="field-label">{{ t('account.currentPassword') }}</span>
            <input v-model="currentPassword" class="field-input" autocomplete="current-password" type="password" :disabled="busy || !account.capabilities.canChangePassword" required>
          </label>
          <label class="field">
            <span class="field-label">{{ t('account.newPassword') }}</span>
            <input v-model="newPassword" class="field-input" autocomplete="new-password" type="password" minlength="8" :disabled="busy || !account.capabilities.canChangePassword" required>
          </label>
          <label class="field">
            <span class="field-label">{{ t('account.confirmPassword') }}</span>
            <input v-model="confirmPassword" class="field-input" autocomplete="new-password" type="password" minlength="8" :disabled="busy || !account.capabilities.canChangePassword" required>
          </label>
          <p class="form-hint">{{ t('account.passwordPolicyHint') }}</p>
          <p v-if="confirmPassword && newPassword !== confirmPassword" class="error-message">{{ t('account.passwordMismatch') }}</p>
          <button class="primary-button" type="submit" :disabled="busy || !account.capabilities.canChangePassword || !passwordReady">
            {{ t('account.changePassword') }}
          </button>
        </form>
      </DataCard>

      <DataCard :title="t('account.identityTitle')" :subtitle="t('account.identitySubtitle')">
        <dl class="detail-list">
          <div>
            <dt>{{ t('account.provider') }}</dt>
            <dd>{{ account.provider }}</dd>
          </div>
          <div>
            <dt>{{ t('account.managedBy') }}</dt>
            <dd>{{ account.managedBy }}</dd>
          </div>
          <div>
            <dt>{{ t('account.authMode') }}</dt>
            <dd>{{ account.authMode }}</dd>
          </div>
        </dl>
      </DataCard>
    </div>
  </section>
</template>

<style scoped>
.account-nested-form {
  margin-top: 16px;
  padding-top: 16px;
  border-top: 1px solid var(--border);
}

.detail-list {
  display: grid;
  gap: 12px;
  margin: 0;
}

.detail-list div {
  display: grid;
  gap: 4px;
}

.detail-list dt,
.detail-list dd {
  margin: 0;
}

.theme-preview {
  display: flex;
  gap: 8px;
  padding: 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--surface);
}

.theme-preview-swatch {
  display: block;
  width: 28px;
  height: 28px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-sm);
}

.theme-preview-bg {
  background: var(--bg);
}

.theme-preview-panel {
  background: var(--panel);
}

.theme-preview-accent {
  background: var(--accent);
}

.theme-preview-success {
  background: var(--success);
}

.theme-preview-warning {
  background: var(--warning);
}

.theme-preview-danger {
  background: var(--danger);
}
</style>
