// SPDX-License-Identifier: Elastic-2.0
import {
  checkAccountPlacement,
  checkLayout,
  checkLayoutCoverage,
} from '@ostendorf-cloud/ui/scripts/layout.mjs'
import { settingsGroups } from '../app/utils/settings-groups.ts'
import { apiOrigin, expect, signIn, test } from './fixtures.ts'

const tabs = ['general', 'business', 'accounts', 'members', 'handover', 'mail', 'import', 'data']

// The shared check sets the viewport itself, including the phone width.
test('every page and settings tab fits in both themes', async ({ page, context, request }, info) => {
  test.setTimeout(process.env.LAYOUT_PICTURES ? 1_800_000 : 600_000)
  const locale = info.project.name === 'phone' ? 'de-DE' : 'en-US'
  page.on('response', (response) => {
    if (response.status() >= 400 && response.status() !== 401)
      console.warn(response.status(), new URL(response.url()).pathname)
  })
  const ids = await (await request.post(apiOrigin + '/__mock/layout')).json()
  const base = '/' + locale + '/businesses/' + ids.business
  const prefix = 'businesses/[businessId]/'
  const routes: Record<string, string> = {
    'index.vue': '/' + locale,
    'sign-in.vue': '/' + locale + '/sign-in',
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
  checkLayoutCoverage('app/pages', urls, {
    routes,
    exceptions: {
      [prefix + 'index.vue']: 'The business opens its invoices in route middleware.',
      [prefix + 'tax-years/index.vue']:
        'The year chooser always redirects to the last complete year in Berlin.',
      'account/return.vue':
        'Without a provider handoff the callback redirects to the business chooser. Provider challenges are exercised in account.spec.ts.',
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
  async function measure(path: string) {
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
        if (url.startsWith(base + '/') || url === routes['account/index.vue']) await checkAccountPlacement(p)
        if (pictures) {
          for (const width of [1440, 1920, 2560, 390]) {
            await p.setViewportSize({ width, height: 1000 })
            await p.screenshot({
              path: pictures + '/' + locale + '-' + theme + '-' + width + '-' + urls.indexOf(url) + '.png',
              animations: 'disabled',
            })
          }
        }
      })
    } catch (error) {
      const finding = String(error).match(/(\/\S+) (390|1280|1920|2560)px (light|dark)/)
      if (finding) {
        current = finding[1]!
        mode = finding[3]!
        await page.emulateMedia({ colorScheme: mode === 'dark' ? 'dark' : 'light' })
        await page.setViewportSize({ width: Number(finding[2]), height: 900 })
        await page.goto(current, { waitUntil: 'networkidle' })
      }
      const label = [
        locale,
        urls.indexOf(current),
        current.split('?tab=')[1],
        mode,
        page.viewportSize()?.width,
      ]
        .filter((v) => v !== undefined)
        .join('-')
      await page.screenshot({ path: info.outputPath(label + '.png'), animations: 'disabled' })
      failures.push(label + ' ' + String(error))
    }
  }
  await measure(signInPath)
  await signIn(context)
  await request.post(apiOrigin + '/__mock/account?otherPending')
  await page.goto(base)
  await expect(page).toHaveURL(base + '/invoices')
  const year =
    Number(new Intl.DateTimeFormat('en', { timeZone: 'Europe/Berlin', year: 'numeric' }).format(new Date())) -
    1
  await page.goto(base + '/tax-years')
  await expect(page).toHaveURL(base + '/tax-years/' + year)
  await page.goto('/account/return')
  await expect(page).toHaveURL(/\/(en-US|de-DE)\/?$/)
  for (const path of urls) if (path !== signInPath) await measure(path)
  if (failures.length) throw new Error(failures.join('\n'))
})
