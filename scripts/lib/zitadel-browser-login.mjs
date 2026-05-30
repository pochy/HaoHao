import { createRequire } from 'node:module'
import fs from 'node:fs'

const require = createRequire(import.meta.url)

export function defaultBrowserExecutable() {
  return ['/usr/bin/google-chrome', '/usr/bin/google-chrome-stable', '/usr/bin/chromium', '/usr/bin/chromium-browser']
    .find((item) => fs.existsSync(item))
}

export async function loginWithZitadelBrowser({
  authBaseURL,
  frontendURL,
  email,
  password,
  headless = true,
  browserExecutable = defaultBrowserExecutable(),
  returnTo = '/',
}) {
  let chromium
  try {
    chromium = require('../../frontend/node_modules/playwright').chromium
  } catch (error) {
    throw new Error(`Zitadel smoke login requires frontend Playwright dependencies. Run npm --prefix frontend install first. ${error.message}`)
  }

  const authOrigin = new URL(authBaseURL).origin
  const successOrigins = new Set([authOrigin, new URL(frontendURL ?? authBaseURL).origin])
  const browser = await chromium.launch({
    headless,
    ...(browserExecutable ? { executablePath: browserExecutable } : {}),
    args: ['--no-sandbox'],
  })
  const context = await browser.newContext({ baseURL: authBaseURL })
  const page = await context.newPage()
  try {
    await page.goto(`${authBaseURL}/api/v1/auth/login?returnTo=${encodeURIComponent(returnTo)}`, { waitUntil: 'domcontentloaded' })
    if (new URL(page.url()).origin !== authOrigin) {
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
      await fillFirstVisible(page, [
        'input[name="password"]',
        'input[autocomplete="current-password"]',
        'input[type="password"]',
      ], password)
      await page.keyboard.press('Enter')
      await page.waitForURL((url) => successOrigins.has(url.origin), { timeout: 30_000 })
    }

    const cookies = await context.cookies(authBaseURL)
    if (!cookies.some((cookie) => cookie.name === 'SESSION_ID')) {
      throw new Error(`Zitadel login did not set SESSION_ID. authBaseURL=${authBaseURL}`)
    }
    return cookies
  } finally {
    await browser.close()
  }
}

export function browserCookiesToMap(browserCookies) {
  const cookies = new Map()
  for (const cookie of browserCookies) {
    if (cookie.name && cookie.value) {
      cookies.set(cookie.name, cookie.value)
    }
  }
  return cookies
}

async function fillFirstVisible(page, selectors, value) {
  await page.waitForSelector(selectors.join(', '), { state: 'visible', timeout: 15_000 }).catch(() => {})
  for (const selector of selectors) {
    const locator = page.locator(selector).first()
    if (await locator.isVisible().catch(() => false)) {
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
  throw new Error(`no visible input found for selectors: ${selectors.join(', ')} at ${page.url()}`)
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
  for (const selector of ['button[type="submit"]', 'input[type="submit"]', 'button']) {
    const locator = page.locator(selector).first()
    if (await locator.isVisible({ timeout: 1000 }).catch(() => false)) {
      await locator.click()
      return
    }
  }
}
