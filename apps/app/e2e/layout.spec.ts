// SPDX-License-Identifier: Elastic-2.0
import {
  checkAccountPlacement,
  checkLayout,
  checkLayoutCoverage,
} from '@ostendorf-cloud/ui/scripts/layout.mjs'
import type { Page } from '@playwright/test'
import { writeFileSync } from 'node:fs'
import { secureApp } from './https.ts'
import { settingsGroups } from '../app/utils/settings-groups.ts'
import { apiOrigin, expect, signIn, test } from './fixtures.ts'

const tabs = ['general', 'business', 'accounts', 'members', 'tokens', 'mail', 'import', 'data']

// The shared check sets the viewport itself, including the phone width.
test('every page and settings tab fits in both themes', async ({ page, context, request, baseURL }, info) => {
  test.setTimeout(process.env.LAYOUT_PICTURES ? 1_800_000 : 600_000)
  const locale = info.project.name === 'phone' ? 'de-DE' : 'en-US'
  const errors: string[] = []
  page.on('response', (response) => {
    if (response.status() >= 400 && !(response.status() === 401 && !page.url().includes('/businesses/')))
      errors.push(response.status() + ' ' + new URL(response.url()).pathname)
  })
  const ids = await (await request.post(apiOrigin + '/__mock/layout')).json()
  const base = '/' + locale + '/businesses/' + ids.business
  const prefix = 'businesses/[businessId]/'
  const routes: Record<string, string> = {
    'index.vue': '/' + locale,
    'sign-in.vue': '/' + locale + '/sign-in',
    [prefix + 'index.vue']: base,
    'account/index.vue': '/' + locale + '/account',
    'account/delete.vue': '/account/delete',
    'account/confirm-email.vue': '/account/confirm-email',
  }
  for (const path of [
    'assets',
    'assets/new',
    'bank',
    'bank/connection',
    'customers',
    'customers/new',
    'expenses',
    'expenses/new',
    'import-pdfs',
    'invoices',
    'invoices/new',
    'other-income',
    'other-income/new',
    'quotes',
    'quotes/new',
    'settings',
  ]) {
    const index = !path.includes('/') && !['import-pdfs', 'settings'].includes(path)
    routes[prefix + path + (index ? '/index' : '') + '.vue'] = base + '/' + path
  }
  for (const [area, param, value] of [
    ['assets', 'assetId', ids.asset],
    ['bank', 'transactionId', ids.transaction],
    ['bookings', 'bookingId', ids.booking],
    ['customers', 'customerId', ids.customer],
    ['invoices', 'invoiceId', ids.invoice],
    ['quotes', 'quoteId', ids.quote],
    ['tax-years', 'year', '2026'],
  ] as const) {
    expect(value).toBeTruthy()
    routes[prefix + area + '/[' + param + '].vue'] = base + '/' + area + '/' + value
  }
  const settings = base + '/settings'
  const urls = Object.values(routes)
    .filter((path) => path !== settings)
    .map((path) => (path.startsWith('/account/') ? path + '#' + 'A'.repeat(43) : path))
  const tabUrls = tabs.map((tab) => settings + '?tab=' + tab)
  urls.push(...tabUrls)
  expect(tabUrls.map((url) => new URL(url, 'http://localhost').searchParams.get('tab'))).toEqual(
    settingsGroups('owner', true).map((group) => group.id),
  )
  const callback = '/account/return'
  checkLayoutCoverage('app/pages', [...urls, callback], {
    routes,
    exceptions: {
      [prefix + 'tax-years/index.vue']:
        'The year chooser always redirects to the last complete year in Berlin.',
    },
  })
  await page.route('**/v1/accounts/current/api-keys**', (route) =>
    route.fulfill({
      json: {
        items: [
          {
            id: crypto.randomUUID(),
            scope: 'quote-handover:' + ids.business,
            name: 'Casecount',
            created_at: '2026-03-01T10:00:00Z',
            updated_at: '2026-03-01T10:00:00Z',
          },
        ],
      },
    }),
  )
  await page.route('**/mail-settings', (route) =>
    route.fulfill({
      json: {
        enabled: true,
        configured: true,
        host: 'smtp.example.org',
        port: 587,
        encryption: 'starttls',
        sender: 'shop@example.org',
        username: 'shop',
        sender_name: 'Studio',
        reply_to: '',
        bcc: '',
      },
    }),
  )
  await page.route('**/mail-templates/**', (route) =>
    route.fulfill({ json: { subject: 'Invoice', body: 'Hello' } }),
  )
  const pictures = process.env.LAYOUT_PICTURES
  const failures: string[] = []
  const signInPath = routes['sign-in.vue']!
  async function panels(p: Page) {
    const triggers = p.locator('[data-ui-account-page] [data-ui-detail-trigger]')
    const visited = []
    for (const trigger of await triggers.all()) {
      await trigger.press((await trigger.getAttribute('role')) === 'switch' ? 'Space' : 'Enter')
      await expect(p.locator('[data-ui-account-panel]')).toBeVisible()
      await expect(p).toHaveURL(/panel=/)
      const panel = new URL(p.url()).searchParams.get('panel')
      visited.push(panel)
      if (panel === 'export') await expect(p.locator('[data-ui-account-part="export"]')).toBeVisible()
      await checkAccountPlacement(p)
      await p.goBack()
      await expect(trigger).toBeFocused()
      await expect(p.getByRole('dialog')).toHaveCount(0)
    }
    expect(visited).toEqual([
      'profile',
      'passkeys',
      'password',
      'second-factor',
      'linked-sign-ins',
      'export',
      'delete',
    ])
  }
  const widths = [390, 1440, 1920, 2560]
  async function capture(p: Page, name: string, theme: string) {
    if (!pictures) return
    for (const width of widths) {
      await p.setViewportSize({ width, height: 1000 })
      await p.screenshot({
        path: pictures + '/' + locale + '-' + name + '-' + theme + '-' + width + '.png',
        animations: 'disabled',
      })
    }
    await p.setViewportSize({ width: 390, height: 900 })
  }
  function nameOf(url: string) {
    const tab = url.split('?tab=')[1]
    if (tab) return 'settings-' + tab
    const file = Object.keys(routes).find((key) => routes[key] === url.split('#')[0])!
    if (file === prefix + 'index.vue') return 'overview'
    return file
      .replace(prefix, '')
      .replace(/\.vue$/, '')
      .replace(/\/index$/, '')
      .replace(/\[.*\]/, 'detail')
      .replaceAll('/', '-')
  }
  async function loaded(p: Page, url: string) {
    const main = p.getByRole('main')
    const name = nameOf(url)
    const fixture: Record<string, string> = {
      index: 'Example Studio',
      overview: 'Max Mustermann',
      'sign-in': 'Example ID',
      account: 'demo@example.com',
      'account-delete': 'other@example.com',
      assets: 'Laptop',
      'assets-detail': 'Laptop',
      bank: 'demo.xml',
      'bank-detail': 'Testbäckerei',
      customers: 'Beispiel GmbH',
      'customers-detail': 'Beispiel GmbH',
      expenses: 'Studio',
      'bookings-detail': 'Studio',
      'other-income': 'Workshop',
      invoices: 'Beispiel GmbH',
      quotes: 'Beispiel GmbH',
      'settings-accounts': 'Studio',
      'settings-members': 'demo@example.com',
    }
    const selector: Record<string, string> = {
      'account-confirm-email': 'button',
      'assets-new': 'form select',
      'customers-new': 'form input',
      'bank-connection': '[role=note]',
      'import-pdfs': 'input[type=file]',
      'expenses-new': 'form select',
      'other-income-new': 'form select',
      'tax-years-detail': '#asset-schedule',
      'settings-general': '#notifications [role=status]',
      'settings-import': '#import input[type=file]',
      'settings-data': '#business-export button',
    }
    if (name === 'settings-tokens')
      return expect(main.locator('#tokens li').first()).toContainText('Casecount')
    if (fixture[name])
      return expect(url.includes('?tab=') ? main.locator('#' + url.split('?tab=')[1]) : main).toContainText(
        fixture[name],
      )
    if (selector[name]) return expect(main.locator(selector[name]).first()).toBeVisible()
    if (name === 'settings-mail') {
      await expect(main.locator('#mail textarea').first()).toHaveValue('Hello')
      return expect(main.locator('#mail input').first()).toHaveValue('smtp.example.org')
    }
    if (name === 'settings-business')
      return expect(main.locator('#business input:not([type=file])').first()).toHaveValue('Example Studio')
    if (name === 'invoices-new' || name === 'quotes-new')
      return expect(main.locator('select').first()).toContainText('Beispiel GmbH')
    if (name === 'invoices-detail' || name === 'quotes-detail')
      return expect(main.locator('select').first()).toHaveValue(ids.customer)
    throw new Error('Missing layout fixture for ' + name)
  }
  async function measure(path: string) {
    errors.length = 0
    let current = path
    let mode = ''
    try {
      await checkLayout(page, [path], async (p, url, theme) => {
        current = url
        mode = theme
        const main = p.getByRole('main')
        await expect(main.getByRole('heading', { level: 1 }).first()).toBeVisible({ timeout: 15000 })
        const tab = url.split('?tab=')[1]
        if (tab) {
          await expect(main.locator('nav a[aria-current=page]')).toHaveAttribute(
            'href',
            new RegExp('tab=' + tab + '$'),
          )
          await expect(
            main.locator(
              '#' + (tab === 'data' ? 'business-export' : tab === 'general' ? 'notifications' : tab),
            ),
          ).toBeVisible()
          if (tab === 'mail') await expect(main.locator('textarea').first()).toBeVisible()
        }
        await p.waitForLoadState('networkidle')
        await expect(main.locator('[aria-busy=true]')).toHaveCount(0)
        expect(new URL(p.url()).pathname).toBe(url.split(/[?#]/)[0])
        if (url.startsWith(base) || url === routes['account/index.vue']) await checkAccountPlacement(p)
        expect(errors, url).toEqual([])
        await loaded(p, url)
        await capture(p, nameOf(url), theme)
      })
      if (path === routes['account/index.vue']) await panels(page)
    } catch (error) {
      const finding = String(error).match(/(\/\S+) (390|1280|1920|2560)px (light|dark)/)
      if (finding) {
        current = finding[1]!
        mode = finding[3]!
        await page.emulateMedia({ colorScheme: mode === 'dark' ? 'dark' : 'light' })
        await page.setViewportSize({ width: Number(finding[2]), height: 900 })
        await page.goto(current, { waitUntil: 'networkidle' })
      }
      const label = [locale, nameOf(current), mode, page.viewportSize()?.width]
        .filter((v) => v !== undefined)
        .join('-')
      await page.screenshot({ path: info.outputPath(label + '.png'), animations: 'disabled' })
      failures.push(current.split('#')[0] + ' ' + label + ' ' + String(error))
    }
  }
  await measure(signInPath)
  await signIn(context)
  await request.post(apiOrigin + '/__mock/account?otherPending')
  const year =
    Number(new Intl.DateTimeFormat('en', { timeZone: 'Europe/Berlin', year: 'numeric' }).format(new Date())) -
    1
  await page.goto(base + '/tax-years')
  await expect(page).toHaveURL(base + '/tax-years/' + year)
  await page.goto('/account/return')
  await expect(page).toHaveURL(/\/(en-US|de-DE)\/?$/)
  for (const path of urls) if (path !== signInPath) await measure(path)
  if (pictures) {
    const business = settings + '?tab=business'
    for (const theme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: theme, reducedMotion: 'reduce' })
      await page.goto(business)
      const input = page.getByLabel(locale === 'en-US' ? 'Legal name' : 'Name des Unternehmens', {
        exact: true,
      })
      const name = 'Studio ' + (theme === 'light' ? 'One' : 'Two')
      await input.fill(name)
      const saved = page.waitForResponse(
        (r) => r.request().method() === 'PUT' && r.url().endsWith(ids.business),
      )
      await input.blur()
      expect((await saved).ok()).toBe(true)
      await page.reload()
      await expect(input).toHaveValue(name)
      await capture(page, 'reload', theme)
      for (const width of widths) {
        await page.setViewportSize({ width, height: 1000 })
        if (width === 390)
          await page
            .getByRole('button', {
              name: locale === 'en-US' ? 'Toggle the sidebar' : 'Seitenleiste umschalten',
            })
            .click()
        await page.getByRole('button', { name: /demo@example.com/i }).click()
        await expect(page.getByRole('menu')).toBeVisible()
        await page.screenshot({
          path: pictures + '/' + locale + '-menu-' + theme + '-' + width + '.png',
          animations: 'disabled',
        })
        await page.keyboard.press('Escape')
        if (width === 390) await page.keyboard.press('Escape')
      }
    }
  }
  await secureApp(baseURL!, async (secure) => {
    await request.post(apiOrigin + '/__mock/account?solo')
    const provider = secure.getByRole('button', {
      name: locale === 'en-US' ? 'Sign in with Example ID' : 'Mit Example ID anmelden',
      exact: true,
    })
    await secure.goto(signInPath)
    await provider.click()
    await expect(secure).toHaveURL(new RegExp('/' + locale + '/?$'))
    for (const state of ['delete', 'factor']) {
      if (state === 'factor') {
        await secure.context().clearCookies({ name: '__Host-solobill_session' })
        await request.post(apiOrigin + '/__mock/account?totp')
      }
      const start = state === 'factor' ? signInPath : routes['account/index.vue'] + '?panel=delete'
      async function openCallback(p: Page) {
        if (state === 'factor') {
          await provider.click()
          await expect(
            p.getByRole('heading', {
              name: locale === 'en-US' ? 'Finish sign-in' : 'Anmeldung abschließen',
            }),
          ).toBeVisible()
        } else {
          await p
            .getByRole('button', {
              name: locale === 'en-US' ? 'Delete account' : 'Konto löschen',
              exact: true,
            })
            .click()
          await p.getByRole('dialog').getByRole('checkbox').check()
          await p
            .getByRole('dialog')
            .getByRole('button', {
              name: locale === 'en-US' ? 'Delete account' : 'Konto löschen',
              exact: true,
            })
            .click()
          await provider.click()
          await expect(p.getByRole('dialog').getByRole('checkbox')).toBeVisible()
        }
        await expect(p).toHaveURL(callback)
      }
      try {
        await checkLayout(secure, [start], async (p, _, theme) => {
          await openCallback(p)
          await capture(p, 'return-' + state, theme)
        })
      } catch (error) {
        const message = error instanceof Error ? error.message : String(error)
        const findings = message.split('\n').filter((line) => line.startsWith(start + ' '))
        if (!findings.length) {
          await secure.screenshot({ path: info.outputPath(locale + '-return-' + state + '-setup.png') })
          throw error
        }
        const captured = new Set<string>()
        for (const line of findings) {
          const match = line.slice(start.length).match(/^ (\d+)px (light|dark) /)
          if (!match) throw error
          const width = Number(match[1])
          const mode = match[2] === 'dark' ? 'dark' : 'light'
          failures.push(callback + ' ' + state + line.slice(start.length))
          const file = [locale, 'return', state, mode, width].join('-') + '.png'
          if (captured.has(file)) continue
          captured.add(file)
          await secure.emulateMedia({ colorScheme: mode, reducedMotion: 'reduce' })
          await secure.setViewportSize({ width: 390, height: 900 })
          await secure.goto(start)
          await openCallback(secure)
          await secure.setViewportSize({ width, height: 900 })
          await secure.screenshot({
            path: info.outputPath(file),
            animations: 'disabled',
          })
        }
      }
    }
  })

  if (pictures) {
    const names = [...urls.map(nameOf), 'return-delete', 'return-factor', 'menu', 'reload']
    const rows = names.map((name) => {
      const themes = ['light', 'dark'].map((theme) => {
        const shots = widths.map((width) => {
          const file = locale + '-' + name + '-' + theme + '-' + width + '.png'
          return `<a href="${file}"><img loading="lazy" width="24%" alt="${file}" src="${file}"></a>`
        })
        return `<div>${shots.join('')}</div>`
      })
      return `<h2 id="${name}">${name}</h2>${themes.join('')}`
    })
    writeFileSync(
      pictures + '/' + locale + '.html',
      `<!doctype html><meta charset="utf-8"><title>Solobill ${locale}</title><h1>Solobill ${locale}</h1><p>Light and dark · ${widths.join(' / ')} px</p>${rows.join('')}`,
    )
  }
  if (failures.length) throw new Error(failures.join('\n'))
})
