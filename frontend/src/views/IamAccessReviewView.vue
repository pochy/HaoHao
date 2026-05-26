<script setup lang="ts">
import { createTenantAdminDetailContext, provideTenantAdminDetailContext } from '../tenant-admin/detail-context'
import TenantAdminTenantAccessReviewView from './tenant-admin/TenantAdminTenantAccessReviewView.vue'

const detail = createTenantAdminDetailContext()
provideTenantAdminDetailContext(detail)
</script>

<template>
  <section class="stack iam-page">
    <p v-if="detail.errorMessage || detail.store.errorMessage || detail.commonStore.errorMessage" class="error-message">
      {{ detail.errorMessage || detail.store.errorMessage || detail.commonStore.errorMessage }}
    </p>
    <TenantAdminTenantAccessReviewView v-if="detail.tenant" />
  </section>
</template>
