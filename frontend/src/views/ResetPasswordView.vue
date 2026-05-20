<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'

import { completePasswordReset } from '../api/account'
import { toApiErrorMessage } from '../api/client'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()

const token = computed(() => {
  const raw = route.query.token
  return Array.isArray(raw) ? raw[0] ?? '' : raw ?? ''
})
const newPassword = ref('')
const submitting = ref(false)
const message = ref('')
const errorMessage = ref('')

async function submit() {
  submitting.value = true
  message.value = ''
  errorMessage.value = ''
  try {
    await completePasswordReset(token.value, newPassword.value)
    message.value = t('resetPassword.success')
    await router.push({ name: 'login' })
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
        <span class="status-pill">{{ t('resetPassword.badge') }}</span>
        <h2>{{ t('resetPassword.title') }}</h2>
        <p>{{ t('resetPassword.description') }}</p>
      </div>

      <form class="stack" @submit.prevent="submit">
        <label class="field">
          <span class="field-label">{{ t('resetPassword.newPassword') }}</span>
          <input
            v-model="newPassword"
            class="field-input"
            type="password"
            autocomplete="new-password"
            required
            minlength="8"
          >
        </label>

        <p class="form-hint">{{ t('resetPassword.policyHint') }}</p>

        <button class="primary-button" type="submit" :disabled="submitting || !token || newPassword.length < 8">
          {{ submitting ? t('resetPassword.submitting') : t('resetPassword.submit') }}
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
      <p>{{ t('resetPassword.securityDescription') }}</p>
    </aside>
  </section>
</template>

<style scoped>
.intro {
  gap: 10px;
}
</style>
