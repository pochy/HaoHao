<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'

import { fetchAuthSettings } from '../api/auth'
import { useSessionStore } from '../stores/session'

type AuthMode = 'local' | 'zitadel'

const route = useRoute()
const router = useRouter()
const sessionStore = useSessionStore()
const { t } = useI18n()

const authMode = ref<AuthMode>('local')
const zitadelIssuer = ref('')
const localPasswordLoginEnabled = ref(true)
const email = ref('')
const password = ref('')
const submitting = ref(false)
const loadingSettings = ref(true)

const callbackErrorMessage = computed(() => {
  if (route.query.error === 'oidc_callback_failed') {
    return t('login.callbackError')
  }
  return ''
})

onMounted(async () => {
  try {
    const settings = await fetchAuthSettings()
    authMode.value = settings.mode as AuthMode
    zitadelIssuer.value = settings.zitadel?.issuer ?? ''
    localPasswordLoginEnabled.value = settings.localPasswordLoginEnabled
  } catch {
    authMode.value = 'local'
    zitadelIssuer.value = ''
    localPasswordLoginEnabled.value = true
  } finally {
    loadingSettings.value = false
  }
})

async function submit() {
  submitting.value = true

  try {
    await sessionStore.login(email.value, password.value)
    await router.push({ name: 'home' })
  } catch {
    // The store exposes the error message for the current view.
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <section class="split-grid">
    <div class="panel stack">
      <div class="stack intro">
        <span class="status-pill">{{ t('login.badge') }}</span>
        <h2>{{ t('login.title') }}</h2>
      </div>

      <p v-if="loadingSettings">{{ t('login.loadingSettings') }}</p>

      <form
        v-else-if="authMode === 'local' && localPasswordLoginEnabled"
        class="stack"
        @submit.prevent="submit"
      >
        <label class="field">
          <span class="field-label">{{ t('login.email') }}</span>
          <input
            v-model="email"
            data-testid="login-email"
            class="field-input"
            type="email"
            required
            autocomplete="username"
          />
        </label>

        <label class="field">
          <span class="field-label">{{ t('login.password') }}</span>
          <input
            v-model="password"
            data-testid="login-password"
            class="field-input"
            type="password"
            required
            minlength="8"
            autocomplete="current-password"
          />
        </label>

        <button class="primary-button" :disabled="submitting" type="submit">
          {{ submitting ? t('auth.signInProgress') : t('auth.signIn') }}
        </button>

        <RouterLink class="link-button" to="/forgot-password">
          {{ t('login.forgotPassword') }}
        </RouterLink>
      </form>

      <p v-else-if="authMode === 'local'" class="error-message">
        {{ t('login.passwordDisabled') }}
      </p>

      <div v-else class="stack">
        <p v-if="zitadelIssuer">
          {{ t('login.issuer') }}: <code>{{ zitadelIssuer }}</code>
        </p>
        <a class="primary-button zitadel-button" href="/api/v1/auth/login">
          {{ t('login.signInWithZitadel') }}
        </a>
        <RouterLink class="link-button" to="/forgot-password">
          {{ t('login.forgotPassword') }}
        </RouterLink>
      </div>

      <p v-if="callbackErrorMessage" class="error-message">
        {{ callbackErrorMessage }}
      </p>
      <p v-if="sessionStore.errorMessage" class="error-message">
        {{ sessionStore.errorMessage }}
      </p>
    </div>

    <aside class="panel stack">
      <h2>{{ t('login.routes') }}</h2>
      <div class="stack detail-list">
        <div>
          <strong>{{ t('login.settingsRoute') }}</strong>
          <p><code>GET /api/v1/auth/settings</code></p>
        </div>
        <div>
          <strong>OIDC</strong>
          <p><code>GET /api/v1/auth/login</code></p>
        </div>
        <div>
          <strong>{{ t('login.callbackRoute') }}</strong>
          <p><code>GET /api/v1/auth/callback</code></p>
        </div>
        <div>
          <strong>Session</strong>
          <p><code>GET /api/v1/session</code></p>
        </div>
      </div>
    </aside>
  </section>
</template>

<style scoped>
.intro {
  gap: 10px;
}

.detail-list {
  gap: 14px;
}

.detail-list p,
.detail-list strong {
  margin: 0;
}

.zitadel-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  text-decoration: none;
}
</style>
