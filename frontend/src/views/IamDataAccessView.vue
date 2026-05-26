<script setup lang="ts">
import { createTenantAdminDetailContext, provideTenantAdminDetailContext } from '../tenant-admin/detail-context'
import TenantAdminTenantDataAccessView from './tenant-admin/TenantAdminTenantDataAccessView.vue'

const detail = createTenantAdminDetailContext()
provideTenantAdminDetailContext(detail)
</script>

<template>
  <section class="stack iam-page">
    <p v-if="detail.errorMessage || detail.store.errorMessage || detail.commonStore.errorMessage" class="error-message">
      {{ detail.errorMessage || detail.store.errorMessage || detail.commonStore.errorMessage }}
    </p>
    <TenantAdminTenantDataAccessView v-if="detail.tenant" />
  </section>
</template>
