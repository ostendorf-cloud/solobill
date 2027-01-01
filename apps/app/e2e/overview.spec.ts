// SPDX-License-Identifier: Elastic-2.0

import type { Page } from '@playwright/test'
import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

const today = '2026-12-31'
let ids: Record<string, string>
let base: string
test.beforeEach(async ({ page, context, request }) => {
  await page.clock.setFixedTime(new Date(`${today}T12:00:00+01:00`))
  ids = await (await request.post(`${apiOrigin}/__mock/demo?today=${today}`)).json()
  base = `businesses/${ids.business}`
  await signIn(context)
})

const narrow = (page: Page) => page.viewportSize()!.width < 768
async function openMenu(page: Page, german = false) {
  if (narrow(page))
    await page
      .getByRole('button', { name: german ? 'Seitenleiste umschalten' : 'Toggle the sidebar' })
      .click()
}
const row = (page: Page, id: string) => page.locator(`[data-invoice="${id}"]`)

/** What the page sends that changes something. */
function writes(page: Page) {
  const calls: string[] = []
  page.on('request', (request) => {
    if (request.method() !== 'GET' && request.url().includes('/v1/')) calls.push(request.url())
  })
  return calls
}

test('the overview shows how the business stands and what is to do', async ({ page }) => {
  await page.goto(`/de-DE/${base}`)
  const main = page.getByRole('main')
  await expect(page.getByRole('heading', { level: 1, name: 'Übersicht' })).toBeVisible()
  await expect(main).toContainText('4 Dinge sind zu tun')
  for (const text of [/Offen\s*7\.000,18\s€\s*3 Rechnungen/, /2\.430,58\s€\s*1 Rechnung, seit 17 Tagen/])
    await expect(main).toContainText(text)
  await expect(main).toContainText(/Einnahmen 2026\s*48\.310,00\s€/)
  await expect(main).toContainText(/Ausgaben 2026\s*9\.842,17\s€/)
  const tasks = main.getByRole('listitem')
  await expect(tasks).toHaveText([
    /4\.284,00\s€ von Beispiel GmbH\s*Passt zu RE-20260002\s*Zuordnen/,
    /89,00\s€ an Muster Software\s*Noch keine Ausgabe dazu\s*Ausgabe anlegen/,
    /RE-20260003 ist seit 17 Tagen fällig\s*Muster & Partner, 2\.430,58\s€\s*Rechnung ansehen/,
    /2 Rechnungen sind noch Entwürfe\s*Testbäckerei Mustermann, Beispiel GmbH\s*Entwürfe ansehen/,
  ])
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Als Tabelle anzeigen' }).click()
  const table = page.getByRole('table')
  await expect(table.getByRole('row').nth(1)).toHaveText(/Q1\s*9\.636,00\s€\s*1\.999,17\s€/)
  await expectAccessible(page)

  await page.getByRole('link', { name: /^Steuerjahr 2025/ }).click()
  await expect(page).toHaveURL(/\/tax-years\/2025$/)
})

/** Answers the overview with 250 tasks in two pages and returns the cursors that were asked for. */
async function routeManyTasks(page: Page) {
  const cursors: string[] = []
  await page.route(/\/v1\/businesses\/[^/]+\/overview(\?.*)?$/, async (route) => {
    const cursor = new URL(route.request().url()).searchParams.get('cursor') ?? ''
    cursors.push(cursor)
    const answer = await route.fetch()
    const overview = await answer.json()
    const task = overview.items.find((item: { kind: string }) => item.kind === 'overdue_invoice')
    const first = Number(cursor)
    const items = Array.from({ length: Math.min(200, 250 - first) }, (_, n) => ({
      ...task,
      invoice: { ...task.invoice, id: `invoice-${first + n}`, number: `RE-${first + n}` },
    }))
    const next = first + items.length
    await route.fulfill({
      response: answer,
      json: { ...overview, task_count: 250, items, next_cursor: next < 250 ? String(next) : '' },
    })
  })
  return cursors
}

test('more tasks load only when the person asks for them', async ({ page }) => {
  const cursors = await routeManyTasks(page)
  await page.goto(`/en-US/${base}`)
  const main = page.getByRole('main')
  const tasks = main.getByRole('listitem')
  await expect(main).toContainText('250 things to do')
  await expect(tasks).toHaveCount(10)
  await main.getByRole('button', { name: 'Show 190 more' }).click()
  await expect(tasks).toHaveCount(200)
  // The menu and the overview have read one page together.
  expect(cursors).toEqual([''])
  await main.getByRole('button', { name: 'Show 50 more' }).click()
  await expect(tasks).toHaveCount(250)
  await expect(tasks.last()).toContainText('RE-249')
  await expect(main.getByRole('button', { name: /^Show \d+ more$/ })).toHaveCount(0)
  expect(cursors).toEqual(['', '200'])
})

test('the overview and the panel fit at 360 pixels and with large text', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.setViewportSize({ width: 360, height: 740 })
  for (const path of [base, `${base}/invoices`, `${base}/invoices?invoice=${ids.invoice}`]) {
    await page.goto(`/de-DE/${path}`)
    await expect(page.getByText(/2\.430,58/).first()).toBeVisible()
    for (const size of ['100%', '200%']) {
      await page.evaluate((value) => (document.documentElement.style.fontSize = value), size)
      const frame = path.includes('?') ? page.getByRole('dialog') : page.getByRole('main')
      await expect
        .poll(() => frame.evaluate((node) => Math.max(node.scrollWidth - node.clientWidth, 0)), {
          message: `${path} at ${size}`,
        })
        .toBe(0)
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(360)
    }
  }
})

test('the menu has groups, counts, and only pages of the business', async ({ page }) => {
  await page.goto(`/en-US/${base}`)
  await expect(page.getByRole('main')).toContainText('4 things to do')
  await openMenu(page)
  const menu = page.getByRole('navigation', { name: 'Main' })
  for (const [group, names] of [
    ['Sales', ['Invoices', 'Quotes', 'Customers']],
    ['Bookkeeping', [/^Bank/, 'Expenses', 'Other income', 'Assets']],
    ['Year-end', ['Tax years']],
  ] as const)
    await expect(menu.getByRole('group', { name: group }).getByRole('link')).toHaveText([...names])
  await expect(menu.getByRole('link', { name: 'Overview 4 things to do' })).toHaveAttribute(
    'aria-current',
    'page',
  )
  await expect(menu.getByRole('link', { name: 'Bank 2 open transactions' })).toBeVisible()
  await expect(menu.getByRole('link', { name: 'Settings' })).toHaveCount(0)
  await expectAccessible(page)

  // The sheet of a phone closes on the page that is open already.
  // Vue drops a click that is no later than its listener, so the fixed clock has to move.
  await page.clock.setFixedTime(new Date(`${today}T12:01:00+01:00`))
  await menu.getByRole('link', { name: /^Overview/ }).click()
  await expect(menu).toHaveCount(narrow(page) ? 0 : 1)
  await openMenu(page)

  await menu.getByRole('link', { name: 'Invoices' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Invoices' })).toBeVisible()
  await openMenu(page)
  await expect(menu.getByRole('link', { name: 'Invoices' })).toHaveAttribute('aria-current', 'page')
  await page.getByRole('button', { name: 'erika@example.com' }).click()
  await expectAccessible(page)
  await page.getByRole('menuitem', { name: 'Settings' }).click()
  await expect(page).toHaveURL(new RegExp(`${base}/settings`))
})

test('the switch opens the overview of the other business and forgets the invoice', async ({ page }) => {
  await page.goto(`/en-US/${base}/invoices?state=open&invoice=${ids.invoice}`)
  await expect(page.getByRole('dialog', { name: 'RE-20260003' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page).toHaveURL(new RegExp(`${base}/invoices\\?state=open$`))
  await openMenu(page)
  await page.getByRole('button', { name: /^Switch business/ }).click()
  await expectAccessible(page)
  await page.getByRole('menuitem', { name: 'Muster Fotografie' }).click()
  await expect(page).toHaveURL(new RegExp(`/en-US/businesses/${ids.second}$`))

  await openMenu(page)
  await page.getByRole('button', { name: /^Switch business/ }).click()
  await page.getByRole('menuitem', { name: 'All businesses' }).click()
  await page.getByRole('link', { name: /Erika Muster IT/ }).click()
  await expect(page).toHaveURL(new RegExp(`/en-US/${base}$`))

  await openMenu(page)
  await page.getByRole('button', { name: /^Switch business/ }).click()
  await page.getByRole('menuitem', { name: 'Create business' }).click()
  await page.getByRole('textbox', { name: 'Legal name' }).fill('Beispiel Studio')
  await page.getByRole('combobox', { name: 'VAT regime' }).selectOption('standard')
  await page.getByRole('button', { name: 'Create business' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Overview' })).toBeVisible()
  expect(page.url()).not.toContain(ids.business)
})

test('a found payment is reviewed at the bank, and only its booking changes the totals', async ({ page }) => {
  const calls = writes(page)
  await page.goto(`/en-US/${base}`)
  await page.getByRole('link', { name: /^Match/ }).click()
  await expect(page).toHaveURL(new RegExp(`/bank/${ids.transaction}$`))
  const suggestions = page.getByRole('region', { name: 'Suggestions' })
  await expect(suggestions).toContainText('RE-20260002')
  await page.goBack()
  await expect(page.getByRole('main')).toContainText('€7,000.18')
  expect(calls).toEqual([])

  await page.getByRole('link', { name: /^Match/ }).click()
  await suggestions.getByRole('button', { name: /^Record payment/ }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Record payment' }).click()
  await expect(page.getByText('Payment recorded')).toBeVisible()
  await page.goBack()
  await expect(page.getByRole('main')).toContainText('€2,716.18')
  await expect(page.getByRole('main')).toContainText('3 things to do')
  await expect(page.getByRole('main')).toContainText('€52,594.00')

  await page.getByRole('link', { name: /^Record expense/ }).click()
  await expect(page).toHaveURL(new RegExp(`/expenses/new\\?transaction=${ids.expense}$`))
})

test('the tasks lead to the invoice and to the drafts', async ({ page }) => {
  await page.goto(`/en-US/${base}`)
  await page.getByRole('link', { name: /^View invoice/ }).click()
  const panel = page.getByRole('dialog', { name: 'RE-20260003' })
  await expect(panel).toContainText('17 days overdue, was due on December 14')
  await page.goBack()
  await page.getByRole('link', { name: /^View drafts/ }).click()
  await expect(page).toHaveURL(/invoices\?state=draft$/)
  await expect(page.getByRole('main').getByRole('listitem')).toHaveCount(2)
})

test('a reader sees the same without a control that writes', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/role?role=read_only`)
  await page.goto(`/en-US/${base}`)
  const main = page.getByRole('main')
  await expect(main).toContainText('4 things to do')
  await expect(main.getByRole('link', { name: 'New invoice' })).toHaveCount(0)
  await expect(main.getByRole('link', { name: /^View transaction/ })).toHaveCount(2)
  await expectAccessible(page)
  await page.goto(`/en-US/${base}/invoices?invoice=${ids.invoice}`)
  const panel = page.getByRole('dialog')
  await expect(panel).toContainText('17 days overdue')
  await expect(panel.getByRole('button')).toHaveCount(3)
  await panel.getByRole('button', { name: 'History and emails' }).click()
  await expect(panel).toContainText('No payment yet')
  await expect(panel).not.toContainText('Sending history')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('button', { name: 'More actions' })).toHaveCount(0)
})

test.describe('a failed answer', () => {
  test.use({ allowStatuses: [401, 404, 500] })
  test('says at the button that more tasks did not load', async ({ page }) => {
    await routeManyTasks(page)
    let fail = true
    await page.route(/\/overview\?.*cursor=200/, (route) =>
      fail
        ? route.fulfill({
            status: 500,
            contentType: 'application/problem+json',
            json: { title: 'internal', status: 500, code: 'internal' },
          })
        : route.fallback(),
    )
    await page.goto(`/en-US/${base}`)
    const main = page.getByRole('main')
    await main.getByRole('button', { name: 'Show 190 more' }).click()
    const more = main.getByRole('button', { name: 'Show 50 more' })
    await more.click()
    await expect(main.getByRole('alert')).toHaveCount(1)
    await expect(main.getByRole('alert')).toBeInViewport()
    await expect(main.getByRole('listitem')).toHaveCount(200)
    await expectAccessible(page)
    fail = false
    await more.click()
    await expect(main.getByRole('listitem')).toHaveCount(250)
    await expect(main.getByRole('alert')).toHaveCount(0)
  })

  test('offers a retry on the overview and in the panel', async ({ page }) => {
    let fail = true
    await page.route(/\/(overview(\?.*)?|invoices\/[^/]+)$/, (route) =>
      fail && route.request().url().includes('/v1/')
        ? route.fulfill({
            status: 500,
            contentType: 'application/problem+json',
            json: { title: 'internal', status: 500, code: 'internal' },
          })
        : route.fallback(),
    )
    await page.goto(`/en-US/${base}`)
    const retry = page.getByRole('button', { name: 'Try again' })
    await expect(retry).toBeVisible()
    await expectAccessible(page)
    fail = false
    await retry.click()
    await expect(page.getByRole('main')).toContainText('4 things to do')
    fail = true
    await page.goto(`/en-US/${base}/invoices?invoice=${ids.invoice}`)
    await expect(page.getByRole('dialog')).toContainText('Muster & Partner · Beratung')
    fail = false
    await page.getByRole('dialog').getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByRole('dialog')).toContainText('17 days overdue')
  })
})

test('the list finds, filters and keeps its filters in the address', async ({ page }) => {
  await page.goto(`/en-US/${base}/invoices`)
  const main = page.getByRole('main')
  const items = main.getByRole('listitem')
  await expect(main).toContainText('€7,000.18 is open, €2,430.58 of it overdue')
  await expect(main.getByRole('heading', { level: 2 })).toHaveText([
    'Drafts',
    'December',
    'November',
    'October',
  ])
  await expect(items).toHaveCount(6)
  await expect(items.nth(0)).toContainText('Neue Kasse · edited today')
  await expect(items.nth(1)).toContainText('edited yesterday')
  await expect(items.nth(2)).toContainText('Due in 5 days')
  await expect(items.nth(3)).toContainText('17 days overdue')
  await expect(items.nth(4)).toContainText('Payment found')
  await expect(items.nth(5)).toContainText('Paid')
  await expectAccessible(page)

  const filter = (name: string | RegExp) => main.getByRole('button', { name })
  await filter('Open 3').click()
  await expect(items).toHaveCount(3)
  await main.getByRole('searchbox').fill('alpen')
  await expect(items).toHaveCount(1)
  await expect(page).toHaveURL(/invoices\?state=open&q=alpen$/)
  await page.reload()
  await expect(items).toHaveCount(1)
  await expect(main.getByRole('searchbox')).toHaveValue('alpen')
  await expect(filter('Open 1')).toHaveAttribute('aria-pressed', 'true')

  await main.getByRole('searchbox').fill('nothing like it')
  await expect(main).toContainText('No invoice fits')
  await expectAccessible(page)
  await main.getByRole('button', { name: 'Show all invoices' }).click()
  await expect(items).toHaveCount(6)
  await expect(main.getByRole('combobox', { name: 'Year of issue' })).toHaveValue('all')
  await expect(main.getByRole('heading', { level: 2, name: 'December 2026' })).toBeVisible()
})

test('the panel opens from the row, by its address and with the keyboard', async ({ page, context }) => {
  await page.goto(`/en-US/${base}/invoices?state=open`)
  const link = row(page, ids.invoice!)
  const panel = page.getByRole('dialog', { name: 'RE-20260003' })
  await link.focus()
  await page.keyboard.press('Enter')
  await expect(panel).toBeVisible()
  await expect(panel).toContainText('Beratung vor Ort 12 hrs. × €110.00')
  await expect(panel).toContainText('Konzept flat rate')
  await expect(panel).toContainText('ZUGFeRD and XRechnung')
  await expect(panel.getByRole('link', { name: 'AN-20260006' })).toHaveAttribute('href', /\/quotes\//)
  await expectAccessible(page)
  await page.keyboard.press('Escape')
  await expect(panel).toHaveCount(0)
  await expect(link).toBeFocused()
  await expect(page).toHaveURL(/invoices\?state=open$/)

  await link.click()
  await expect(panel).toBeVisible()
  const address = page.url()
  await page.goBack()
  await expect(panel).toHaveCount(0)
  await expect(link).toBeFocused()

  // The address alone opens it too, and a reload keeps it.
  const other = await context.newPage()
  await other.clock.setFixedTime(new Date(`${today}T12:00:00+01:00`))
  await other.goto(address)
  const second = other.getByRole('dialog', { name: 'RE-20260003' })
  await expect(second).toBeVisible()
  await other.reload()
  await expect(second).toBeVisible()
  await second.getByRole('button', { name: 'Close' }).click()
  await expect(row(other, ids.invoice!)).toBeFocused()
  await expect(other).toHaveURL(/invoices\?state=open$/)
  await other.close()
})

test('the panel records a payment and the list follows', async ({ page }) => {
  await page.goto(`/en-US/${base}/invoices?invoice=${ids.invoice}`)
  const panel = page.getByRole('dialog', { name: 'RE-20260003' })
  await panel.getByRole('button', { name: 'Record payment' }).click()
  const form = page.getByRole('dialog', { name: 'Record payment' })
  await form.getByRole('textbox', { name: 'Amount (EUR)' }).fill('1000')
  await expectAccessible(page)
  await form.getByRole('button', { name: 'Record payment' }).click()
  await expect(form).toHaveCount(0)
  await expect(panel).toContainText('€1,430.58')
  await panel.getByRole('button', { name: 'History and emails' }).click()
  await expect(panel).toContainText('Geschäftskonto')
  await expect(panel).toContainText('Rechnung RE-20260003')
  await expectAccessible(page)
  await panel.getByRole('button', { name: 'Close' }).click()
  await expect(page.getByRole('main')).toContainText('€6,000.18 is open, €1,430.58 of it overdue')
})

test('the panel sends an email and asks before it loses the message', async ({ page }) => {
  await page.goto(`/en-US/${base}/invoices`)
  await row(page, ids.invoice!).click()
  const panel = page.getByRole('dialog', { name: 'RE-20260003' })
  await panel.getByRole('button', { name: 'Send by email' }).click()
  const subject = panel.getByRole('textbox', { name: 'Subject' })
  await subject.fill('Reminder')
  await expectAccessible(page)
  await page.keyboard.press('Escape')
  const question = page.getByRole('alertdialog')
  await expect(question).toBeVisible()
  await question.getByRole('button', { name: 'Cancel' }).click()
  await expect(subject).toHaveValue('Reminder')
  await panel.getByRole('checkbox', { name: 'Send another copy' }).check()
  await panel.getByRole('button', { name: 'Send email' }).click()
  await expect(panel.getByRole('status').filter({ hasText: 'Relay accepted the message' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(panel).toHaveCount(0)
})

test('the panel starts a correction, and a draft opens its editor', async ({ page }) => {
  await page.goto(`/en-US/${base}/invoices?invoice=${ids.draft}`)
  const panel = page.getByRole('dialog', { name: 'Draft invoice' })
  await expect(panel).toContainText('Neue Kasse')
  await expect(panel.getByRole('button', { name: 'Send by email' })).toHaveCount(0)
  await expectAccessible(page)
  await panel.getByRole('link', { name: 'Edit draft' }).click()
  await expect(page.getByRole('textbox', { name: 'Description' })).toHaveValue('Einrichtung der Kasse')

  await page.goto(`/en-US/${base}/invoices?invoice=${ids.invoice}`)
  await page.getByRole('dialog').getByRole('button', { name: 'Correct', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Draft correction' })).toBeVisible()
})
