#!/usr/bin/env node
import { createRequire } from 'node:module'
import { execFileSync } from 'node:child_process'
import crypto from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const require = createRequire(import.meta.url)
const { chromium } = require('../frontend/node_modules/playwright')

// The browser must use the public app origin so Zitadel redirects and cookies
// match the real deployment path. API calls may target a temporary backend port
// during debugging, so keep the two URLs separate.
const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const devCredentials = readEnvFile(path.join(rootDir, '.dev', 'credentials.env'))
const baseURL = (process.env.HAOHAO_IAM_SCENARIO_BASE_URL ?? process.env.HAOHAO_BASE_URL ?? 'http://haohao.local').replace(/\/+$/, '')
const apiBaseURL = (process.env.HAOHAO_IAM_SCENARIO_API_BASE_URL ?? baseURL).replace(/\/+$/, '')
const runId = process.env.HAOHAO_IAM_SCENARIO_RUN_ID ?? `iam-scenario-${Date.now()}-${process.pid}`
const password = process.env.HAOHAO_IAM_SCENARIO_PASSWORD ?? 'Password1!'
const superadminEmail = process.env.HAOHAO_IAM_SCENARIO_SUPERADMIN_EMAIL ?? devCredentials.DEV_SUPERADMIN_EMAIL ?? 'superadmin@haohao.local'
const superadminPassword = process.env.HAOHAO_IAM_SCENARIO_SUPERADMIN_PASSWORD ?? devCredentials.DEV_SUPERADMIN_PASSWORD
const headless = process.env.HAOHAO_IAM_SCENARIO_HEADLESS !== '0'
const browserExecutable = process.env.HAOHAO_IAM_SCENARIO_BROWSER_PATH
  ?? ['/usr/bin/google-chrome', '/usr/bin/google-chrome-stable', '/usr/bin/chromium', '/usr/bin/chromium-browser'].find((item) => fs.existsSync(item))
const cleanupOnly = process.env.HAOHAO_IAM_SCENARIO_CLEANUP_ONLY === '1'
const skipCleanup = process.env.HAOHAO_IAM_SCENARIO_SKIP_CLEANUP === '1'
const allowBootstrapFallback = process.env.HAOHAO_IAM_SCENARIO_BOOTSTRAP_FALLBACK !== '0'
const diagnosticsEnabled = process.env.HAOHAO_IAM_SCENARIO_DIAGNOSTICS !== '0'
const diagnosticsDir = process.env.HAOHAO_IAM_SCENARIO_DIAGNOSTICS_DIR
  ?? path.join(rootDir, '.dev', 'diagnostics', 'iam-scenario', runId.replace(/[^A-Za-z0-9_.-]/g, '_'))

if (!superadminPassword) {
  throw new Error('superadmin password is missing. Run scripts/setup-dev-env.sh first or set HAOHAO_IAM_SCENARIO_SUPERADMIN_PASSWORD.')
}

const tenants = [
  { slug: 'test-a', displayName: 'TEST_A' },
  { slug: 'test-b', displayName: 'TEST_B' },
  { slug: 'test-c', displayName: 'TEST_C' },
]

const groupDefs = [
  { key: 'sales', groupType: 'org', name: 'org.sales', displayName: '営業部' },
  { key: 'admin', groupType: 'org', name: 'org.admin', displayName: '管理部' },
  { key: 'engineering', groupType: 'org', name: 'org.engineering', displayName: '開発部' },
  { key: 'onboarding', groupType: 'org', name: 'org.onboarding', displayName: '導入部' },
  { key: 'q4Migration', groupType: 'collaboration', name: 'project.q4-migration', displayName: 'Q4 Migration' },
  { key: 'contractorReviewers', groupType: 'access', name: 'external.partner.import-reviewers', displayName: 'Partner Import Reviewers' },
  { key: 'pipelineOwners', groupType: 'access', name: 'pipeline.owners', displayName: 'Pipeline Owners' },
  { key: 'permissionRegression', groupType: 'access', name: 'access.effective-permission-regression', displayName: 'jjj' },
]
const roleNamePrefix = 'Customer Import Review Role'

const usersByTenant = Object.fromEntries(tenants.map((tenant) => [tenant.slug, buildUsers(tenant.slug)]))
// Track resources created in this process so the scenario can always clean up.
// Existing scenario groups are also discovered during cleanup for interrupted runs.
const created = {
  roles: [],
  boundaries: [],
  groups: [],
  groupMembers: [],
  driveBindings: [],
  dataBindings: [],
  tenantBindings: [],
  files: [],
  folders: [],
  datasets: [],
  pipelines: [],
  tenants: tenants.map((item) => item.slug),
}

class ApiError extends Error {
  constructor(method, pathName, status, body, headers = new Headers()) {
    super(`${method} ${pathName} returned ${status}: ${typeof body === 'string' ? body : JSON.stringify(body)}`)
    this.method = method
    this.pathName = pathName
    this.status = status
    this.body = body
    this.requestId = headers.get('X-Request-ID') ?? headers.get('X-Request-Id') ?? requestIdFromBody(body)
  }
}

function readEnvFile(filePath) {
  if (!fs.existsSync(filePath)) {
    return {}
  }
  return Object.fromEntries(fs.readFileSync(filePath, 'utf8')
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith('#') && line.includes('='))
    .map((line) => {
      const separator = line.indexOf('=')
      return [line.slice(0, separator), line.slice(separator + 1)]
    }))
}

class Session {
  constructor(label, cookies = []) {
    this.label = label
    this.cookies = new Map()
    for (const cookie of cookies) {
      this.cookies.set(cookie.name, cookie.value)
    }
  }

  cookieHeader() {
    return [...this.cookies.entries()].map(([key, value]) => `${key}=${value}`).join('; ')
  }

  csrfToken() {
    return decodeURIComponent(this.cookies.get('XSRF-TOKEN') ?? '')
  }

  remember(headers) {
    const setCookies = headers.getSetCookie?.() ?? []
    for (const raw of setCookies) {
      const first = raw.split(';', 1)[0]
      const index = first.indexOf('=')
      if (index > 0) {
        this.cookies.set(first.slice(0, index), first.slice(index + 1))
      }
    }
  }

  async request(pathName, options = {}) {
    const method = options.method ?? 'GET'
    const headers = new Headers(options.headers ?? {})
    headers.set('Accept', headers.get('Accept') ?? 'application/json')
    if (this.cookies.size > 0) {
      headers.set('Cookie', this.cookieHeader())
    }
    const response = await fetch(`${apiBaseURL}${pathName}`, { ...options, headers })
    this.remember(response.headers)
    const contentType = response.headers.get('Content-Type') ?? ''
    const body = contentType.includes('application/json') ? await response.json() : await response.text()
    if (!response.ok) {
      throw new ApiError(method, pathName, response.status, body, response.headers)
    }
    return body
  }

  async json(pathName, method, body = {}, headers = {}) {
    return this.request(pathName, {
      method,
      headers: {
        'Content-Type': 'application/json',
        'X-CSRF-Token': this.csrfToken(),
        ...headers,
      },
      body: JSON.stringify(body),
    })
  }

  async expectStatus(pathName, expected, options = {}) {
    try {
      const body = await this.request(pathName, options)
      if (expected !== 200) {
        throw new Error(`${this.label}: expected ${expected} for ${pathName}, got 200: ${JSON.stringify(body)}`)
      }
      return body
    } catch (error) {
      if (error instanceof ApiError && error.status === expected) {
        return error.body
      }
      throw error
    }
  }

  async expectAnyStatus(pathName, expectedStatuses, options = {}) {
    try {
      const body = await this.request(pathName, options)
      if (!expectedStatuses.includes(200)) {
        throw new Error(`${this.label}: expected one of ${expectedStatuses.join(', ')} for ${pathName}, got 200: ${JSON.stringify(body)}`)
      }
      return body
    } catch (error) {
      if (error instanceof ApiError && expectedStatuses.includes(error.status)) {
        return error.body
      }
      throw error
    }
  }

  async selectTenant(tenantSlug) {
    await this.json('/api/v1/session/tenant', 'POST', { tenantSlug })
  }
}

function buildUsers(tenantSlug) {
  const mk = (name, displayName, role = 'tenant_user') => ({
    email: `${tenantSlug}-${name}@example.com`,
    displayName,
    role,
  })
  return {
    admin: mk('admin', `${tenantSlug} Admin`, 'tenant_admin'),
    sales1: mk('sales-01', `${tenantSlug} Sales 01`),
    sales2: mk('sales-02', `${tenantSlug} Sales 02`),
    sales3: mk('sales-03', `${tenantSlug} Sales 03`),
    admin1: mk('admin-01', `${tenantSlug} Admin Dept 01`),
    admin2: mk('admin-02', `${tenantSlug} Admin Dept 02`),
    admin3: mk('admin-03', `${tenantSlug} Admin Dept 03`),
    engineering1: mk('engineering-01', `${tenantSlug} Engineering 01`),
    engineering2: mk('engineering-02', `${tenantSlug} Engineering 02`),
    engineering3: mk('engineering-03', `${tenantSlug} Engineering 03`),
    onboarding1: mk('onboarding-01', `${tenantSlug} Onboarding 01`),
    onboarding2: mk('onboarding-02', `${tenantSlug} Onboarding 02`),
    onboarding3: mk('onboarding-03', `${tenantSlug} Onboarding 03`),
    cross: mk('sales-onboarding-01', `${tenantSlug} Sales Onboarding`),
    outsider: mk('outsider-01', `${tenantSlug} Outsider`),
    transfer: mk('transfer-01', `${tenantSlug} Transfer`),
    contractor: mk('contractor-01', `${tenantSlug} Contractor`, 'tenant_contractor'),
  }
}

function log(message) {
  console.log(`[iam-scenario] ${message}`)
}

function requestIdFromBody(body) {
  if (!body || typeof body !== 'object') return ''
  const instance = typeof body.instance === 'string' ? body.instance : ''
  const match = instance.match(/request:([^:/]+)$/)
  return match?.[1] ?? ''
}

function ensureDiagnosticsDir() {
  if (!diagnosticsEnabled) return ''
  fs.mkdirSync(diagnosticsDir, { recursive: true })
  return diagnosticsDir
}

function writeDiagnostic(name, content) {
  const dir = ensureDiagnosticsDir()
  if (!dir) return
  fs.writeFileSync(path.join(dir, name), content)
}

function appendDiagnostic(name, content) {
  const dir = ensureDiagnosticsDir()
  if (!dir) return
  fs.appendFileSync(path.join(dir, name), content)
}

function readTail(file, bytes = 64 * 1024) {
  try {
    const stat = fs.statSync(file)
    const start = Math.max(0, stat.size - bytes)
    const fd = fs.openSync(file, 'r')
    const buffer = Buffer.alloc(stat.size - start)
    fs.readSync(fd, buffer, 0, buffer.length, start)
    fs.closeSync(fd)
    return buffer.toString('utf8')
  } catch (error) {
    return `unable to read ${file}: ${error.message}\n`
  }
}

function captureCommand(name, commandName, args, options = {}) {
  try {
    const output = execFileSync(commandName, args, {
      cwd: rootDir,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'pipe'],
      ...options,
    })
    writeDiagnostic(name, output)
  } catch (error) {
    writeDiagnostic(name, [
      `$ ${commandName} ${args.join(' ')}`,
      `exit: ${error.status ?? 'unknown'}`,
      error.stdout?.toString() ?? '',
      error.stderr?.toString() ?? error.message,
      '',
    ].join('\n'))
  }
}

async function collectRuntimeDiagnostics(error) {
  if (!diagnosticsEnabled) return
  const dir = ensureDiagnosticsDir()
  writeDiagnostic('error.txt', formatError(error))
  writeDiagnostic('backend.log.tail', readTail(path.join(rootDir, '.dev', 'logs', 'backend.log')))
  writeDiagnostic('frontend.log.tail', readTail(path.join(rootDir, '.dev', 'logs', 'frontend.log')))
  captureCommand('docker-compose.ps.txt', 'docker', ['compose', 'ps'])
  captureCommand('docker-compose.logs.txt', 'docker', ['compose', 'logs', '--tail=200'])
  captureCommand('zitadel-compose.ps.txt', 'docker', ['compose', '--env-file', 'dev/zitadel/.env', '-f', 'dev/zitadel/docker-compose.yml', 'ps'])
  captureCommand('zitadel-compose.logs.txt', 'docker', ['compose', '--env-file', 'dev/zitadel/.env', '-f', 'dev/zitadel/docker-compose.yml', 'logs', '--tail=200'])
  if (error instanceof ApiError) {
    writeDiagnostic('api-error.json', `${JSON.stringify({
      method: error.method,
      path: error.pathName,
      status: error.status,
      requestId: error.requestId,
      body: error.body,
    }, null, 2)}\n`)
    if (error.requestId) {
      appendDiagnostic('notes.txt', `API request id: ${error.requestId}\n`)
    }
  }
  console.error(`[iam-scenario] diagnostics written to ${dir}`)
}

function formatError(error) {
  if (error instanceof Error) return `${error.stack ?? error.message}\n`
  return `${JSON.stringify(error, null, 2)}\n`
}

function command(script, args, env = {}) {
  execFileSync(script, args, {
    cwd: rootDir,
    stdio: 'inherit',
    env: { ...process.env, ...env },
  })
}

function isStepUp(error) {
  return error instanceof ApiError && error.status === 403 && JSON.stringify(error.body).includes('step_up')
}

function isNotFound(error) {
  return error instanceof ApiError && error.status === 404
}

async function loginWithZitadel(email, pass) {
  // This intentionally performs a real browser login against Zitadel instead of
  // minting local sessions directly. The scenario is meant to catch production
  // auth integration problems, including redirects, cookies, and CSRF handling.
  const browser = await chromium.launch({
    headless,
    ...(browserExecutable ? { executablePath: browserExecutable } : {}),
    args: ['--no-sandbox'],
  })
  const context = await browser.newContext({ baseURL })
  const page = await context.newPage()
  const consoleMessages = []
  page.on('console', (message) => {
    consoleMessages.push(`[${message.type()}] ${message.text()}`)
  })
  if (diagnosticsEnabled) {
    await context.tracing.start({ screenshots: true, snapshots: true, sources: true }).catch(() => {})
  }
  try {
    await page.goto(`${baseURL}/api/v1/auth/login?returnTo=/`, { waitUntil: 'domcontentloaded' })
    if (page.url().startsWith(`${baseURL}/`)) {
      const cookies = await context.cookies(baseURL)
      if (cookies.some((cookie) => cookie.name === 'SESSION_ID')) {
        return new Session(email, cookies)
      }
    }
    if (!await waitForAnyVisible(page, [
      'input[name="loginName"]',
      'input[name="username"]',
      'input[autocomplete="username"]',
      'input[type="email"]',
      'input[type="text"]',
    ], 10_000)) {
      throw new Error(`login name field did not appear for ${email}; url=${page.url()}; body=${(await page.locator('body').innerText()).slice(0, 1000)}`)
    }
    await fillFirstVisible(page, [
      'input[name="loginName"]',
      'input[name="username"]',
      'input[autocomplete="username"]',
      'input[type="email"]',
      'input[type="text"]',
    ], email)
    await page.keyboard.press('Enter')
    if (!await waitForAnyVisible(page, ['input[name="password"]', 'input[autocomplete="current-password"]', 'input[type="password"]'], 5000)) {
      await clickSubmit(page)
    }
    if (!await waitForAnyVisible(page, ['input[name="password"]', 'input[autocomplete="current-password"]', 'input[type="password"]'], 10_000)) {
      throw new Error(`password field did not appear for ${email}; url=${page.url()}; body=${(await page.locator('body').innerText()).slice(0, 1000)}`)
    }
    await fillFirstVisible(page, [
      'input[name="password"]',
      'input[autocomplete="current-password"]',
      'input[type="password"]',
    ], pass)
    await page.keyboard.press('Enter')
    await page.waitForURL((url) => url.origin === new URL(baseURL).origin, { timeout: 30_000 })
    const cookies = await context.cookies(baseURL)
    if (!cookies.some((cookie) => cookie.name === 'SESSION_ID')) {
      throw new Error(`Zitadel login for ${email} did not set SESSION_ID`)
    }
    return new Session(email, cookies)
  } catch (error) {
    await captureLoginDiagnostics(email, page, context, consoleMessages, error)
    throw error
  } finally {
    if (diagnosticsEnabled) {
      await context.tracing.stop({ path: path.join(ensureDiagnosticsDir(), `${safeName(email)}-trace.zip`) }).catch(() => {})
    }
    await browser.close()
  }
}

async function captureLoginDiagnostics(email, page, context, consoleMessages, error) {
  if (!diagnosticsEnabled) return
  const prefix = safeName(email)
  writeDiagnostic(`${prefix}-login-error.txt`, formatError(error))
  writeDiagnostic(`${prefix}-console.log`, `${consoleMessages.join('\n')}\n`)
  writeDiagnostic(`${prefix}-url.txt`, `${page.url()}\n`)
  await page.screenshot({ path: path.join(ensureDiagnosticsDir(), `${prefix}-screenshot.png`), fullPage: true }).catch(() => {})
  await fs.promises.writeFile(path.join(ensureDiagnosticsDir(), `${prefix}-page.html`), await page.content()).catch(() => {})
  const cookies = await context.cookies(baseURL).catch(() => [])
  writeDiagnostic(`${prefix}-cookies.json`, `${JSON.stringify(cookies.map((cookie) => ({
    name: cookie.name,
    domain: cookie.domain,
    path: cookie.path,
    expires: cookie.expires,
    httpOnly: cookie.httpOnly,
    secure: cookie.secure,
    sameSite: cookie.sameSite,
  })), null, 2)}\n`)
}

function safeName(value) {
  return String(value).replace(/[^A-Za-z0-9_.-]/g, '_')
}

async function fillFirstVisible(page, selectors, value) {
  for (const selector of selectors) {
    const locator = page.locator(selector).first()
    if (await locator.isVisible({ timeout: 3000 }).catch(() => false)) {
      await locator.click()
      await locator.fill('')
      await locator.pressSequentially(value, { delay: 5 })
      await locator.evaluate((element) => {
        element.dispatchEvent(new Event('input', { bubbles: true }))
        element.dispatchEvent(new Event('change', { bubbles: true }))
      })
      return
    }
  }
  throw new Error(`no visible input found for selectors: ${selectors.join(', ')}`)
}

async function waitForAnyVisible(page, selectors, timeout) {
  const deadline = Date.now() + timeout
  while (Date.now() < deadline) {
    for (const selector of selectors) {
      if (await page.locator(selector).first().isVisible({ timeout: 250 }).catch(() => false)) {
        return true
      }
    }
  }
  return false
}

async function clickSubmit(page) {
  const candidates = [
    'button:has-text("Next")',
    'button:has-text("Continue")',
    'button:has-text("Login")',
    'button:has-text("Sign in")',
    'button:has-text("ログイン")',
    'button[type="submit"]',
    'input[type="submit"]',
    'button',
  ]
  for (const selector of candidates) {
    const locator = page.locator(selector).first()
    if (await locator.isVisible({ timeout: 2000 }).catch(() => false)) {
      await Promise.all([
        page.waitForLoadState('domcontentloaded').catch(() => {}),
        locator.click(),
      ])
      return
    }
  }
  await page.keyboard.press('Enter')
}

async function ensureTenant(superadmin, tenant) {
  try {
    const existing = await superadmin.request(`/api/v1/admin/tenants/${encodeURIComponent(tenant.slug)}`)
    if (!existing.active || existing.displayName !== tenant.displayName) {
      await superadmin.json(`/api/v1/admin/tenants/${encodeURIComponent(tenant.slug)}`, 'PUT', {
        slug: tenant.slug,
        displayName: tenant.displayName,
        active: true,
      })
    }
    return
  } catch (error) {
    if (!isNotFound(error)) {
      if (isStepUp(error) && allowBootstrapFallback) {
        // Superadmin tenant writes may require step-up. In dev smoke tests we
        // fall back to the setup script so the IAM scenario can remain repeatable.
        log(`tenant ${tenant.slug} update requires step-up; using bootstrap script`)
        command('scripts/create-dev-tenant.sh', ['--slug', tenant.slug, '--display-name', tenant.displayName])
        return
      }
      throw error
    }
  }

  try {
    await superadmin.json('/api/v1/admin/tenants', 'POST', {
      slug: tenant.slug,
      displayName: tenant.displayName,
      active: true,
    })
  } catch (error) {
    if (isStepUp(error) && allowBootstrapFallback) {
      // See the update path above: step-up is validated elsewhere, while this
      // scenario needs a deterministic test tenant fixture.
      log(`tenant ${tenant.slug} create requires step-up; using bootstrap script`)
      command('scripts/create-dev-tenant.sh', ['--slug', tenant.slug, '--display-name', tenant.displayName])
      return
    }
    throw error
  }
}

function provisionUser(user, tenantSlug) {
  provisionUserRole(user, tenantSlug, user.role)
}

function provisionUserRole(user, tenantSlug, roleCode) {
  command('scripts/create-dev-zitadel-user.sh', [
    '--email', user.email,
    '--password', password,
    '--tenant', tenantSlug,
    '--role', roleCode,
    '--display-name', user.displayName,
  ])
}

async function grantTenantRole(superadmin, tenantSlug, user, roleCode) {
  await superadmin.json(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/memberships`, 'POST', {
    userEmail: user.email,
    roleCode,
  }).catch((error) => {
    if (error instanceof ApiError && error.status === 409) return
    throw error
  })
}

async function tenantUserPublicIds(adminSession, tenantSlug) {
  const detail = await adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}`)
  const entries = detail.memberships ?? []
  return Object.fromEntries(entries.map((item) => [item.email, item.userPublicId]))
}

async function ensureGroup(adminSession, tenantSlug, def) {
  const list = await adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/groups?limit=200`)
  const existing = (list.items ?? []).find((item) => item.name === def.name && item.status === 'active')
  if (existing) {
    // Reused groups must still be recorded, otherwise cleanup-only runs after a
    // previous failure would leave active IAM fixtures behind.
    if (!created.groups.some((item) => item.tenantSlug === tenantSlug && item.groupPublicId === existing.publicId)) {
      created.groups.push({ tenantSlug, groupPublicId: existing.publicId })
    }
    return existing
  }
  const group = await adminSession.json(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/groups`, 'POST', {
    groupType: def.groupType,
    name: def.name,
    displayName: def.displayName,
    description: `Scenario group ${def.name}`,
  })
  created.groups.push({ tenantSlug, groupPublicId: group.publicId })
  return group
}

async function addGroupMember(adminSession, tenantSlug, group, userPublicId, expiresAt) {
  await adminSession.json(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/groups/${encodeURIComponent(group.publicId)}/members`, 'POST', {
    userPublicId,
    ...(expiresAt ? { expiresAt } : {}),
  }).catch((error) => {
    if (error instanceof ApiError && error.status === 409) return
    throw error
  })
  created.groupMembers.push({ tenantSlug, groupPublicId: group.publicId, userPublicId })
}

async function removeGroupMember(adminSession, tenantSlug, group, userPublicId) {
  await adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/groups/${encodeURIComponent(group.publicId)}/members/${encodeURIComponent(userPublicId)}`, {
    method: 'DELETE',
    headers: { 'X-CSRF-Token': adminSession.csrfToken() },
  }).catch((error) => {
    if (error instanceof ApiError && [404, 409].includes(error.status)) return
    throw error
  })
}

async function addDriveBinding(adminSession, tenantSlug, group, resourcePublicId, roleCode, scopeType = 'drive_file') {
  const binding = await adminSession.json(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/groups/${encodeURIComponent(group.publicId)}/drive-bindings`, 'POST', {
    scopeType,
    resourcePublicId,
    roleCode,
  })
  created.driveBindings.push({ tenantSlug, groupPublicId: group.publicId, bindingPublicId: binding.publicId })
  return binding
}

async function replaceTenantRoleBindings(adminSession, tenantSlug, group, items) {
  const response = await adminSession.json(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/groups/${encodeURIComponent(group.publicId)}/bindings`, 'PUT', {
    items,
  })
  for (const binding of response.items ?? []) {
    if (!created.tenantBindings.some((item) => item.tenantSlug === tenantSlug && item.groupPublicId === group.publicId && item.bindingPublicId === binding.publicId)) {
      created.tenantBindings.push({ tenantSlug, groupPublicId: group.publicId, bindingPublicId: binding.publicId })
    }
  }
  return response.items ?? []
}

async function addDataBinding(adminSession, tenantSlug, group, scopeType, resourcePublicId, roleCode, expiresAt) {
  const binding = await adminSession.json(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/groups/${encodeURIComponent(group.publicId)}/data-access-bindings`, 'POST', {
    scopeType,
    // data_scope bindings intentionally omit resourcePublicId. Resource-scoped
    // dataset/work_table/data_pipeline bindings must provide it.
    ...(resourcePublicId ? { resourcePublicId } : {}),
    roleCode,
    ...(expiresAt ? { expiresAt } : {}),
  })
  created.dataBindings.push({ tenantSlug, groupPublicId: group.publicId, bindingPublicId: binding.publicId })
  return binding
}

async function createIamRole(adminSession, tenantSlug, body) {
  const role = await adminSession.json(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/roles`, 'POST', body)
  created.roles.push({ tenantSlug, rolePublicId: role.publicId })
  return role
}

async function createAccessBoundary(adminSession, tenantSlug, body) {
  const boundary = await adminSession.json(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/access-boundaries`, 'POST', body)
  created.boundaries.push({ tenantSlug, boundaryPublicId: boundary.publicId })
  return boundary
}

async function deleteAccessBoundary(adminSession, tenantSlug, boundaryPublicId, { ignoreErrors = false } = {}) {
  try {
    await adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/access-boundaries/${encodeURIComponent(boundaryPublicId)}`, {
      method: 'DELETE',
      headers: { 'X-CSRF-Token': adminSession.csrfToken() },
    })
    created.boundaries = created.boundaries.filter((item) => !(item.tenantSlug === tenantSlug && item.boundaryPublicId === boundaryPublicId))
  } catch (error) {
    if (ignoreErrors) {
      ignoreMissing(error)
      created.boundaries = created.boundaries.filter((item) => !(item.tenantSlug === tenantSlug && item.boundaryPublicId === boundaryPublicId))
      return
    }
    throw error
  }
}

async function getIamRole(adminSession, tenantSlug, rolePublicId) {
  return adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/roles/${encodeURIComponent(rolePublicId)}`)
}

async function listIamRoles(adminSession, tenantSlug) {
  const response = await adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/roles`)
  return response.items ?? []
}

async function archiveIamRole(adminSession, tenantSlug, rolePublicId, { ignoreErrors = false } = {}) {
  try {
    await adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/roles/${encodeURIComponent(rolePublicId)}`, {
      method: 'DELETE',
      headers: { 'X-CSRF-Token': adminSession.csrfToken() },
    })
    created.roles = created.roles.filter((item) => !(item.tenantSlug === tenantSlug && item.rolePublicId === rolePublicId))
  } catch (error) {
    if (ignoreErrors) {
      ignoreMissing(error)
      created.roles = created.roles.filter((item) => !(item.tenantSlug === tenantSlug && item.rolePublicId === rolePublicId))
      return
    }
    throw error
  }
}

async function ensureWorkspace(session) {
  const workspaces = await session.request('/api/v1/drive/workspaces?limit=100')
  const existing = (workspaces.items ?? [])[0]
  if (existing?.publicId) return existing
  return session.json('/api/v1/drive/workspaces', 'POST', {
    name: `Scenario Workspace ${runId}`,
  })
}

async function uploadFile(session, workspacePublicId, filename, contentType, body) {
  const form = new FormData()
  form.set('workspacePublicId', workspacePublicId)
  form.set('file', new Blob([body], { type: contentType }), filename)
  const file = await session.request('/api/v1/drive/files', {
    method: 'POST',
    headers: { 'X-CSRF-Token': session.csrfToken() },
    body: form,
  })
  created.files.push({ filePublicId: file.publicId })
  return file
}

async function updateDriveFileTags(session, filePublicId, tags) {
  return session.json(`/api/v1/drive/files/${encodeURIComponent(filePublicId)}`, 'PATCH', { tags })
}

async function createDataset(session, driveFilePublicId, name) {
  const dataset = await session.json('/api/v1/datasets', 'POST', {
    driveFilePublicId,
    name,
  })
  created.datasets.push({ datasetPublicId: dataset.publicId })
  return dataset
}

function node(id, stepType, label, x, y, config = {}) {
  return { id, type: 'pipelineStep', position: { x, y }, data: { stepType, label, config } }
}

function linearEdges(ids) {
  return ids.slice(0, -1).map((source, index) => ({ id: `${source}-${ids[index + 1]}`, source, target: ids[index + 1] }))
}

function pipelineGraph(filePublicId, suffix) {
  // The output node creates a work table. A user who runs this pipeline needs
  // both data_pipeline/can_run and data_scope/can_create_work_table.
  return {
    nodes: [
      node('input', 'input', 'Scenario input', 60, 120, {
        sourceKind: 'drive_file',
        inputMode: 'json',
        filePublicIds: [filePublicId],
        recordPath: '$',
        includeSourceMetadataColumns: true,
        includeRawRecord: true,
        fields: [],
      }),
      node('json_extract', 'json_extract', 'Extract fields', 340, 120, {
        sourceColumn: 'raw_record_json',
        recordPath: '$',
        includeSourceColumns: true,
        fields: [
          { column: 'id', path: 'id' },
          { column: 'name', path: 'name' },
          { column: 'amount', path: 'amount' },
          { column: 'status', path: 'status' },
        ],
      }),
      node('output', 'output', 'Scenario output', 620, 120, {
        displayName: `Scenario output ${suffix}`,
        tableName: `iam_scenario_output_${suffix}`,
        writeMode: 'replace',
        orderBy: ['id'],
      }),
    ],
    edges: linearEdges(['input', 'json_extract', 'output']),
  }
}

async function createPipeline(session, filePublicId, name) {
  const suffix = crypto.randomUUID().replaceAll('-', '_').slice(0, 16)
  const pipeline = await session.json('/api/v1/data-pipelines', 'POST', {
    name,
    description: `IAM scenario pipeline ${runId}`,
  }, { 'Idempotency-Key': crypto.randomUUID() })
  created.pipelines.push({ pipelinePublicId: pipeline.publicId })
  const version = await session.json(`/api/v1/data-pipelines/${encodeURIComponent(pipeline.publicId)}/versions`, 'POST', {
    graph: pipelineGraph(filePublicId, suffix),
  })
  const published = await session.json(`/api/v1/data-pipeline-versions/${encodeURIComponent(version.publicId)}/publish`, 'POST', {})
  return { pipeline, version: published }
}

async function requestPipelineRun(session, versionPublicId, expected = 200) {
  return session.expectStatus(`/api/v1/data-pipeline-versions/${encodeURIComponent(versionPublicId)}/runs`, expected, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'X-CSRF-Token': session.csrfToken(),
      'Idempotency-Key': crypto.randomUUID(),
    },
    body: JSON.stringify({}),
  })
}

async function expectDriveContentDenied(session, publicId) {
  return session.expectAnyStatus(`/api/v1/drive/files/${publicId}/content`, [403, 404])
}

function csv(name) {
  return [
    'id,name,amount,status',
    `1,${name} Alpha,120,ready`,
    `2,${name} Beta,240,ready`,
  ].join('\n')
}

function jsonRows(name) {
  return JSON.stringify([
    { id: '1', name: `${name} Alpha`, amount: 120, status: 'ready' },
    { id: '2', name: `${name} Beta`, amount: 240, status: 'ready' },
  ], null, 2)
}

async function cleanup(superadmin) {
  log('cleanup start')
  for (const tenant of tenants) {
    const tenantSlug = tenant.slug
    let session = superadmin
    try {
      await session.selectTenant(tenantSlug)
    } catch {
      // Continue best-effort cleanup.
    }

    const scenarioRoles = await listIamRoles(session, tenantSlug)
      .then((roles) => roles
        .filter((item) => String(item.name ?? '').startsWith(roleNamePrefix))
        .map((item) => ({ tenantSlug, rolePublicId: item.publicId })))
      .catch(() => [])
    for (const item of scenarioRoles) {
      if (!created.roles.some((existing) => existing.tenantSlug === item.tenantSlug && existing.rolePublicId === item.rolePublicId)) {
        created.roles.push(item)
      }
    }
    for (const item of [...created.roles].reverse().filter((entry) => entry.tenantSlug === tenantSlug)) {
      await archiveIamRole(session, tenantSlug, item.rolePublicId, { ignoreErrors: true })
    }

    const scenarioBoundaries = await session.request(`/api/v1/admin/tenants/${tenantSlug}/iam/access-boundaries`)
      .then((list) => (list.items ?? [])
        .filter((item) => String(item.name ?? '').startsWith(roleNamePrefix))
        .map((item) => ({ tenantSlug, boundaryPublicId: item.publicId })))
      .catch(() => [])
    for (const item of scenarioBoundaries) {
      if (!created.boundaries.some((existing) => existing.tenantSlug === item.tenantSlug && existing.boundaryPublicId === item.boundaryPublicId)) {
        created.boundaries.push(item)
      }
    }
    for (const item of [...created.boundaries].reverse().filter((entry) => entry.tenantSlug === tenantSlug)) {
      await deleteAccessBoundary(session, tenantSlug, item.boundaryPublicId, { ignoreErrors: true })
    }

    // Discover scenario groups by stable names so cleanup works after a failed
    // run, a SKIP_CLEANUP debug run, or a later cleanup-only invocation.
    const scenarioGroups = await session.request(`/api/v1/admin/tenants/${tenantSlug}/iam/groups?limit=200`)
      .then((list) => (list.items ?? [])
        .filter((item) => groupDefs.some((def) => def.name === item.name))
        .map((item) => ({ tenantSlug, groupPublicId: item.publicId })))
      .catch(() => [])
    for (const item of scenarioGroups) {
      if (!created.groups.some((existing) => existing.tenantSlug === item.tenantSlug && existing.groupPublicId === item.groupPublicId)) {
        created.groups.push(item)
      }
    }
    for (const item of scenarioGroups) {
      const bindings = await session.request(`/api/v1/admin/tenants/${tenantSlug}/iam/groups/${item.groupPublicId}/bindings`)
        .then((list) => list.items ?? [])
        .catch(() => [])
      for (const binding of bindings) {
        if (!created.tenantBindings.some((existing) => existing.tenantSlug === tenantSlug && existing.groupPublicId === item.groupPublicId && existing.bindingPublicId === binding.publicId)) {
          created.tenantBindings.push({ tenantSlug, groupPublicId: item.groupPublicId, bindingPublicId: binding.publicId })
        }
      }
    }

    for (const item of [...created.tenantBindings].reverse().filter((entry) => entry.tenantSlug === tenantSlug)) {
      await session.request(`/api/v1/admin/tenants/${tenantSlug}/iam/groups/${item.groupPublicId}/bindings/${item.bindingPublicId}`, {
        method: 'DELETE',
        headers: { 'X-CSRF-Token': session.csrfToken() },
      }).catch(ignoreMissing)
    }
    for (const item of [...created.driveBindings].reverse().filter((entry) => entry.tenantSlug === tenantSlug)) {
      await session.request(`/api/v1/admin/tenants/${tenantSlug}/iam/groups/${item.groupPublicId}/drive-bindings/${item.bindingPublicId}`, {
        method: 'DELETE',
        headers: { 'X-CSRF-Token': session.csrfToken() },
      }).catch(ignoreMissing)
    }
    for (const item of [...created.dataBindings].reverse().filter((entry) => entry.tenantSlug === tenantSlug)) {
      await session.request(`/api/v1/admin/tenants/${tenantSlug}/iam/groups/${item.groupPublicId}/data-access-bindings/${item.bindingPublicId}`, {
        method: 'DELETE',
        headers: { 'X-CSRF-Token': session.csrfToken() },
      }).catch(ignoreMissing)
    }
    for (const item of [...created.groupMembers].reverse().filter((entry) => entry.tenantSlug === tenantSlug)) {
      await session.request(`/api/v1/admin/tenants/${tenantSlug}/iam/groups/${item.groupPublicId}/members/${item.userPublicId}`, {
        method: 'DELETE',
        headers: { 'X-CSRF-Token': session.csrfToken() },
      }).catch(ignoreMissing)
    }
    for (const item of [...created.groups].reverse().filter((entry) => entry.tenantSlug === tenantSlug)) {
      await session.request(`/api/v1/admin/tenants/${tenantSlug}/iam/groups/${item.groupPublicId}`, {
        method: 'DELETE',
        headers: { 'X-CSRF-Token': session.csrfToken() },
      }).catch(ignoreMissing)
    }
    for (const item of [...created.datasets].reverse()) {
      await session.request(`/api/v1/datasets/${item.datasetPublicId}`, {
        method: 'DELETE',
        headers: { 'X-CSRF-Token': session.csrfToken() },
      }).catch(ignoreMissing)
    }
    for (const item of [...created.files].reverse()) {
      await session.request(`/api/v1/drive/files/${item.filePublicId}`, {
        method: 'DELETE',
        headers: { 'X-CSRF-Token': session.csrfToken() },
      }).catch(ignoreMissing)
    }
    await superadmin.json(`/api/v1/admin/tenants/${tenantSlug}`, 'PUT', {
      slug: tenantSlug,
      displayName: tenant.displayName,
      active: false,
    }).catch(ignoreMissingOrStepUp)
  }
  log('cleanup complete')
}

async function preflight() {
  log('preflight start')
  if (!browserExecutable) {
    throw new Error('Chrome/Chromium executable was not found. Set HAOHAO_IAM_SCENARIO_BROWSER_PATH or install a browser.')
  }
  await expectURL(`${baseURL}/healthz`, 'base health')
  await expectURL(`${apiBaseURL}/readyz`, 'api readiness')
  const settings = await fetchJSON(`${apiBaseURL}/api/v1/auth/settings`, 'auth settings')
  const mode = settings.mode ?? settings.authMode ?? settings.provider ?? ''
  if (mode !== 'zitadel') {
    throw new Error(`AUTH_MODE must be zitadel for this scenario; /api/v1/auth/settings returned ${JSON.stringify(settings)}`)
  }
  await expectURL(zitadelDiscoveryURL(), 'Zitadel discovery')
  await expectURL(openfgaHealthURL(), 'OpenFGA health')
  log('preflight ok')
}

async function expectURL(url, label) {
  const response = await fetch(url)
  if (!response.ok) {
    throw new Error(`${label} returned ${response.status} for ${url}`)
  }
}

async function fetchJSON(url, label) {
  const response = await fetch(url, { headers: { Accept: 'application/json' } })
  const text = await response.text()
  if (!response.ok) {
    throw new Error(`${label} returned ${response.status} for ${url}: ${text}`)
  }
  try {
    return JSON.parse(text)
  } catch (error) {
    throw new Error(`${label} did not return JSON for ${url}: ${text.slice(0, 500)}`)
  }
}

function zitadelDiscoveryURL() {
  const issuer = (process.env.ZITADEL_ISSUER ?? 'http://zitadel.haohao.local').replace(/\/+$/, '')
  return `${issuer}/.well-known/openid-configuration`
}

function openfgaHealthURL() {
  return `${(process.env.OPENFGA_API_URL ?? 'http://127.0.0.1:8088').replace(/\/+$/, '')}/healthz`
}

function ignoreMissing(error) {
  if (error instanceof ApiError && [400, 403, 404, 409].includes(error.status)) return
  throw error
}

function ignoreMissingOrStepUp(error) {
  if (error instanceof ApiError && [400, 403, 404, 409].includes(error.status)) return
  throw error
}

async function main() {
  log(`baseURL=${baseURL}`)
  if (apiBaseURL !== baseURL) {
    log(`apiBaseURL=${apiBaseURL}`)
  }
  if (diagnosticsEnabled) {
    log(`diagnosticsDir=${diagnosticsDir}`)
  }
  await preflight()
  const superadmin = await loginWithZitadel(superadminEmail, superadminPassword)

  if (cleanupOnly) {
    await cleanup(superadmin)
    return
  }

  try {
    await setup(superadmin)
    await runScenario(superadmin)
    log('iam business scenarios ok')
  } finally {
    if (!skipCleanup) {
      await cleanup(superadmin)
    }
  }
}

async function setup(superadmin) {
  log('ensuring tenants')
  for (const tenant of tenants) {
    await ensureTenant(superadmin, tenant)
  }

  log('provisioning Zitadel users')
  for (const tenant of tenants) {
    for (const user of Object.values(usersByTenant[tenant.slug])) {
      provisionUser(user, tenant.slug)
    }
    log(`tenant admin membership for ${tenant.slug} is provisioned by scripts/create-dev-zitadel-user.sh`)
  }

  log('granting feature tenant roles for pipeline scenarios')
  // Resource permissions alone are not enough for pipeline endpoints. These
  // users also need the feature tenant role required by the API guard.
  for (const [tenantSlug, user] of [
    ['test-a', usersByTenant['test-a'].sales1],
    ['test-a', usersByTenant['test-a'].onboarding1],
    ['test-a', usersByTenant['test-a'].engineering1],
    ['test-a', usersByTenant['test-a'].outsider],
    ['test-b', usersByTenant['test-b'].sales1],
  ]) {
    provisionUserRole(user, tenantSlug, 'data_pipeline_user')
  }
}

async function runScenario(superadmin) {
  // TEST_A owns the resources under test. TEST_B is a hostile/foreign tenant
  // used to verify that resource public IDs do not cross tenant boundaries.
  const tenantSlug = 'test-a'
  const otherTenantSlug = 'test-b'
  const users = usersByTenant[tenantSlug]
  const otherUsers = usersByTenant[otherTenantSlug]
  const admin = await loginWithZitadel(users.admin.email, password)
  await admin.selectTenant(tenantSlug)
  const salesUser = await loginWithZitadel(users.sales1.email, password)
  await salesUser.selectTenant(tenantSlug)
  const adminDeptUser = await loginWithZitadel(users.admin1.email, password)
  await adminDeptUser.selectTenant(tenantSlug)
  const engineeringUser = await loginWithZitadel(users.engineering1.email, password)
  await engineeringUser.selectTenant(tenantSlug)
  const onboardingUser = await loginWithZitadel(users.onboarding1.email, password)
  await onboardingUser.selectTenant(tenantSlug)
  const crossUser = await loginWithZitadel(users.cross.email, password)
  await crossUser.selectTenant(tenantSlug)
  const outsider = await loginWithZitadel(users.outsider.email, password)
  await outsider.selectTenant(tenantSlug)
  const contractor = await loginWithZitadel(users.contractor.email, password)
  await contractor.selectTenant(tenantSlug)
  let otherUser = await loginWithZitadel(otherUsers.sales1.email, password)
  await otherUser.selectTenant(otherTenantSlug)

  // A TEST_B user must not be able to switch into TEST_A, even before resource
  // checks are evaluated.
  await otherUser.expectAnyStatus('/api/v1/session/tenant', [401, 403], {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': otherUser.csrfToken() },
    body: JSON.stringify({ tenantSlug }),
  })
  otherUser = await loginWithZitadel(otherUsers.sales1.email, password)
  await otherUser.selectTenant(otherTenantSlug)

  const userIds = await tenantUserPublicIds(admin, tenantSlug)
  const groups = {}
  for (const def of groupDefs) {
    groups[def.key] = await ensureGroup(admin, tenantSlug, def)
  }
  await assertActionCatalog(admin, tenantSlug)

  // Model a realistic department layout with overlapping membership, a
  // contractor access group, and a dedicated pipeline owner group.
  const departmentMembers = {
    sales: [users.sales1, users.sales2, users.sales3, users.cross, users.transfer],
    admin: [users.admin1, users.admin2, users.admin3],
    engineering: [users.engineering1, users.engineering2, users.engineering3],
    onboarding: [users.onboarding1, users.onboarding2, users.onboarding3, users.cross],
    contractorReviewers: [users.contractor],
    pipelineOwners: [users.admin],
  }
  for (const [key, members] of Object.entries(departmentMembers)) {
    for (const member of members) {
      await addGroupMember(admin, tenantSlug, groups[key], userIds[member.email])
    }
  }

  // Exercise membership expiry semantics. Some APIs reject already-expired
  // memberships at write time; active expiry behavior is covered by the valid
  // temporary member.
  const expiresAt = new Date(Date.now() + 60_000).toISOString()
  await addGroupMember(admin, tenantSlug, groups.q4Migration, userIds[users.sales2.email], expiresAt)
  const expiredAt = new Date(Date.now() - 60_000).toISOString()
  await addGroupMember(admin, tenantSlug, groups.q4Migration, userIds[users.engineering2.email], expiredAt).catch((error) => {
    if (error instanceof ApiError && [400, 422].includes(error.status)) {
      log('expired membership creation rejected; expiry enforcement will be validated through active membership only')
      return
    }
    throw error
  })

  const workspace = await ensureWorkspace(salesUser)
  const salesFile = await uploadFile(salesUser, workspace.publicId, 'customer_leads.csv', 'text/csv', csv('sales'))
  const adminFile = await uploadFile(adminDeptUser, workspace.publicId, 'billing_export.csv', 'text/csv', csv('admin'))
  const engineeringFile = await uploadFile(engineeringUser, workspace.publicId, 'incident_metrics.csv', 'text/csv', csv('engineering'))
  const onboardingFile = await uploadFile(onboardingUser, workspace.publicId, 'onboarding_tasks.csv', 'text/csv', csv('onboarding'))
  const pipelineSource = await uploadFile(admin, workspace.publicId, 'lead_pipeline.json', 'application/json', jsonRows('pipeline'))

  // Baseline denial: before IAM group bindings are added, unrelated departments
  // and other tenants must not read the uploaded Drive file.
  await expectDriveContentDenied(engineeringUser, salesFile.publicId)
  await expectDriveContentDenied(otherUser, salesFile.publicId)
  await expectDriveContentDenied(admin, salesFile.publicId)
  await admin.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/drive/files/${salesFile.publicId}/metadata`)
  await admin.expectStatus(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/drive/files/${salesFile.publicId}/content`, 403)
  const breakGlassStartDenied = await admin.expectStatus(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/drive/content-access-sessions`, 403, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': admin.csrfToken() },
    body: JSON.stringify({ reason: 'IAM scenario break-glass step-up guard', reasonCategory: 'security' }),
  })
  if (!JSON.stringify(breakGlassStartDenied).includes('step_up')) {
    throw new Error(`break-glass session start did not require step-up: ${JSON.stringify(breakGlassStartDenied)}`)
  }

  // Drive sharing is expressed only through IAM group Drive bindings. There are
  // no legacy Drive group bridge tables in this scenario.
  await addDriveBinding(admin, tenantSlug, groups.sales, salesFile.publicId, 'editor')
  await addDriveBinding(admin, tenantSlug, groups.admin, salesFile.publicId, 'viewer')
  await addDriveBinding(admin, tenantSlug, groups.onboarding, salesFile.publicId, 'viewer')
  await addDriveBinding(admin, tenantSlug, groups.admin, adminFile.publicId, 'editor')
  await addDriveBinding(admin, tenantSlug, groups.sales, adminFile.publicId, 'viewer')
  await addDriveBinding(admin, tenantSlug, groups.engineering, engineeringFile.publicId, 'editor')
  await addDriveBinding(admin, tenantSlug, groups.onboarding, engineeringFile.publicId, 'viewer')
  await addDriveBinding(admin, tenantSlug, groups.onboarding, onboardingFile.publicId, 'viewer')
  await addDriveBinding(admin, tenantSlug, groups.contractorReviewers, onboardingFile.publicId, 'viewer')
  await addDriveBinding(admin, tenantSlug, groups.pipelineOwners, salesFile.publicId, 'viewer')

  await salesUser.request(`/api/v1/drive/files/${salesFile.publicId}/content`)
  await adminDeptUser.request(`/api/v1/drive/files/${salesFile.publicId}/content`)
  await onboardingUser.request(`/api/v1/drive/files/${salesFile.publicId}/content`)
  await expectDriveContentDenied(engineeringUser, salesFile.publicId)
  await contractor.request(`/api/v1/drive/files/${onboardingFile.publicId}/content`)
  await expectDriveContentDenied(contractor, salesFile.publicId)

  // Regression guard: removing a user from an IAM group must remove that
  // group's tenant roles and resource permissions from effective permissions.
  await assertGroupMembershipEffectivePermissionsCleanup({
    admin,
    tenantSlug,
    group: groups.permissionRegression,
    userSession: outsider,
    userPublicId: userIds[users.outsider.email],
    driveFilePublicId: salesFile.publicId,
  })

  // Removing and moving users between groups must immediately affect OpenFGA
  // checks for Drive file access.
  await removeGroupMember(admin, tenantSlug, groups.sales, userIds[users.sales3.email])
  const sales3 = await loginWithZitadel(users.sales3.email, password)
  await sales3.selectTenant(tenantSlug)
  await expectDriveContentDenied(sales3, salesFile.publicId)

  await removeGroupMember(admin, tenantSlug, groups.sales, userIds[users.transfer.email])
  await addGroupMember(admin, tenantSlug, groups.engineering, userIds[users.transfer.email])
  const transfer = await loginWithZitadel(users.transfer.email, password)
  await transfer.selectTenant(tenantSlug)
  await expectDriveContentDenied(transfer, salesFile.publicId)
  await transfer.request(`/api/v1/drive/files/${engineeringFile.publicId}/content`)

  // Dataset visibility uses IAM group Data Access bindings. Direct dataset
  // grants for groups are intentionally not used.
  const dataset = await createDataset(admin, salesFile.publicId, `Customer Leads ${runId}`)
  await outsider.expectStatus(`/api/v1/datasets/${dataset.publicId}`, 403)
  await addDataBinding(admin, tenantSlug, groups.admin, 'dataset', dataset.publicId, 'can_view')
  await adminDeptUser.request(`/api/v1/datasets/${dataset.publicId}`)
  await engineeringUser.expectStatus(`/api/v1/datasets/${dataset.publicId}`, 403)

  // Pipeline execution requires view + run on the pipeline and create-work-table
  // on the tenant data scope because this graph writes an output table.
  const { pipeline, version } = await createPipeline(admin, pipelineSource.publicId, `Lead Normalize ${runId}`)
  await outsider.expectStatus(`/api/v1/data-pipelines/${pipeline.publicId}`, 403)
  await addDataBinding(admin, tenantSlug, groups.sales, 'data_pipeline', pipeline.publicId, 'can_view')
  await addDataBinding(admin, tenantSlug, groups.onboarding, 'data_pipeline', pipeline.publicId, 'can_view')
  await addDataBinding(admin, tenantSlug, groups.onboarding, 'data_pipeline', pipeline.publicId, 'can_run')
  await addDataBinding(admin, tenantSlug, groups.onboarding, 'data_scope', '', 'can_create_work_table')
  await addDataBinding(admin, tenantSlug, groups.pipelineOwners, 'data_pipeline', pipeline.publicId, 'can_manage')
  await salesUser.request(`/api/v1/data-pipelines/${pipeline.publicId}`)
  await requestPipelineRun(salesUser, version.publicId, 403)
  await onboardingUser.request(`/api/v1/data-pipelines/${pipeline.publicId}`)
  await requestPipelineRun(onboardingUser, version.publicId, 200)
  await engineeringUser.expectStatus(`/api/v1/data-pipelines/${pipeline.publicId}`, 403)

  await runIamRoleScenario({
    admin,
    tenantSlug,
    groups,
    contractor,
    salesUser,
    adminDeptUser,
    salesFile,
    dataset,
    pipeline,
    version,
    contractorUserPublicId: userIds[users.contractor.email],
  })

  await crossUser.request(`/api/v1/drive/files/${salesFile.publicId}/content`)
  await crossUser.request(`/api/v1/drive/files/${onboardingFile.publicId}/content`)
  await crossUser.request(`/api/v1/drive/files/${adminFile.publicId}/content`)

  // Cross-tenant denials may be returned as 403 or hidden as 404; both protect
  // against information disclosure.
  await otherUser.expectAnyStatus(`/api/v1/datasets/${dataset.publicId}`, [403, 404])
  await otherUser.expectAnyStatus(`/api/v1/data-pipelines/${pipeline.publicId}`, [403, 404])
  await admin.expectStatus(`/api/v1/admin/tenants/${otherTenantSlug}/iam/groups`, 403)
  await admin.expectStatus(`/api/v1/admin/tenants/${tenantSlug}/iam/groups/${groups.sales.publicId}/drive-bindings`, 400, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': admin.csrfToken() },
    body: JSON.stringify({ scopeType: 'drive_file', resourcePublicId: '00000000-0000-0000-0000-000000000000', roleCode: 'viewer' }),
  }).catch((error) => {
    if (error instanceof ApiError && [403, 404, 422].includes(error.status)) return
    throw error
  })

  const search = await engineeringUser.request('/api/v1/drive/search?q=customer_leads&limit=20')
  if (JSON.stringify(search).includes(salesFile.publicId)) {
    throw new Error('permission-filtered Drive search returned sales file to engineering user')
  }

  const report = await admin.request(`/api/v1/admin/tenants/${tenantSlug}/users/${encodeURIComponent(userIds[users.admin1.email])}/effective-permissions?checkResourceType=dataset&checkResourcePublicId=${encodeURIComponent(dataset.publicId)}&checkAction=can_view`)
  const reportText = JSON.stringify(report)
  if (!reportText.includes('iam_group') || !reportText.includes('allowed')) {
    throw new Error(`effective permissions did not explain IAM group allow: ${reportText}`)
  }
}

async function assertGroupMembershipEffectivePermissionsCleanup({ admin, tenantSlug, group, userSession, userPublicId, driveFilePublicId }) {
  await replaceTenantRoleBindings(admin, tenantSlug, group, [{ roleCode: 'tenant_viewer' }])
  await addDriveBinding(admin, tenantSlug, group, driveFilePublicId, 'viewer')

  for (const iteration of [1, 2]) {
    await addGroupMember(admin, tenantSlug, group, userPublicId)

    const addedReport = await effectivePermissions(admin, tenantSlug, userPublicId)
    assertHasGroupTenantRole(addedReport, group, 'tenant_viewer', `iteration ${iteration} add`)
    assertHasGroupResourcePermission(addedReport, group, driveFilePublicId, `iteration ${iteration} add`)
    assertNoInactiveGroupPermission(addedReport, group, `iteration ${iteration} add`)
    await userSession.request(`/api/v1/drive/files/${driveFilePublicId}/content`)

    await removeGroupMember(admin, tenantSlug, group, userPublicId)
    await assertUserIsNotGroupMember(admin, tenantSlug, group, userPublicId)
    await expectDriveContentDenied(userSession, driveFilePublicId)

    const removedReport = await effectivePermissions(admin, tenantSlug, userPublicId)
    assertNoStaleGroupPermission(removedReport, group, `iteration ${iteration} remove`)
  }
}

async function runIamRoleScenario({ admin, tenantSlug, groups, contractor, salesUser, adminDeptUser, salesFile, dataset, pipeline, version, contractorUserPublicId }) {
  log('running iam role scenario')

  await expectDriveContentDenied(contractor, salesFile.publicId)
  await contractor.expectStatus(`/api/v1/datasets/${dataset.publicId}`, 403)
  await contractor.expectStatus(`/api/v1/data-pipelines/${pipeline.publicId}`, 403)
  await requestPipelineRun(contractor, version.publicId, 403)

  const roleName = `${roleNamePrefix} ${runId}`
  const roleConditionExpiresAt = new Date(Date.now() + 10 * 60_000).toISOString()
  const policies = [
    { kind: 'tenant_role', scopeType: 'tenant', roleCode: 'data_pipeline_user' },
    { kind: 'drive', scopeType: 'drive_file', resourcePublicId: salesFile.publicId, roleCode: 'viewer' },
    { kind: 'data_access', scopeType: 'dataset', resourcePublicId: dataset.publicId, roleCode: 'can_view' },
    { kind: 'data_access', scopeType: 'data_pipeline', resourcePublicId: pipeline.publicId, roleCode: 'can_view' },
    { kind: 'data_access', scopeType: 'data_pipeline', resourcePublicId: pipeline.publicId, roleCode: 'can_run', conditions: { expiresAt: roleConditionExpiresAt, allowedTriggerKinds: ['manual', 'scheduled'] } },
    { kind: 'data_access', scopeType: 'data_scope', roleCode: 'can_create_work_table' },
  ]
  const role = await createIamRole(admin, tenantSlug, {
    name: roleName,
    description: 'Temporary quarter-end customer import review access for partner reviewers and administrators.',
    groupPublicIds: [groups.contractorReviewers.publicId, groups.admin.publicId],
    policyItems: policies,
  })
  assertIamRoleDetail(role, {
    name: roleName,
    groupPublicIds: [groups.contractorReviewers.publicId, groups.admin.publicId],
    policies,
    label: 'create response',
  })

  const detail = await getIamRole(admin, tenantSlug, role.publicId)
  assertIamRoleDetail(detail, {
    name: roleName,
    groupPublicIds: [groups.contractorReviewers.publicId, groups.admin.publicId],
    policies,
    label: 'get response',
  })

  const listed = await listIamRoles(admin, tenantSlug)
  const listItem = listed.find((item) => item.publicId === role.publicId)
  if (!listItem || listItem.policyCount !== policies.length || listItem.groupCount !== 2 || listItem.status !== 'active') {
    throw new Error(`role list did not include expected active role: ${JSON.stringify({ rolePublicId: role.publicId, listed })}`)
  }

  await contractor.selectTenant(tenantSlug)
  await contractor.request(`/api/v1/drive/files/${salesFile.publicId}/content`)
  await contractor.request(`/api/v1/datasets/${dataset.publicId}`)
  await contractor.request(`/api/v1/data-pipelines/${pipeline.publicId}`)
  await requestPipelineRun(contractor, version.publicId, 200)

  const boundaries = [
    await createAccessBoundary(admin, tenantSlug, {
      name: `${roleNamePrefix} Drive Boundary ${runId}`,
      principalType: 'iam_group',
      principalPublicId: groups.contractorReviewers.publicId,
      scopeType: 'drive_file',
      resourcePublicId: salesFile.publicId,
      allowedActions: ['drive.file.view', 'drive.file.download'],
    }),
    await createAccessBoundary(admin, tenantSlug, {
      name: `${roleNamePrefix} Dataset Boundary ${runId}`,
      principalType: 'iam_group',
      principalPublicId: groups.contractorReviewers.publicId,
      scopeType: 'dataset',
      resourcePublicId: dataset.publicId,
      allowedActions: ['data.dataset.view'],
    }),
    await createAccessBoundary(admin, tenantSlug, {
      name: `${roleNamePrefix} Pipeline Boundary ${runId}`,
      principalType: 'iam_group',
      principalPublicId: groups.contractorReviewers.publicId,
      scopeType: 'data_pipeline',
      resourcePublicId: pipeline.publicId,
      allowedActions: ['data.pipeline.view'],
    }),
  ]
  const listedBoundaries = await admin.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/access-boundaries`)
  for (const boundary of boundaries) {
    if (!(listedBoundaries.items ?? []).some((item) => item.publicId === boundary.publicId && item.status === 'active')) {
      throw new Error(`access boundary list is missing active boundary ${boundary.publicId}: ${JSON.stringify(listedBoundaries)}`)
    }
  }
  await contractor.request(`/api/v1/drive/files/${salesFile.publicId}/content`)
  await contractor.request(`/api/v1/datasets/${dataset.publicId}`)
  await contractor.request(`/api/v1/data-pipelines/${pipeline.publicId}`)
  await requestPipelineRun(contractor, version.publicId, 403)
  const boundaryDenied = await effectivePermissionCheck(admin, tenantSlug, contractorUserPublicId, {
    resourceType: 'data_pipeline',
    resourcePublicId: pipeline.publicId,
    action: 'can_run',
  })
  if (boundaryDenied.check?.allowed || boundaryDenied.check?.decision !== 'denied' || boundaryDenied.check?.deniedBy !== 'boundary') {
    throw new Error(`effective permission check did not report boundary denial: ${JSON.stringify(boundaryDenied.check)}`)
  }
  if (boundaryDenied.check?.matchedActionCatalogItem?.action !== 'data.pipeline.run' || boundaryDenied.check?.boundaryDecision !== 'denied') {
    throw new Error(`effective permission check did not include Phase 14E explanation fields: ${JSON.stringify(boundaryDenied.check)}`)
  }
  await assertAccessReviewFocusValues(admin, tenantSlug)
  for (const boundary of boundaries) {
    await deleteAccessBoundary(admin, tenantSlug, boundary.publicId)
  }
  await requestPipelineRun(contractor, version.publicId, 200)

  const contractorReport = await effectivePermissions(admin, tenantSlug, contractorUserPublicId)
  assertHasGroupTenantRole(contractorReport, groups.contractorReviewers, 'data_pipeline_user', 'iam role create')
  assertHasGroupResourcePermission(contractorReport, groups.contractorReviewers, salesFile.publicId, 'iam role create')
  assertHasGroupResourcePermission(contractorReport, groups.contractorReviewers, dataset.publicId, 'iam role create')
  assertHasGroupResourcePermission(contractorReport, groups.contractorReviewers, pipeline.publicId, 'iam role create', 'can_view')
  assertHasGroupResourcePermission(contractorReport, groups.contractorReviewers, pipeline.publicId, 'iam role create', 'can_run')
  assertHasGroupResourcePermissionConditions(contractorReport, groups.contractorReviewers, pipeline.publicId, 'can_run', roleConditionExpiresAt, 'iam role create')

  await archiveIamRole(admin, tenantSlug, role.publicId)

  const afterArchiveList = await listIamRoles(admin, tenantSlug)
  if (afterArchiveList.some((item) => item.publicId === role.publicId)) {
    throw new Error(`archived role still appears in active role list: ${JSON.stringify(afterArchiveList)}`)
  }

  await contractor.selectTenant(tenantSlug)
  await adminDeptUser.selectTenant(tenantSlug)
  await expectDriveContentDenied(contractor, salesFile.publicId)
  await contractor.expectStatus(`/api/v1/datasets/${dataset.publicId}`, 403)
  await contractor.expectStatus(`/api/v1/data-pipelines/${pipeline.publicId}`, 403)
  await requestPipelineRun(contractor, version.publicId, 403)
  await adminDeptUser.request(`/api/v1/datasets/${dataset.publicId}`)

  const removedReport = await effectivePermissions(admin, tenantSlug, contractorUserPublicId)
  assertNoGroupTenantRole(removedReport, groups.contractorReviewers, 'data_pipeline_user', 'iam role archive')
  assertNoGroupResourcePermission(removedReport, groups.contractorReviewers, salesFile.publicId, 'iam role archive')
  assertNoGroupResourcePermission(removedReport, groups.contractorReviewers, dataset.publicId, 'iam role archive')
  assertNoGroupResourcePermission(removedReport, groups.contractorReviewers, pipeline.publicId, 'iam role archive')

  await runConditionalPolicyScenario({
    admin,
    tenantSlug,
    groups,
    contractor,
    salesUser,
    salesFile,
    pipeline,
    version,
    contractorUserPublicId,
  })
}

async function runConditionalPolicyScenario({ admin, tenantSlug, groups, contractor, salesUser, salesFile, pipeline, version, contractorUserPublicId }) {
  log('running conditional policy scenario')
  await salesUser.selectTenant(tenantSlug)
  await contractor.selectTenant(tenantSlug)
  await updateDriveFileTags(salesUser, salesFile.publicId, ['finance'])

  const roleName = `${roleNamePrefix} Conditions ${runId}`
  const policies = [
    { kind: 'tenant_role', scopeType: 'tenant', roleCode: 'data_pipeline_user' },
    { kind: 'drive', scopeType: 'drive_file', resourcePublicId: salesFile.publicId, roleCode: 'viewer', conditions: { resourceTags: ['finance'] } },
    { kind: 'data_access', scopeType: 'data_pipeline', resourcePublicId: pipeline.publicId, roleCode: 'can_view', conditions: { allowedClientIpCidrs: ['203.0.113.0/24'] } },
    { kind: 'data_access', scopeType: 'data_pipeline', resourcePublicId: pipeline.publicId, roleCode: 'can_run', conditions: { allowedTriggerKinds: ['scheduled'] } },
    { kind: 'data_access', scopeType: 'data_scope', roleCode: 'can_create_work_table' },
  ]
  const role = await createIamRole(admin, tenantSlug, {
    name: roleName,
    description: 'Temporary conditional policy runtime enforcement checks.',
    groupPublicIds: [groups.contractorReviewers.publicId],
    policyItems: policies,
  })
  assertIamRoleDetail(role, {
    name: roleName,
    groupPublicIds: [groups.contractorReviewers.publicId],
    policies,
    label: 'conditional role create response',
  })

  await contractor.request(`/api/v1/drive/files/${salesFile.publicId}/content`)
  await updateDriveFileTags(salesUser, salesFile.publicId, ['legal'])
  await expectDriveContentDenied(contractor, salesFile.publicId)
  await assertConditionDeniedCheck(admin, tenantSlug, contractorUserPublicId, {
    resourceType: 'drive_file',
    resourcePublicId: salesFile.publicId,
    action: 'can_download',
    expectedCondition: 'resourceTags',
  })

  await contractor.expectStatus(`/api/v1/data-pipelines/${pipeline.publicId}`, 403)
  await assertConditionDeniedCheck(admin, tenantSlug, contractorUserPublicId, {
    resourceType: 'data_pipeline',
    resourcePublicId: pipeline.publicId,
    action: 'can_view',
    expectedCondition: 'allowedClientIpCidrs',
  })

  await requestPipelineRun(contractor, version.publicId, 403)
  await assertConditionDeniedCheck(admin, tenantSlug, contractorUserPublicId, {
    resourceType: 'data_pipeline',
    resourcePublicId: pipeline.publicId,
    action: 'can_run',
    expectedCondition: 'allowedTriggerKinds',
  })

  await archiveIamRole(admin, tenantSlug, role.publicId)
  await updateDriveFileTags(salesUser, salesFile.publicId, [])
}

async function assertActionCatalog(admin, tenantSlug) {
  const catalog = await admin.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/action-catalog`)
  const items = catalog.items ?? []
  const expected = [
    { action: 'data.pipeline.run', iamBindingKind: 'data_access', iamRoleCode: 'can_run', sensitivity: 'high_risk' },
    { action: 'data.pipeline.manage_permissions', iamBindingKind: 'data_access', iamRoleCode: 'can_manage_permissions', sensitivity: 'high_risk', requiredCondition: 'step_up' },
    { action: 'data.dataset.export', iamBindingKind: 'data_access', iamRoleCode: 'can_export', directGrantAction: 'can_export', sensitivity: 'high_risk', requiredCondition: 'step_up' },
    { action: 'drive.file.download', iamBindingKind: 'drive', iamRoleCode: 'viewer', sensitivity: 'standard' },
    { action: 'data.scope.view', iamBindingKind: 'data_access', iamRoleCode: 'can_view', directGrantAction: 'can_view', sensitivity: 'standard' },
  ]
  for (const expectation of expected) {
    const item = items.find((candidate) => candidate.action === expectation.action)
    if (!item) {
      throw new Error(`action catalog missing ${expectation.action}: ${JSON.stringify(items)}`)
    }
    for (const [key, value] of Object.entries(expectation)) {
      if (key === 'action' || key === 'requiredCondition') continue
      if (item[key] !== value) {
        throw new Error(`action catalog ${expectation.action} expected ${key}=${value}; got ${JSON.stringify(item)}`)
      }
    }
    if (expectation.requiredCondition && !(item.requiredConditions ?? []).includes(expectation.requiredCondition)) {
      throw new Error(`action catalog ${expectation.action} missing required condition ${expectation.requiredCondition}: ${JSON.stringify(item)}`)
    }
  }
}

async function effectivePermissions(adminSession, tenantSlug, userPublicId) {
  return adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/users/${encodeURIComponent(userPublicId)}/effective-permissions`)
}

async function effectivePermissionCheck(adminSession, tenantSlug, userPublicId, { resourceType, resourcePublicId, action }) {
  const params = new URLSearchParams({
    checkResourceType: resourceType,
    checkResourcePublicId: resourcePublicId,
    checkAction: action,
  })
  return adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/users/${encodeURIComponent(userPublicId)}/effective-permissions?${params}`)
}

async function assertConditionDeniedCheck(adminSession, tenantSlug, userPublicId, { resourceType, resourcePublicId, action, expectedCondition }) {
  const checked = await effectivePermissionCheck(adminSession, tenantSlug, userPublicId, { resourceType, resourcePublicId, action })
  if (checked.check?.allowed || checked.check?.decision !== 'denied' || checked.check?.deniedBy !== 'condition') {
    throw new Error(`effective permission check did not report condition denial: ${JSON.stringify(checked.check)}`)
  }
  if (!(checked.check?.conditionDecisions ?? []).some((item) => item.condition === expectedCondition && item.decision === 'denied')) {
    throw new Error(`effective permission check did not include denied ${expectedCondition} condition: ${JSON.stringify(checked.check)}`)
  }
}

async function assertAccessReviewFocusValues(adminSession, tenantSlug) {
  const focusValues = ['boundary_violations', 'condition_missing', 'overbroad_grants', 'break_glass_usage']
  for (const focus of focusValues) {
    const report = await adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/governance/access-review?focus=${encodeURIComponent(focus)}&limit=5`)
    if (!report.summary || !Array.isArray(report.items)) {
      throw new Error(`access review focus ${focus} did not return report shape: ${JSON.stringify(report)}`)
    }
    if (focus === 'condition_missing' && report.items.length > 0) {
      const item = report.items[0]
      const remediation = await adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/governance/access-review/remediations/${encodeURIComponent(item.fingerprint)}?focus=condition_missing&limit=5`)
      if (remediation.fingerprint !== item.fingerprint || remediation.reviewKind !== item.reviewKind || !remediation.status) {
        throw new Error(`access review remediation did not return expected shape: ${JSON.stringify(remediation)}`)
      }
    }
  }
}

function assertIamRoleDetail(role, { name, groupPublicIds, policies, label }) {
  if (role.name !== name || role.status !== 'active' || role.trustedEntityType !== 'iam_group') {
    throw new Error(`${label}: unexpected role summary: ${JSON.stringify(role)}`)
  }
  const assignments = role.assignments ?? []
  for (const groupPublicId of groupPublicIds) {
    if (!assignments.some((assignment) => assignment.groupPublicId === groupPublicId && assignment.status === 'active')) {
      throw new Error(`${label}: missing active role assignment for ${groupPublicId}: ${JSON.stringify(assignments)}`)
    }
  }
  const actualPolicies = role.policies ?? []
  for (const policy of policies) {
    if (!actualPolicies.some((item) => (
      item.kind === policy.kind &&
      item.scopeType === normalizedPolicyScopeType(policy) &&
      item.roleCode === policy.roleCode &&
      (item.resourcePublicId ?? '') === (policy.resourcePublicId ?? '')
    ))) {
      throw new Error(`${label}: missing role policy ${JSON.stringify(policy)} from ${JSON.stringify(actualPolicies)}`)
    }
    if (policy.conditions) {
      const actual = actualPolicies.find((item) => (
        item.kind === policy.kind &&
        item.scopeType === normalizedPolicyScopeType(policy) &&
        item.roleCode === policy.roleCode &&
        (item.resourcePublicId ?? '') === (policy.resourcePublicId ?? '')
      ))
      assertPolicyConditions(actual, policy.conditions, `${label}: role policy ${policy.roleCode}`)
    }
  }
}

function normalizedPolicyScopeType(policy) {
  return policy.kind === 'tenant_role' ? 'tenant' : policy.scopeType
}

function assertHasGroupTenantRole(report, group, roleCode, label) {
  const matches = (report.tenantRoles ?? []).filter((role) => (
    role.groupPublicId === group.publicId && role.roleCode === roleCode && role.source === 'iam_group' && role.effective
  ))
  if (matches.length !== 1) {
    throw new Error(`${label}: expected exactly one effective ${roleCode} role from ${group.displayName}; got ${JSON.stringify(report.tenantRoles ?? [])}`)
  }
}

function assertNoGroupTenantRole(report, group, roleCode, label) {
  const matches = (report.tenantRoles ?? []).filter((role) => (
    role.groupPublicId === group.publicId && role.roleCode === roleCode
  ))
  if (matches.length > 0) {
    throw new Error(`${label}: stale ${roleCode} role remains from ${group.displayName}: ${JSON.stringify(matches)}`)
  }
}

function assertHasGroupResourcePermission(report, group, resourcePublicId, label, roleCode = '') {
  const matches = (report.resourcePermissions ?? []).filter((permission) => (
    permission.groupPublicId === group.publicId &&
    permission.resourcePublicId === resourcePublicId &&
    permission.source === 'iam_group' &&
    permission.effective &&
    (!roleCode || permission.roleCode === roleCode)
  ))
  if (matches.length !== 1) {
    const roleText = roleCode ? ` ${roleCode}` : ''
    throw new Error(`${label}: expected exactly one effective${roleText} resource permission from ${group.displayName}; got ${JSON.stringify(report.resourcePermissions ?? [])}`)
  }
}

function assertHasGroupResourcePermissionConditions(report, group, resourcePublicId, roleCode, expiresAt, label) {
  const permission = (report.resourcePermissions ?? []).find((item) => (
    item.groupPublicId === group.publicId &&
    item.resourcePublicId === resourcePublicId &&
    item.roleCode === roleCode &&
    item.source === 'iam_group' &&
    item.effective
  ))
  if (!permission) {
    throw new Error(`${label}: missing permission ${roleCode} for condition assertion: ${JSON.stringify(report.resourcePermissions ?? [])}`)
  }
  assertPolicyConditions(permission, { expiresAt, allowedTriggerKinds: ['manual', 'scheduled'] }, `${label}: effective permission ${roleCode}`)
}

function assertPolicyConditions(item, expected, label) {
  if (!item) {
    throw new Error(`${label}: missing item for condition assertion`)
  }
  if (expected.expiresAt) {
    if (new Date(item.expiresAt).getTime() !== new Date(expected.expiresAt).getTime()) {
      throw new Error(`${label}: expiresAt mismatch: ${JSON.stringify(item)}`)
    }
    if (new Date(item.conditions?.expiresAt).getTime() !== new Date(expected.expiresAt).getTime()) {
      throw new Error(`${label}: conditions.expiresAt mismatch: ${JSON.stringify(item)}`)
    }
  }
  for (const triggerKind of expected.allowedTriggerKinds ?? []) {
    if (!(item.conditions?.allowedTriggerKinds ?? []).includes(triggerKind)) {
      throw new Error(`${label}: missing allowedTriggerKind ${triggerKind}: ${JSON.stringify(item)}`)
    }
  }
  for (const resourceTag of expected.resourceTags ?? []) {
    if (!(item.conditions?.resourceTags ?? []).includes(resourceTag)) {
      throw new Error(`${label}: missing resourceTag ${resourceTag}: ${JSON.stringify(item)}`)
    }
  }
  for (const cidr of expected.allowedClientIpCidrs ?? []) {
    if (!(item.conditions?.allowedClientIpCidrs ?? []).includes(cidr)) {
      throw new Error(`${label}: missing allowedClientIpCidr ${cidr}: ${JSON.stringify(item)}`)
    }
  }
}

function assertNoGroupResourcePermission(report, group, resourcePublicId, label) {
  const matches = (report.resourcePermissions ?? []).filter((permission) => (
    permission.groupPublicId === group.publicId && permission.resourcePublicId === resourcePublicId
  ))
  if (matches.length > 0) {
    throw new Error(`${label}: stale resource permission remains from ${group.displayName}: ${JSON.stringify(matches)}`)
  }
}

async function assertUserIsNotGroupMember(adminSession, tenantSlug, group, userPublicId) {
  const response = await adminSession.request(`/api/v1/admin/tenants/${encodeURIComponent(tenantSlug)}/iam/groups/${encodeURIComponent(group.publicId)}/members`)
  const stillMember = (response.items ?? []).some((member) => member.userPublicId === userPublicId)
  if (stillMember) {
    throw new Error(`${group.displayName || group.name}: removed user still appears in active group members`)
  }
}

function assertNoStaleGroupPermission(report, group, label) {
  const tenantRoles = (report.tenantRoles ?? []).filter((role) => role.groupPublicId === group.publicId)
  const resourcePermissions = (report.resourcePermissions ?? []).filter((permission) => permission.groupPublicId === group.publicId)
  const reportText = JSON.stringify({ tenantRoles, resourcePermissions })
  if (tenantRoles.length > 0 || resourcePermissions.length > 0 || reportText.includes('member_removed')) {
    throw new Error(`${label}: stale permissions remain for removed group ${group.displayName}: ${reportText}`)
  }
}

function assertNoInactiveGroupPermission(report, group, label) {
  const tenantRoles = (report.tenantRoles ?? []).filter((role) => role.groupPublicId === group.publicId && !role.effective)
  const resourcePermissions = (report.resourcePermissions ?? []).filter((permission) => permission.groupPublicId === group.publicId && !permission.effective)
  if (tenantRoles.length > 0 || resourcePermissions.length > 0) {
    throw new Error(`${label}: inactive permissions were reported for active group ${group.displayName}: ${JSON.stringify({ tenantRoles, resourcePermissions })}`)
  }
}

main().catch(async (error) => {
  await collectRuntimeDiagnostics(error)
  console.error(error)
  process.exit(1)
})
