<script setup lang="ts">
import { useI18n } from 'vue-i18n'

import { createTenantAdminDetailContext, provideTenantAdminDetailContext } from '../tenant-admin/detail-context'
import PageHeader from '../components/PageHeader.vue'

const detail = createTenantAdminDetailContext()
provideTenantAdminDetailContext(detail)
const { t } = useI18n()
</script>

<template>
  <section class="stack iam-page">
    <PageHeader
      eyebrow="IAM"
      :title="t('tenantAdmin.sections.drivePolicy')"
      :description="t('iamDashboard.quickLinks.drivePolicyDescription')"
    />

    <p v-if="detail.errorMessage || detail.store.errorMessage || detail.commonStore.errorMessage" class="error-message">
      {{ detail.errorMessage || detail.store.errorMessage || detail.commonStore.errorMessage }}
    </p>
    <p v-if="detail.message" class="notice-message">{{ detail.message }}</p>

    <section v-if="detail.tenant" class="panel stack">
      <div class="section-header">
        <div>
          <span class="status-pill">{{ t('tenantAdmin.sections.drivePolicy') }}</span>
          <h2>{{ t('tenantAdmin.headings.driveAuthorization') }}</h2>
        </div>
      </div>

      <form class="drive-policy-form" @submit.prevent="detail.saveCommonSettings">
        <fieldset class="drive-policy-section">
          <legend>{{ t('iamDrivePolicy.sections.sharingLinks') }}</legend>
          <div class="drive-policy-section-grid">
            <label class="checkbox-field">
              <input v-model="detail.drivePublicLinksEnabled.value" type="checkbox">
              <span>{{ t('tenantAdmin.fields.publicLinksEnabled') }}</span>
            </label>
            <label class="checkbox-field">
              <input v-model="detail.driveExternalSharingEnabled.value" type="checkbox">
              <span>{{ t('tenantAdmin.fields.externalUserSharingEnabled') }}</span>
            </label>
            <label class="checkbox-field">
              <input v-model="detail.driveRequireApproval.value" type="checkbox">
              <span>{{ t('tenantAdmin.fields.externalShareApprovalRequired') }}</span>
            </label>
            <label class="checkbox-field">
              <input v-model="detail.drivePasswordLinksEnabled.value" type="checkbox">
              <span>{{ t('tenantAdmin.fields.passwordProtectedLinksEnabled') }}</span>
            </label>
            <label class="checkbox-field">
              <input v-model="detail.driveRequireLinkPassword.value" type="checkbox">
              <span>{{ t('tenantAdmin.fields.requireShareLinkPassword') }}</span>
            </label>
            <label class="checkbox-field">
              <input v-model="detail.driveAnonymousEditorLinksEnabled.value" type="checkbox">
              <span>{{ t('tenantAdmin.fields.anonymousEditorLinksEnabled') }}</span>
            </label>
            <label class="checkbox-field">
              <input v-model="detail.driveAnonymousEditorLinksRequirePassword.value" type="checkbox">
              <span>{{ t('tenantAdmin.fields.anonymousEditorLinksRequirePassword') }}</span>
            </label>
          </div>
        </fieldset>

        <fieldset class="drive-policy-section">
          <legend>{{ t('iamDrivePolicy.sections.downloadAndAdminAccess') }}</legend>
          <div class="drive-policy-section-grid">
            <label class="checkbox-field">
              <input v-model="detail.driveViewerDownloadEnabled.value" type="checkbox">
              <span>{{ t('tenantAdmin.fields.viewerDownloadEnabled') }}</span>
            </label>
            <label class="checkbox-field">
              <input v-model="detail.driveExternalDownloadEnabled.value" type="checkbox">
              <span>{{ t('tenantAdmin.fields.externalDownloadEnabled') }}</span>
            </label>
            <label class="field">
              <span class="field-label">{{ t('tenantAdmin.fields.adminContentAccess') }}</span>
              <select v-model="detail.driveAdminContentAccessMode.value" class="field-input">
                <option value="disabled">{{ t('common.disabled') }}</option>
                <option value="break_glass">{{ t('tenantAdmin.options.breakGlass') }}</option>
              </select>
            </label>
          </div>
        </fieldset>

        <fieldset class="drive-policy-section">
          <legend>{{ t('iamDrivePolicy.sections.limitsAndDomains') }}</legend>
          <div class="drive-policy-section-grid">
            <label class="field">
              <span class="field-label">{{ t('tenantAdmin.fields.maxLinkTtlHours') }}</span>
              <input v-model.number="detail.driveMaxLinkTTLHours.value" class="field-input" min="1" max="2160" type="number">
            </label>
            <label class="field">
              <span class="field-label">{{ t('tenantAdmin.fields.anonymousEditorTtlMinutes') }}</span>
              <input v-model.number="detail.driveAnonymousEditorLinkMaxTTLMinutes.value" class="field-input" min="1" max="1440" type="number">
            </label>
            <label class="field">
              <span class="field-label">{{ t('tenantAdmin.fields.maxPublicLinks') }}</span>
              <input v-model.number="detail.driveMaxPublicLinkCount.value" class="field-input" min="1" max="100000" type="number">
            </label>
            <label class="field">
              <span class="field-label">{{ t('tenantAdmin.fields.allowedExternalDomains') }}</span>
              <input v-model="detail.driveAllowedDomains.value" class="field-input" autocomplete="off" placeholder="example.com, partner.example">
            </label>
            <label class="field">
              <span class="field-label">{{ t('tenantAdmin.fields.blockedExternalDomains') }}</span>
              <input v-model="detail.driveBlockedDomains.value" class="field-input" autocomplete="off" placeholder="blocked.example">
            </label>
          </div>
        </fieldset>

        <div class="action-row">
          <button class="primary-button" :disabled="detail.commonStore.saving" type="submit">
            {{ t('tenantAdmin.actions.saveDrivePolicy') }}
          </button>
        </div>
      </form>
    </section>
  </section>
</template>
