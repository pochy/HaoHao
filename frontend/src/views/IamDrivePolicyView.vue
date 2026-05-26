<script setup lang="ts">
import { createTenantAdminDetailContext, provideTenantAdminDetailContext } from '../tenant-admin/detail-context'
import TenantAdminTenantDrivePolicyView from './tenant-admin/TenantAdminTenantDrivePolicyView.vue'

const detail = createTenantAdminDetailContext()
provideTenantAdminDetailContext(detail)
</script>

<template>
  <section class="stack iam-page">
    <p v-if="detail.errorMessage || detail.store.errorMessage || detail.commonStore.errorMessage" class="error-message">
      {{ detail.errorMessage || detail.store.errorMessage || detail.commonStore.errorMessage }}
    </p>
    <p v-if="detail.message" class="notice-message">{{ detail.message }}</p>
    <TenantAdminTenantDrivePolicyView v-if="detail.tenant" />
  </section>
</template>
