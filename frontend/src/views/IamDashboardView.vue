<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Building2,
  Database,
  FileKey2,
  FolderOpen,
  KeyRound,
  ListChecks,
  Shield,
  RefreshCw,
  ShieldCheck,
  ShieldUser,
  UsersRound,
} from 'lucide-vue-next'

import { toApiErrorMessage } from '../api/client'
import { fetchIamTenantSummary, type IamTenantSummary } from '../api/iam'
import AdminAccessDenied from '../components/AdminAccessDenied.vue'
import DataCard from '../components/DataCard.vue'
import EmptyState from '../components/EmptyState.vue'
import MetricTile from '../components/MetricTile.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { useIamAccess } from '../composables/useIamAccess'
import { useTenantAdminStore } from '../stores/tenant-admin'
import { useTenantStore } from '../stores/tenants'

const { d, n, t, te } = useI18n()
const tenantStore = useTenantStore()
const tenantAdminStore = useTenantAdminStore()
const {
  accessLevel,
  activeTenant,
  canManageAllTenants,
  canUseActiveTenantIam,
  hasAccess,
  loadIamAccess,
} = useIamAccess()

const tenantSummary = ref<IamTenantSummary | null>(null)
const loading = ref(false)
const errorMessage = ref('')

const visibleTenantCount = computed(() => (
  canManageAllTenants.value ? tenantAdminStore.items.length : tenantStore.items.length
))
const activeMemberCount = computed(() => {
  if (canManageAllTenants.value) {
    return tenantAdminStore.items.reduce((sum, item) => sum + item.activeMemberCount, 0)
  }
  const tenant = activeTenant.value
  if (!tenant) {
    return 0
  }
  return tenantAdminStore.current?.tenant.slug === tenant.slug
    ? tenantAdminStore.current.tenant.activeMemberCount
    : 0
})
const groups = computed(() => tenantSummary.value?.groups ?? [])
const activeGroupCount = computed(() => groups.value.filter((item) => item.status === 'active').length)
const driveBindingCount = computed(() => tenantSummary.value?.driveBindings.filter((item) => item.status !== 'revoked').length ?? 0)
const dataAccessBindingCount = computed(() => tenantSummary.value?.dataAccessBindings.filter((item) => item.status !== 'revoked').length ?? 0)
const tenantBindingCount = computed(() => tenantSummary.value?.tenantBindings.filter((item) => item.status !== 'revoked').length ?? 0)
const pendingJoinRequestCount = computed(() => tenantSummary.value?.joinRequests.filter((item) => item.status === 'pending').length ?? 0)

const scopeTitle = computed(() => {
  if (accessLevel.value === 'platform_system_superadmin') {
    return t('iamDashboard.roles.platformSuperadmin')
  }
  if (accessLevel.value === 'platform_system_admin') {
    return t('iamDashboard.roles.platformAdmin')
  }
  if (accessLevel.value === 'tenant_admin') {
    return t('iamDashboard.roles.tenantAdmin')
  }
  return t('iamDashboard.roles.noAccess')
})

const scopeDescription = computed(() => {
  if (accessLevel.value === 'platform_system_superadmin') {
    return t('iamDashboard.roleDescriptions.platformSuperadmin')
  }
  if (accessLevel.value === 'platform_system_admin') {
    return t('iamDashboard.roleDescriptions.platformAdmin')
  }
  if (accessLevel.value === 'tenant_admin') {
    return t('iamDashboard.roleDescriptions.tenantAdmin', {
      tenant: activeTenant.value ? `${activeTenant.value.displayName} / ${activeTenant.value.slug}` : t('common.none'),
    })
  }
  return t('iamDashboard.roleDescriptions.noAccess')
})

const quickLinks = computed(() => [
  {
    key: 'tenants',
    icon: Building2,
    label: t('iamDashboard.quickLinks.tenants'),
    description: t('iamDashboard.quickLinks.tenantsDescription'),
    to: '/tenant-admin',
    visible: canManageAllTenants.value,
  },
  {
    key: 'roles',
    icon: Shield,
    label: t('iamDashboard.quickLinks.roles'),
    description: t('iamDashboard.quickLinks.rolesDescription'),
    to: '/iam/roles',
    visible: canUseActiveTenantIam.value,
  },
  {
    key: 'groups',
    icon: UsersRound,
    label: t('iamDashboard.quickLinks.groups'),
    description: t('iamDashboard.quickLinks.groupsDescription'),
    to: '/iam/groups',
    visible: canUseActiveTenantIam.value,
  },
  {
    key: 'members',
    icon: UsersRound,
    label: t('iamDashboard.quickLinks.members'),
    description: t('iamDashboard.quickLinks.membersDescription'),
    to: '/iam/users',
    visible: canUseActiveTenantIam.value,
  },
  {
    key: 'action-catalog',
    icon: FileKey2,
    label: t('iamDashboard.quickLinks.actionCatalog'),
    description: t('iamDashboard.quickLinks.actionCatalogDescription'),
    to: '/iam/action-catalog',
    visible: canUseActiveTenantIam.value,
  },
  {
    key: 'boundaries',
    icon: ShieldUser,
    label: t('iamDashboard.quickLinks.boundaries'),
    description: t('iamDashboard.quickLinks.boundariesDescription'),
    to: '/iam/boundaries',
    visible: canUseActiveTenantIam.value,
  },
  {
    key: 'access-review',
    icon: ListChecks,
    label: t('iamDashboard.quickLinks.accessReview'),
    description: t('iamDashboard.quickLinks.accessReviewDescription'),
    to: '/iam/governance/access-review',
    visible: canUseActiveTenantIam.value,
  },
  {
    key: 'data-access',
    icon: Database,
    label: t('iamDashboard.quickLinks.dataAccess'),
    description: t('iamDashboard.quickLinks.dataAccessDescription'),
    to: '/iam/data-access',
    visible: canUseActiveTenantIam.value,
  },
  {
    key: 'drive-policy',
    icon: FolderOpen,
    label: t('iamDashboard.quickLinks.drivePolicy'),
    description: t('iamDashboard.quickLinks.drivePolicyDescription'),
    to: '/iam/drive-policy',
    visible: canUseActiveTenantIam.value,
  },
  {
    key: 'machine-clients',
    icon: KeyRound,
    label: t('iamDashboard.quickLinks.machineClients'),
    description: t('iamDashboard.quickLinks.machineClientsDescription'),
    to: '/iam/machine-clients',
    visible: accessLevel.value === 'platform_system_superadmin' || accessLevel.value === 'platform_system_admin',
  },
].filter((item) => item.visible))

const roleBoundaries = computed(() => [
  {
    key: 'platform_system_superadmin',
    current: accessLevel.value === 'platform_system_superadmin',
    title: t('iamDashboard.roles.platformSuperadmin'),
    description: t('iamDashboard.boundaries.platformSuperadmin'),
  },
  {
    key: 'platform_system_admin',
    current: accessLevel.value === 'platform_system_admin',
    title: t('iamDashboard.roles.platformAdmin'),
    description: t('iamDashboard.boundaries.platformAdmin'),
  },
  {
    key: 'tenant_admin',
    current: accessLevel.value === 'tenant_admin',
    title: t('iamDashboard.roles.tenantAdmin'),
    description: t('iamDashboard.boundaries.tenantAdmin'),
  },
].sort((a, b) => Number(b.current) - Number(a.current)))

onMounted(() => {
  void load()
})

async function load() {
  loading.value = true
  errorMessage.value = ''
  tenantSummary.value = null

  try {
    await loadIamAccess()

    if (activeTenant.value && accessLevel.value !== 'none') {
      await Promise.all([
        tenantAdminStore.loadOne(activeTenant.value.slug).catch(() => undefined),
        fetchIamTenantSummary(activeTenant.value.slug).then((summary) => {
          tenantSummary.value = summary
        }),
      ])
    }
  } catch (error) {
    errorMessage.value = toApiErrorMessage(error)
  } finally {
    loading.value = false
  }
}

function formatDate(value: string) {
  return d(new Date(value), 'short')
}

function groupTypeLabel(value: string) {
  const key = `iamGroups.groupTypes.${value}`
  return te(key) ? t(key) : value
}

function sourceLabel(value: string) {
  const key = `iamGroups.sources.${value}`
  return te(key) ? t(key) : value
}

function statusLabel(value: string) {
  const key = `iamGroups.statuses.${value}`
  return te(key) ? t(key) : value
}
</script>

<template>
  <AdminAccessDenied
    v-if="!loading && !hasAccess"
    :title="t('iamDashboard.accessDeniedTitle')"
    :message="t('iamDashboard.accessDeniedMessage')"
    role-label="platform_system_superadmin / platform_system_admin / tenant_admin"
  />

  <section v-else class="stack">
    <PageHeader
      :eyebrow="t('iamDashboard.eyebrow')"
      :title="t('iamDashboard.title')"
      :description="t('iamDashboard.description')"
    >
      <template #actions>
        <button class="secondary-button" :disabled="loading" type="button" @click="load">
          <RefreshCw :size="16" aria-hidden="true" />
          {{ loading ? t('common.refreshing') : t('common.refresh') }}
        </button>
      </template>
    </PageHeader>

    <p v-if="errorMessage" class="error-message">
      {{ errorMessage }}
    </p>

    <DataCard>
      <div class="iam-scope-banner">
        <div class="iam-scope-icon" aria-hidden="true">
          <ShieldCheck :size="22" />
        </div>
        <div>
          <span class="status-pill">{{ scopeTitle }}</span>
          <h2>{{ t('iamDashboard.scopeTitle') }}</h2>
          <p>{{ scopeDescription }}</p>
        </div>
      </div>
    </DataCard>

    <div class="metric-grid iam-metric-grid">
      <MetricTile :label="t('iamDashboard.metrics.tenants')" :value="n(visibleTenantCount, 'integer')" :hint="canManageAllTenants ? t('iamDashboard.metrics.allTenants') : t('iamDashboard.metrics.visibleTenants')" />
      <MetricTile :label="t('iamDashboard.metrics.members')" :value="n(activeMemberCount, 'integer')" :hint="t('iamDashboard.metrics.activeMembers')" />
      <MetricTile :label="t('iamDashboard.metrics.groups')" :value="n(activeGroupCount, 'integer')" :hint="t('iamDashboard.metrics.activeTenantGroups')" />
      <MetricTile :label="t('iamDashboard.metrics.bindings')" :value="n(driveBindingCount + dataAccessBindingCount + tenantBindingCount, 'integer')" :hint="t('iamDashboard.metrics.activeBindings')" />
      <MetricTile :label="t('iamDashboard.metrics.joinRequests')" :value="n(pendingJoinRequestCount, 'integer')" :hint="t('iamDashboard.metrics.pendingRequests')" />
    </div>

    <div class="iam-dashboard-grid">
      <div class="stack">
        <DataCard :title="t('iamDashboard.resourcesTitle')" :subtitle="activeTenant ? `${activeTenant.displayName} / ${activeTenant.slug}` : t('iamDashboard.noActiveTenant')">
          <div class="iam-resource-grid">
            <div class="iam-resource-item">
              <UsersRound :size="18" aria-hidden="true" />
              <span>{{ t('iamDashboard.resources.groups') }}</span>
              <strong>{{ n(activeGroupCount, 'integer') }}</strong>
            </div>
            <div class="iam-resource-item">
              <FolderOpen :size="18" aria-hidden="true" />
              <span>{{ t('iamDashboard.resources.driveBindings') }}</span>
              <strong>{{ n(driveBindingCount, 'integer') }}</strong>
            </div>
            <div class="iam-resource-item">
              <Database :size="18" aria-hidden="true" />
              <span>{{ t('iamDashboard.resources.dataAccessBindings') }}</span>
              <strong>{{ n(dataAccessBindingCount, 'integer') }}</strong>
            </div>
            <div class="iam-resource-item">
              <FileKey2 :size="18" aria-hidden="true" />
              <span>{{ t('iamDashboard.resources.tenantRoleBindings') }}</span>
              <strong>{{ n(tenantBindingCount, 'integer') }}</strong>
            </div>
          </div>
        </DataCard>

        <DataCard :title="t('iamDashboard.groupsTitle')" :subtitle="t('iamDashboard.groupsSubtitle')">
          <div v-if="groups.length > 0" class="admin-table">
            <table>
              <thead>
                <tr>
                  <th scope="col">{{ t('iamDashboard.columns.group') }}</th>
                  <th scope="col">{{ t('iamDashboard.columns.type') }}</th>
                  <th scope="col">{{ t('iamDashboard.columns.source') }}</th>
                  <th scope="col">{{ t('common.status') }}</th>
                  <th scope="col">{{ t('common.updated') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="group in groups" :key="group.publicId">
                  <td>
                    <strong>{{ group.displayName || group.name }}</strong>
                    <span class="cell-subtle">{{ group.name }}</span>
                  </td>
                  <td>{{ groupTypeLabel(group.groupType) }}</td>
                  <td>{{ sourceLabel(group.source) }}</td>
                  <td>
                    <StatusBadge :tone="group.status === 'active' ? 'success' : 'warning'">
                      {{ statusLabel(group.status) }}
                    </StatusBadge>
                  </td>
                  <td>{{ formatDate(group.updatedAt) }}</td>
                </tr>
              </tbody>
            </table>
          </div>

          <EmptyState
            v-else
            :title="t('iamDashboard.emptyGroupsTitle')"
            :message="loading ? t('common.loading') : t('iamDashboard.emptyGroupsMessage')"
          />
        </DataCard>
      </div>

      <aside class="iam-side-panel">
        <DataCard :title="t('iamDashboard.quickLinks.title')">
          <div class="iam-link-list">
            <RouterLink v-for="link in quickLinks" :key="link.key" class="iam-link-item" :to="link.to">
              <component :is="link.icon" :size="18" aria-hidden="true" />
              <span>
                <strong>{{ link.label }}</strong>
                <small>{{ link.description }}</small>
              </span>
            </RouterLink>
          </div>
        </DataCard>

        <DataCard :title="t('iamDashboard.boundariesTitle')">
          <div class="iam-boundary-list">
            <article v-for="item in roleBoundaries" :key="item.key" class="iam-boundary-item">
              <ShieldUser :size="17" aria-hidden="true" />
              <div>
                <StatusBadge :tone="item.current ? 'success' : 'neutral'">
                  {{ item.title }}
                </StatusBadge>
                <p>{{ item.description }}</p>
              </div>
            </article>
          </div>
        </DataCard>
      </aside>
    </div>
  </section>
</template>
