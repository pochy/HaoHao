<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'

import { requestPasswordReset } from '../api/account'
import { toApiErrorMessage } from '../api/client'

const { t } = useI18n()
const email = ref('')
const submitting = ref(false)
const message = ref('')
const errorMessage = ref('')

async function submit() {
  submitting.value = true
  message.value = ''
  errorMessage.value = ''
  try {
    await requestPasswordReset(email.value)
    message.value = t('forgotPassword.success')
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <section class="split-grid">
    <div class="panel stack">
      <div class="stack intro">
        <span class="status-pill">{{ t('forgotPassword.badge') }}</span>
        <h2>{{ t('forgotPassword.title') }}</h2>
        <p>{{ t('forgotPassword.description') }}</p>
      </div>

      <form class="stack" @submit.prevent="submit">
        <label class="field">
          <span class="field-label">{{ t('login.email') }}</span>
          <input v-model="email" class="field-input" type="email" autocomplete="username" required>
        </label>

        <button class="primary-button" type="submit" :disabled="submitting || !email.trim()">
          {{ submitting ? t('forgotPassword.submitting') : t('forgotPassword.submit') }}
        </button>
      </form>

      <p v-if="message">{{ message }}</p>
      <p v-if="errorMessage" class="error-message">{{ errorMessage }}</p>

      <RouterLink class="secondary-button link-button" to="/login">
        {{ t('forgotPassword.backToLogin') }}
      </RouterLink>
    </div>

    <aside class="panel stack">
      <h2>{{ t('forgotPassword.securityTitle') }}</h2>
      <p>{{ t('forgotPassword.securityDescription') }}</p>
    </aside>
  </section>
</template>

<style scoped>
.intro {
  gap: 10px;
}
</style>
