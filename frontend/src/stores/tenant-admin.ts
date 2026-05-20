import { defineStore } from 'pinia'

import { isApiForbidden, toApiErrorMessage } from '../api/client'
import type {
  TenantAdminMembershipRequestBody,
  DriveShareInvitationBody,
  TenantAdminDriveAuditEventBody,
  TenantAdminDriveShareLinkStateBody,
  TenantAdminDriveShareStateBody,
  TenantAdminDriveSyncOutputBody,
  TenantAdminDriveOcrStatusBody,
  TenantAdminDriveOperationsHealthBody,
  LocalSearchIndexJobBody,
  TenantAdminTenantBody,
  TenantAdminTenantDetailBody,
  TenantAdminTenantRequestBody,
} from '../api/generated/types.gen'
import {
  createTenantFromForm,
  deactivateTenant,
  approveTenantAdminDriveApproval,
  fetchTenantAdminTenant,
  fetchTenantAdminTenants,
  fetchTenantAdminDriveApprovals,
  fetchTenantAdminDriveAuditEvents,
  fetchTenantAdminDriveDrift,
  fetchTenantAdminDriveInvitations,
  fetchTenantAdminDriveLocalSearchJobs,
  fetchTenantAdminDriveOCRStatus,
  fetchTenantAdminDriveOperationsHealth,
  fetchTenantAdminDriveShareLinks,
  fetchTenantAdminDriveShares,
  createTenantAdminDriveLocalSearchRebuildJob,
  grantTenantRole,
  rejectTenantAdminDriveApproval,
  repairTenantAdminDriveSync,
  requestTenantAdminPasswordReset,
  revokeTenantRole,
  updateTenantFromForm,
} from '../api/tenant-admin'

type TenantAdminStatus = 'idle' | 'loading' | 'ready' | 'forbidden' | 'error'

export const useTenantAdminStore = defineStore('tenantAdmin', {
  state: () => ({
    status: 'idle' as TenantAdminStatus,
    items: [] as TenantAdminTenantBody[],
    current: null as TenantAdminTenantDetailBody | null,
    driveShares: [] as TenantAdminDriveShareStateBody[],
    driveShareLinks: [] as TenantAdminDriveShareLinkStateBody[],
    driveInvitations: [] as DriveShareInvitationBody[],
    driveApprovals: [] as DriveShareInvitationBody[],
    driveAuditEvents: [] as TenantAdminDriveAuditEventBody[],
    driveSync: null as TenantAdminDriveSyncOutputBody | null,
    driveHealth: null as TenantAdminDriveOperationsHealthBody | null,
    driveOCRStatus: null as TenantAdminDriveOcrStatusBody | null,
    driveLocalSearchJobs: [] as LocalSearchIndexJobBody[],
    errorMessage: '',
    saving: false,
  }),

  actions: {
    resetAccessState() {
      this.status = 'idle'
      this.errorMessage = ''
    },

    async loadList() {
      this.status = 'loading'
      this.errorMessage = ''

      try {
        this.items = await fetchTenantAdminTenants()
        this.status = 'ready'
      } catch (error) {
        this.items = []
        this.status = isApiForbidden(error) ? 'forbidden' : 'error'
        this.errorMessage = toApiErrorMessage(error)
      }
    },

    async loadOne(tenantSlug: string) {
      this.status = 'loading'
      this.errorMessage = ''

      try {
        this.current = await fetchTenantAdminTenant(tenantSlug)
        this.status = 'ready'
      } catch (error) {
        this.current = null
        this.status = isApiForbidden(error) ? 'forbidden' : 'error'
        this.errorMessage = toApiErrorMessage(error)
      }
    },

    resetDriveState() {
      this.driveShares = []
      this.driveShareLinks = []
      this.driveInvitations = []
      this.driveApprovals = []
      this.driveAuditEvents = []
      this.driveSync = null
      this.driveHealth = null
      this.driveOCRStatus = null
      this.driveLocalSearchJobs = []
    },

    async loadDriveState(tenantSlug: string) {
      this.errorMessage = ''
      try {
        const [shares, links, invitations, approvals, auditEvents, sync, health, ocrStatus, localSearchJobs] = await Promise.all([
          fetchTenantAdminDriveShares(tenantSlug),
          fetchTenantAdminDriveShareLinks(tenantSlug),
          fetchTenantAdminDriveInvitations(tenantSlug),
          fetchTenantAdminDriveApprovals(tenantSlug),
          fetchTenantAdminDriveAuditEvents(tenantSlug),
          fetchTenantAdminDriveDrift(tenantSlug).catch(() => null),
          fetchTenantAdminDriveOperationsHealth(tenantSlug).catch(() => null),
          fetchTenantAdminDriveOCRStatus(tenantSlug).catch(() => null),
          fetchTenantAdminDriveLocalSearchJobs(tenantSlug).catch(() => []),
        ])
        this.driveShares = shares
        this.driveShareLinks = links
        this.driveInvitations = invitations
        this.driveApprovals = approvals
        this.driveAuditEvents = auditEvents
        this.driveSync = sync
        this.driveHealth = health
        this.driveOCRStatus = ocrStatus
        this.driveLocalSearchJobs = localSearchJobs
      } catch (error) {
        this.errorMessage = toApiErrorMessage(error)
      }
    },

    async rebuildDriveLocalSearchIndex(tenantSlug: string) {
      this.saving = true
      this.errorMessage = ''
      try {
        const job = await createTenantAdminDriveLocalSearchRebuildJob(tenantSlug)
        this.driveLocalSearchJobs = [job, ...this.driveLocalSearchJobs]
        return job
      } catch (error) {
        this.errorMessage = toApiErrorMessage(error)
        throw error
      } finally {
        this.saving = false
      }
    },

    async create(body: TenantAdminTenantRequestBody) {
      this.saving = true
      this.errorMessage = ''
      try {
        return await createTenantFromForm(body)
      } catch (error) {
        if (isApiForbidden(error)) {
          this.status = 'forbidden'
        }
        this.errorMessage = toApiErrorMessage(error)
        throw error
      } finally {
        this.saving = false
      }
    },

    async update(tenantSlug: string, body: TenantAdminTenantRequestBody) {
      this.saving = true
      this.errorMessage = ''
      try {
        const updated = await updateTenantFromForm(tenantSlug, body)
        if (this.current?.tenant.slug === tenantSlug) {
          this.current = {
            ...this.current,
            tenant: updated,
          }
        }
        this.items = this.items.map((item) => (
          item.slug === tenantSlug ? updated : item
        ))
        return updated
      } catch (error) {
        if (isApiForbidden(error)) {
          this.status = 'forbidden'
        }
        this.errorMessage = toApiErrorMessage(error)
        throw error
      } finally {
        this.saving = false
      }
    },

    async deactivate(tenantSlug: string) {
      this.saving = true
      this.errorMessage = ''
      try {
        await deactivateTenant(tenantSlug)
        this.items = this.items.map((item) => (
          item.slug === tenantSlug ? { ...item, active: false } : item
        ))
        if (this.current?.tenant.slug === tenantSlug) {
          this.current = {
            ...this.current,
            tenant: {
              ...this.current.tenant,
              active: false,
            },
          }
        }
      } catch (error) {
        if (isApiForbidden(error)) {
          this.status = 'forbidden'
        }
        this.errorMessage = toApiErrorMessage(error)
        throw error
      } finally {
        this.saving = false
      }
    },

    async grantRole(tenantSlug: string, body: TenantAdminMembershipRequestBody) {
      this.saving = true
      this.errorMessage = ''
      try {
        await grantTenantRole(tenantSlug, body)
        await this.loadOne(tenantSlug)
      } catch (error) {
        if (isApiForbidden(error)) {
          this.status = 'forbidden'
        }
        this.errorMessage = toApiErrorMessage(error)
        throw error
      } finally {
        this.saving = false
      }
    },

    async revokeRole(tenantSlug: string, userPublicId: string, roleCode: string) {
      this.saving = true
      this.errorMessage = ''
      try {
        await revokeTenantRole(tenantSlug, userPublicId, roleCode)
        await this.loadOne(tenantSlug)
      } catch (error) {
        if (isApiForbidden(error)) {
          this.status = 'forbidden'
        }
        this.errorMessage = toApiErrorMessage(error)
        throw error
      } finally {
        this.saving = false
      }
    },

    async requestPasswordReset(tenantSlug: string, userPublicId: string) {
      this.saving = true
      this.errorMessage = ''
      try {
        return await requestTenantAdminPasswordReset(tenantSlug, userPublicId)
      } catch (error) {
        if (isApiForbidden(error)) {
          this.status = 'forbidden'
        }
        this.errorMessage = toApiErrorMessage(error)
        throw error
      } finally {
        this.saving = false
      }
    },

    async approveDriveInvitation(tenantSlug: string, invitationPublicId: string) {
      this.saving = true
      this.errorMessage = ''
      try {
        await approveTenantAdminDriveApproval(tenantSlug, invitationPublicId)
        await this.loadDriveState(tenantSlug)
      } catch (error) {
        this.errorMessage = toApiErrorMessage(error)
        throw error
      } finally {
        this.saving = false
      }
    },

    async rejectDriveInvitation(tenantSlug: string, invitationPublicId: string) {
      this.saving = true
      this.errorMessage = ''
      try {
        await rejectTenantAdminDriveApproval(tenantSlug, invitationPublicId)
        await this.loadDriveState(tenantSlug)
      } catch (error) {
        this.errorMessage = toApiErrorMessage(error)
        throw error
      } finally {
        this.saving = false
      }
    },

    async repairDriveSync(tenantSlug: string) {
      this.saving = true
      this.errorMessage = ''
      try {
        this.driveSync = await repairTenantAdminDriveSync(tenantSlug)
        await this.loadDriveState(tenantSlug)
      } catch (error) {
        this.errorMessage = toApiErrorMessage(error)
        throw error
      } finally {
        this.saving = false
      }
    },
  },
})
