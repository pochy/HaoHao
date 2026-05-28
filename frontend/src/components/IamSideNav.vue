<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import {
  Bot,
  Database,
  FileKey2,
  FolderOpen,
  KeyRound,
  LayoutDashboard,
  ListChecks,
  RefreshCw,
  Search,
  Shield,
  ShieldUser,
  UsersRound,
} from 'lucide-vue-next'
import type { Component } from 'vue'

type IamNavItem = {
  key: string
  labelKey: string
  to: string
  icon: Component
  activePrefixes?: string[]
}

type IamNavGroup = {
  key: string
  labelKey: string
  items: IamNavItem[]
}

const { t } = useI18n()
const route = useRoute()
const searchQuery = ref('')

const groups: IamNavGroup[] = [
  {
    key: 'dashboard',
    labelKey: 'iamShell.groups.overview',
    items: [
      { key: 'dashboard', labelKey: 'iamShell.items.dashboard', to: '/iam', icon: LayoutDashboard },
    ],
  },
  {
    key: 'access',
    labelKey: 'iamShell.groups.accessManagement',
    items: [
      { key: 'roles', labelKey: 'iamShell.items.roles', to: '/iam/roles', icon: Shield, activePrefixes: ['/iam/roles'] },
      { key: 'groups', labelKey: 'iamShell.items.groups', to: '/iam/groups', icon: UsersRound, activePrefixes: ['/iam/groups'] },
      { key: 'platform-groups', labelKey: 'iamShell.items.platformGroups', to: '/iam/platform-groups', icon: Shield, activePrefixes: ['/iam/platform-groups'] },
      { key: 'join-requests', labelKey: 'iamShell.items.joinRequests', to: '/iam/join-requests', icon: ListChecks, activePrefixes: ['/iam/join-requests'] },
      { key: 'users', labelKey: 'iamShell.items.users', to: '/iam/users', icon: ShieldUser, activePrefixes: ['/iam/users'] },
      { key: 'machine-clients', labelKey: 'iamShell.items.machineClients', to: '/iam/machine-clients', icon: Bot, activePrefixes: ['/iam/machine-clients'] },
      { key: 'data-access', labelKey: 'iamShell.items.dataAccess', to: '/iam/data-access', icon: Database },
      { key: 'drive-policy', labelKey: 'iamShell.items.drivePolicy', to: '/iam/drive-policy', icon: FolderOpen },
      { key: 'boundaries', labelKey: 'iamShell.items.boundaries', to: '/iam/boundaries', icon: ShieldUser, activePrefixes: ['/iam/boundaries'] },
    ],
  },
  {
    key: 'governance',
    labelKey: 'iamShell.groups.governance',
    items: [
      { key: 'access-review', labelKey: 'iamShell.items.accessReview', to: '/iam/governance/access-review', icon: ListChecks },
      { key: 'direct-grants', labelKey: 'iamShell.items.directGrants', to: '/iam/governance/direct-grants', icon: ShieldUser },
      { key: 'sensitive-permissions', labelKey: 'iamShell.items.sensitivePermissions', to: '/iam/governance/sensitive-permissions', icon: Shield },
      { key: 'unused-groups', labelKey: 'iamShell.items.unusedGroups', to: '/iam/governance/unused-groups', icon: UsersRound },
      { key: 'external-identity', labelKey: 'iamShell.items.externalIdentity', to: '/iam/external-identity', icon: KeyRound },
      { key: 'sync-health', labelKey: 'iamShell.items.syncHealth', to: '/iam/sync-health', icon: RefreshCw },
      { key: 'action-catalog', labelKey: 'iamShell.items.actionCatalog', to: '/iam/action-catalog', icon: FileKey2 },
      { key: 'support-access', labelKey: 'iamShell.items.supportAccess', to: '/iam/support-access', icon: KeyRound },
    ],
  },
]

const filteredGroups = computed(() => {
  const query = searchQuery.value.trim().toLocaleLowerCase()
  if (!query) {
    return groups
  }

  return groups
    .map((group) => ({
      ...group,
      items: group.items.filter((item) => t(item.labelKey).toLocaleLowerCase().includes(query)),
    }))
    .filter((group) => group.items.length > 0)
})

function isActiveItem(item: IamNavItem) {
  if (route.path === item.to) {
    return true
  }
  return item.activePrefixes?.some((prefix) => route.path.startsWith(prefix)) ?? false
}
</script>

<template>
  <aside class="iam-side-nav" :aria-label="t('iamShell.navigation')">
    <header class="iam-side-nav-header">
      <strong>{{ t('iamShell.title') }}</strong>
      <span>{{ t('iamShell.subtitle') }}</span>
    </header>

    <label class="iam-side-nav-search">
      <Search :size="17" stroke-width="1.9" aria-hidden="true" />
      <input v-model="searchQuery" type="search" :placeholder="t('iamShell.search')" />
    </label>

    <nav class="iam-side-nav-groups">
      <section v-for="group in filteredGroups" :key="group.key" class="iam-side-nav-group">
        <h2>{{ t(group.labelKey) }}</h2>
        <RouterLink
          v-for="item in group.items"
          :key="item.key"
          class="iam-side-nav-link"
          :class="{ active: isActiveItem(item) }"
          :aria-current="isActiveItem(item) ? 'page' : undefined"
          :to="item.to"
        >
          <component :is="item.icon" :size="17" stroke-width="1.9" aria-hidden="true" />
          <span>{{ t(item.labelKey) }}</span>
        </RouterLink>
      </section>
    </nav>
  </aside>
</template>
