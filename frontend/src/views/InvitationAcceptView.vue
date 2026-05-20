<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { toApiErrorMessage, toApiErrorStatus } from '../api/client'
import { acceptTenantInvitationItem, registerTenantInvitationItem, resolveTenantInvitationItem } from '../api/tenant-invitations'
import type { TenantInvitationBody } from '../api/generated/types.gen'
import { clearPendingTenantInvitationToken, readPendingTenantInvitationToken, savePendingTenantInvitationToken } from '../invitations/pending-token'
import { useSessionStore } from '../stores/session'

type ResolvedTenantInvitation = Omit<TenantInvitationBody, 'identityStatus'> & {
  identityStatus?: 'needs_registration' | 'needs_sign_in' | 'accepted'
}

const route = useRoute()
const router = useRouter()
const sessionStore = useSessionStore()
const token = ref(String(route.query.token ?? ''))
const accepting = ref(false)
const registering = ref(false)
const loading = ref(true)
const message = ref('')
const errorMessage = ref('')
const invitation = ref<ResolvedTenantInvitation | null>(null)
const displayName = ref('')
const password = ref('')
const passwordConfirm = ref('')

const canAccept = computed(() => token.value.trim() !== '' && !accepting.value)
const isAuthenticated = computed(() => sessionStore.status === 'authenticated')
const tenantLabel = computed(() => invitation.value?.tenantDisplayName || invitation.value?.tenantSlug || String(invitation.value?.tenantId ?? ''))
const invitedEmail = computed(() => invitation.value?.inviteeEmailNormalized ?? '')
const currentEmail = computed(() => sessionStore.user?.email?.toLowerCase() ?? '')
const isMatchingAuthenticatedUser = computed(() => isAuthenticated.value && currentEmail.value === invitedEmail.value)
const isWrongAuthenticatedUser = computed(() => isAuthenticated.value && invitedEmail.value !== '' && currentEmail.value !== invitedEmail.value)
const needsSignIn = computed(() => invitation.value?.identityStatus === 'needs_sign_in')
const canRegister = computed(() => (
  Boolean(invitation.value?.status === 'pending') &&
  !isAuthenticated.value &&
  !needsSignIn.value &&
  password.value.length >= 8 &&
  password.value === passwordConfirm.value &&
  !registering.value
))

onMounted(async () => {
  if (!token.value.trim()) {
    token.value = readPendingTenantInvitationToken()
  }
  await sessionStore.bootstrap()
  await loadInvitation()
  if (isMatchingAuthenticatedUser.value && canAccept.value && invitation.value?.status === 'pending') {
    await acceptInvitation()
  }
})

async function loadInvitation() {
  if (!token.value.trim()) {
    loading.value = false
    return
  }
  loading.value = true
  errorMessage.value = ''
  try {
    invitation.value = await resolveTenantInvitationItem(token.value.trim()) as ResolvedTenantInvitation
    if (!displayName.value.trim() && invitation.value.inviteeEmailNormalized) {
      displayName.value = invitation.value.inviteeEmailNormalized.split('@')[0] ?? ''
    }
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

function signInToAccept() {
  savePendingTenantInvitationToken(token.value)
  const returnTo = router.resolve({ name: 'invitation-accept', query: { token: token.value.trim() } }).fullPath
  const params = new URLSearchParams({ returnTo })
  if (invitation.value?.inviteeEmailNormalized) {
    params.set('loginHint', invitation.value.inviteeEmailNormalized)
  }
  window.location.href = `/api/v1/auth/login?${params.toString()}`
}

async function registerAndAccept() {
  if (!canRegister.value) {
    return
  }
  registering.value = true
  message.value = ''
  errorMessage.value = ''
  savePendingTenantInvitationToken(token.value)
  try {
    const result = await registerTenantInvitationItem({
      token: token.value.trim(),
      password: password.value,
      displayName: displayName.value.trim() || undefined,
    })
    invitation.value = {
      ...invitation.value,
      ...result.invitation,
      tenantSlug: invitation.value?.tenantSlug || result.invitation.tenantSlug,
      tenantDisplayName: invitation.value?.tenantDisplayName || result.invitation.tenantDisplayName,
      identityStatus: 'accepted',
    }
    message.value = `Invitation accepted for ${tenantLabel.value}.`
    clearPendingTenantInvitationToken()
    sessionStore.status = 'idle'
    await sessionStore.bootstrap()
  } catch (error) {
    if (toApiErrorStatus(error) === 409) {
      invitation.value = invitation.value ? { ...invitation.value, identityStatus: 'needs_sign_in' } : invitation.value
      errorMessage.value = 'このメールアドレスのアカウントは既に存在します。サインインして招待を承諾してください。'
      return
    }
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    registering.value = false
  }
}

async function acceptInvitation() {
  if (!canAccept.value) {
    return
  }
  accepting.value = true
  message.value = ''
  errorMessage.value = ''
  try {
    const acceptedInvitation = await acceptTenantInvitationItem(token.value.trim())
    const nextInvitation = {
      ...invitation.value,
      ...acceptedInvitation,
      tenantSlug: invitation.value?.tenantSlug || acceptedInvitation.tenantSlug,
      tenantDisplayName: invitation.value?.tenantDisplayName || acceptedInvitation.tenantDisplayName,
      identityStatus: acceptedInvitation.identityStatus as ResolvedTenantInvitation['identityStatus'],
    } as ResolvedTenantInvitation
    invitation.value = nextInvitation
    message.value = `Invitation accepted for ${nextInvitation.tenantDisplayName || nextInvitation.tenantSlug || `tenant ${nextInvitation.tenantId}`}.`
    clearPendingTenantInvitationToken()
    await sessionStore.bootstrap()
  } catch (error) {
    if (toApiErrorStatus(error) === 401) {
      signInToAccept()
      return
    }
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    accepting.value = false
  }
}
</script>

<template>
  <section class="panel stack">
    <div class="section-header">
      <div>
        <span class="status-pill">Invitation</span>
        <h2>Accept Tenant Invitation</h2>
      </div>
    </div>

    <p v-if="loading">
      Loading invitation...
    </p>

    <p v-if="errorMessage" class="error-message">
      {{ errorMessage }}
    </p>
    <p v-if="message" class="notice-message">
      {{ message }}
    </p>

    <div v-if="invitation" class="detail-list">
      <div>
        <strong>Tenant</strong>
        <p>{{ tenantLabel }}</p>
      </div>
      <div>
        <strong>Invitee</strong>
        <p>{{ invitation.inviteeEmailNormalized }}</p>
      </div>
      <div>
        <strong>Roles</strong>
        <p>{{ invitation.roleCodes?.join(', ') || 'None' }}</p>
      </div>
      <div>
        <strong>Status</strong>
        <p>{{ invitation.status }}</p>
      </div>
    </div>

    <form v-if="!message && invitation?.status === 'pending'" class="admin-form" @submit.prevent="isAuthenticated ? acceptInvitation() : registerAndAccept()">
      <p v-if="isWrongAuthenticatedUser" class="error-message form-span">
        This invitation is for {{ invitedEmail }}. Sign out and switch accounts to accept it.
      </p>

      <div v-if="!isAuthenticated && !needsSignIn" class="form-span stack">
        <label class="field">
          <span class="field-label">Email</span>
          <input :value="invitedEmail" class="field-input" autocomplete="email" type="email" readonly>
        </label>
        <label class="field">
          <span class="field-label">Display name</span>
          <input v-model="displayName" class="field-input" autocomplete="name">
        </label>
        <label class="field">
          <span class="field-label">Password</span>
          <input v-model="password" class="field-input" autocomplete="new-password" type="password" minlength="8" required>
        </label>
        <label class="field">
          <span class="field-label">Confirm password</span>
          <input v-model="passwordConfirm" class="field-input" autocomplete="new-password" type="password" minlength="8" required>
        </label>
        <p v-if="passwordConfirm && password !== passwordConfirm" class="error-message">
          Passwords do not match.
        </p>
      </div>

      <label v-if="!token" class="field form-span">
        <span class="field-label">Invitation token</span>
        <input v-model="token" class="field-input" autocomplete="off" required>
      </label>

      <div class="action-row form-span">
        <button v-if="isMatchingAuthenticatedUser" class="primary-button" type="submit" :disabled="!canAccept">
          {{ accepting ? 'Accepting...' : 'Accept' }}
        </button>
        <button v-else-if="!isAuthenticated && needsSignIn" class="primary-button" type="button" :disabled="!canAccept" @click="signInToAccept">
          Sign in to accept
        </button>
        <button v-else-if="!isAuthenticated" class="primary-button" type="submit" :disabled="!canRegister">
          {{ registering ? 'Creating...' : 'Create account and accept' }}
        </button>
      </div>
    </form>
  </section>
</template>
