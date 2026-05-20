import type { SessionBody, UserResponse } from './generated/types.gen'
import { completeAccountPasswordReset } from './generated/sdk.gen'
import { apiErrorFromResponse, readCookie } from './client'
import { randomID } from '../utils/id'

export type AccountCapabilities = {
  canEditProfile: boolean
  canChangeEmail: boolean
  canChangePassword: boolean
}

export type AccountBody = {
  user: UserResponse
  authMode: string
  provider: string
  managedBy: string
  capabilities: AccountCapabilities
}

async function jsonRequest<T>(path: string, init: RequestInit = {}, fallbackMessage = 'Request failed'): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  const method = (init.method ?? 'GET').toUpperCase()
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    const csrf = readCookie('XSRF-TOKEN')
    if (csrf) {
      headers.set('X-CSRF-Token', csrf)
    }
  }
  if (method === 'POST' && !headers.has('Idempotency-Key')) {
    headers.set('Idempotency-Key', randomID())
  }

  const response = await fetch(path, {
    ...init,
    credentials: 'include',
    headers,
  })
  if (!response.ok) {
    throw await apiErrorFromResponse(response, fallbackMessage)
  }
  if (response.status === 204 || response.status === 202) {
    return undefined as T
  }
  return await response.json() as T
}

export async function fetchAccount(): Promise<AccountBody> {
  return jsonRequest<AccountBody>('/api/v1/account', {}, 'Failed to load account settings')
}

export async function requestPasswordReset(email: string): Promise<void> {
  await jsonRequest<void>('/api/v1/account/password-reset/request', {
    method: 'POST',
    body: JSON.stringify({ email }),
  }, 'Failed to request password reset')
}

export async function completePasswordReset(token: string, newPassword: string): Promise<void> {
  await completeAccountPasswordReset({
    body: {
      token,
      newPassword,
    },
    responseStyle: 'data',
    throwOnError: true,
  })
}

export async function updateAccountProfile(displayName: string): Promise<SessionBody> {
  return jsonRequest<SessionBody>('/api/v1/account/profile', {
    method: 'PATCH',
    body: JSON.stringify({ displayName }),
  }, 'Failed to update profile')
}

export async function changeAccountPassword(currentPassword: string, newPassword: string): Promise<void> {
  await jsonRequest<void>('/api/v1/account/password/change', {
    method: 'POST',
    body: JSON.stringify({ currentPassword, newPassword }),
  }, 'Failed to change password')
}

export async function startAccountEmailChange(newEmail: string): Promise<{ verificationRequired: boolean }> {
  return jsonRequest<{ verificationRequired: boolean }>('/api/v1/account/email/change', {
    method: 'POST',
    body: JSON.stringify({ newEmail }),
  }, 'Failed to start email change')
}

export async function verifyAccountEmail(verificationCode: string): Promise<SessionBody> {
  return jsonRequest<SessionBody>('/api/v1/account/email/verify', {
    method: 'POST',
    body: JSON.stringify({ verificationCode }),
  }, 'Failed to verify email')
}
