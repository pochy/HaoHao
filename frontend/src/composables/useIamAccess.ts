import { computed, ref } from 'vue'

import { isApiForbidden } from '../api/client'
import { fetchPlatformEffectivePermissions } from '../api/iam'
import { useSessionStore } from '../stores/session'
import { useTenantAdminStore } from '../stores/tenant-admin'
import { useTenantStore } from '../stores/tenants'

export type IamAccessLevel = 'none' | 'platform_system_superadmin' | 'platform_system_admin' | 'tenant_admin'

export function useIamAccess() {
  const sessionStore = useSessionStore()
  const tenantStore = useTenantStore()
  const tenantAdminStore = useTenantAdminStore()
  const platformRoles = ref<string[]>([])

  const activeTenant = computed(() => tenantStore.activeTenant)
  const activeTenantRoles = computed(() => activeTenant.value?.roles ?? [])
  const accessLevel = computed<IamAccessLevel>(() => {
    if (platformRoles.value.includes('platform_system_superadmin')) {
      return 'platform_system_superadmin'
    }
    if (platformRoles.value.includes('platform_system_admin')) {
      return 'platform_system_admin'
    }
    if (activeTenantRoles.value.includes('tenant_admin')) {
      return 'tenant_admin'
    }
    return 'none'
  })
  const hasAccess = computed(() => accessLevel.value !== 'none')
  const canManageAllTenants = computed(() => accessLevel.value === 'platform_system_superadmin')
  const canUseActiveTenantIam = computed(() => Boolean(activeTenant.value) && hasAccess.value)

  async function loadIamAccess() {
    await Promise.all([
      tenantStore.status === 'idle' ? tenantStore.load() : Promise.resolve(),
      sessionStore.status === 'idle' ? sessionStore.bootstrap() : Promise.resolve(),
    ])

    platformRoles.value = []
    const userPublicId = sessionStore.user?.publicId
    if (userPublicId) {
      try {
        const report = await fetchPlatformEffectivePermissions(userPublicId)
        platformRoles.value = (report.platformRoles ?? [])
          .filter((item) => item.effective)
          .map((item) => item.roleCode)
      } catch (error) {
        if (!isApiForbidden(error)) {
          throw error
        }
      }
    }

    if (accessLevel.value === 'platform_system_superadmin') {
      await tenantAdminStore.loadList()
    }
  }

  return {
    accessLevel,
    activeTenant,
    canManageAllTenants,
    canUseActiveTenantIam,
    hasAccess,
    loadIamAccess,
    platformRoles,
  }
}
