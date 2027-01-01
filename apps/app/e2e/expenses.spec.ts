// SPDX-License-Identifier: Elastic-2.0

import { sampleDocument } from './document.ts'
import { readFile } from 'node:fs/promises'
import type { Page, APIRequestContext } from '@playwright/test'
import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

const receipt = { name: 'paper.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.7\n') }

let business: string
test.beforeEach(async ({ page, context, request }) => {
  void page
  business = (await (await request.post(`${apiOrigin}/__mock/seed`)).json()).business
  await signIn(context)
})

async function upload(page: Page, request: APIRequestContext) {
  await request.post(`${apiOrigin}/v1/businesses/${business}/money-accounts`, {
    headers: { cookie: 'mock_session=1' },
    data: { name: 'Business account', type: 'bank' },
  })
  await page.goto(`/en-US/businesses/${business}/expenses`)
  await expect(page.getByText('No expenses yet')).toBeVisible()
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Upload receipt' }).first().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('File', { exact: true }).setInputFiles(receipt)
  await dialog.getByRole('button', { name: 'Upload receipt' }).click()
  await expect(dialog).toContainText('Confirm this before you upload.')
  await expect(dialog).toContainText('until Dec 31, 2034')
  await expectAccessible(page)
  await dialog.getByRole('checkbox', { name: 'I know that I cannot remove this file.' }).check()
  await dialog.getByRole('button', { name: 'Upload receipt' }).click()

  await expect(page).toHaveURL(/expenses\/new\?receipt=/)
}

test('guard isolated expense edits and allow reverted defaults', async ({ page, request }) => {
  await upload(page, request)
  const back = page.getByRole('main').getByRole('link', { name: 'Expenses' })
  const dialog = page.getByRole('alertdialog')
  const date = page.getByLabel('Payment date')
  await page.getByText('Service dates and help').click()
  const original = await date.inputValue()
  const changed = original === '2026-03-01' ? '2026-03-02' : '2026-03-01'
  for (const field of [date, page.getByLabel('Service date from'), page.getByLabel('Service date to')]) {
    const initial = await field.inputValue()
    await field.fill(changed)
    await back.click()
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(field).toHaveValue(changed)
    await field.fill(initial)
  }
  await page.getByRole('button', { name: 'Add line' }).click()
  await back.click()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await page
    .getByRole('button', { name: /Remove line/ })
    .first()
    .click()
  const category = page.getByRole('combobox', { name: 'Category' })
  await category.selectOption('work_equipment')
  await expect(page.getByRole('combobox', { name: 'VAT rate' })).toHaveValue('1900')
  await back.click()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await category.selectOption('')
  const path = page.url()
  await back.click()
  await expect(page).toHaveURL(/expenses$/)
  await request.post(`${apiOrigin}/v1/businesses/${business}/money-accounts`, {
    headers: { cookie: 'mock_session=1' },
    data: { name: 'Other account', type: 'bank' },
  })
  await page.goto(path)
  const account = page.getByRole('combobox', { name: 'Money account' })
  await expect(account).toHaveValue('')
  await account.selectOption({ index: 1 })
  await back.click()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await account.selectOption({ index: 0 })
  await date.fill(changed)
  await back.click()
  await dialog.getByRole('button', { name: 'Discard changes' }).click()
  await expect(page).toHaveURL(/expenses$/)

  await page.goto(path)
  await category.selectOption('work_equipment')
  const rate = page.getByRole('combobox', { name: 'VAT rate' })
  await rate.selectOption('700')
  await category.selectOption('')
  await back.click()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await category.selectOption('work_equipment')
  await expect(rate).toHaveValue('700')
})

test('a receipt is uploaded, booked and reversed', async ({ page, request }) => {
  await upload(page, request)
  await page.reload()
  await expect(page.getByRole('main')).toContainText('paper.pdf')
  await page.getByLabel('Payment date').fill('2026-03-04')
  await page.getByRole('combobox', { name: 'Money account' }).selectOption({ index: 1 })
  await page.getByLabel('Paid to').fill('Shop')
  await page.getByLabel('What for').fill('Printer paper')
  await page.getByRole('combobox', { name: 'Category' }).selectOption('work_equipment')
  await page.getByRole('textbox', { name: 'Amount' }).fill('119.00')
  await page.locator('summary').filter({ hasText: 'VAT' }).click()
  await expect(page.getByRole('textbox', { name: 'VAT on the receipt' })).toHaveValue('19.00')
  // An emptied field stays empty while the person is in it and shows the computed tax afterwards.
  await page.getByRole('textbox', { name: 'VAT on the receipt' }).fill('')
  await expect(page.getByRole('textbox', { name: 'VAT on the receipt' })).toHaveValue('')
  await page.getByRole('textbox', { name: 'VAT on the receipt' }).blur()
  await expect(page.getByRole('textbox', { name: 'VAT on the receipt' })).toHaveValue('19.00')
  await page.getByRole('textbox', { name: 'VAT on the receipt' }).fill('19.10')
  await page.getByRole('button', { name: 'Book expense' }).click()
  await expect(page.getByRole('textbox', { name: 'VAT on the receipt' })).toBeFocused()
  await page.getByRole('textbox', { name: 'VAT on the receipt' }).fill('19.03')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Book expense' }).click()

  await expect(page).toHaveURL(/expenses$/)
  const booked = page.getByRole('listitem').filter({ hasText: 'Printer paper' })
  await expect(booked).toContainText('-€119.00')
  await expect(page.getByText('Unbooked receipts')).toBeHidden()
  const download = page.waitForEvent('download')
  await booked.getByRole('button', { name: 'Receipt Printer paper' }).click()
  expect((await download).suggestedFilename()).toBe('paper.pdf')

  await booked.getByRole('button', { name: 'Reverse Printer paper' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Reverse' }).click()
  await expect(page.getByRole('heading', { name: 'Unbooked receipts' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Use the receipt again Printer paper' })).toBeVisible()
  await expectAccessible(page)
})

test('a store that is not ready is explained', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/file-store?state=no_object_lock`)
  await page.goto(`/en-US/businesses/${business}/expenses`)
  await expect(page.getByRole('main')).toContainText('has no object lock')
  await expect(page.getByRole('button', { name: 'Upload receipt' })).toBeDisabled()
  await expectAccessible(page)
  await page.goto(`/en-US/businesses/${business}/settings?tab=business`)
  await expect(page.getByRole('main')).toContainText('has no object lock')
  await expect(page.getByLabel('Choose logo')).toBeDisabled()
  await expectAccessible(page)
})

test('an owner sets and removes the logo', async ({ page }) => {
  const sent: string[] = []
  page.on('request', (request) => {
    if (request.method() === 'PUT' && request.url().endsWith('/logo')) sent.push(request.url())
  })
  await page.goto(`/en-US/businesses/${business}/settings?tab=business`)
  await expect(
    page.locator('[data-slot="card-description"]').filter({ hasText: 'The logo prints' }),
  ).toBeVisible()
  await expect(page.getByText('Your documents have no logo.')).toBeVisible()
  const logo = { name: 'logo.png', mimeType: 'image/png', buffer: Buffer.from('png') }
  const input = page.getByLabel('Choose logo')
  await input.setInputFiles({ ...logo, buffer: Buffer.alloc(5 * 1024 * 1024 + 1) })
  await expect(page.getByText(/larger than 5 MiB/)).toBeVisible()
  const dialog = page.getByRole('alertdialog')
  await input.setInputFiles(logo)
  await expect(dialog).toContainText('until Dec 31, 2034')
  await expect(dialog).toContainText('Nobody can remove or change it in the app.')
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  await expect(input).toHaveValue('')
  expect(sent).toEqual([])

  // The same file can be chosen again.
  await input.setInputFiles(logo)
  await expect(dialog).toBeVisible()
  expect(sent).toEqual([])
  await dialog.getByRole('button', { name: 'Upload logo' }).click()
  await expect(page.getByRole('img', { name: 'Logo of Erika Muster IT' })).toBeVisible()
  expect(sent).toHaveLength(1)
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Remove logo' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Remove logo' }).click()
  await expect(page.getByText('Your documents have no logo.')).toBeVisible()
})

test('the preview paints both pages and downloads the unchanged receipt', async ({ page, request }) => {
  const bytes = sampleDocument()
  const resources: string[] = []
  page.on('request', (req) => resources.push(req.url()))
  await page.route('**/receipts/*/content', (route) =>
    route.fulfill({ body: bytes, contentType: 'application/pdf' }),
  )
  await upload(page, request)
  const expand = page.getByRole('button', { name: 'Document preview' })
  const phone = page.viewportSize()!.width < 768
  async function checkTargets() {
    const sizes = await page
      .locator('section[aria-label="Document preview"] button:visible')
      .evaluateAll((buttons) =>
        buttons.map((button) =>
          Math.min(button.getBoundingClientRect().height, button.getBoundingClientRect().width),
        ),
      )
    expect(sizes.length).toBeGreaterThan(6)
    expect(Math.min(...sizes)).toBeGreaterThanOrEqual(44)
  }
  if (phone) {
    await expand.press('Enter')
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(expand).toBeFocused()
  }
  const canvas = page.locator('canvas')
  await expect(canvas).toBeVisible()
  const painted = () => canvas.evaluate((c: HTMLCanvasElement) => c.toDataURL().slice(-8000))
  const first = await painted()
  await page.getByRole('button', { name: 'Next page' }).press('Enter')
  await expect(page.getByText(/Page 2 of 2/)).toBeVisible()
  await expect.poll(painted).not.toBe(first)
  await page.getByRole('button', { name: 'Rotate clockwise' }).click()
  await expect.poll(() => canvas.evaluate((c: HTMLCanvasElement) => c.width > c.height)).toBe(true)
  const enlarge = page.getByRole('button', { name: 'Enlarge preview' })
  if (phone) await checkTargets()
  await enlarge.press('Enter')
  await expect(page.getByRole('dialog').getByRole('button', { name: 'Close' })).toBeVisible()
  if (phone) await checkTargets()
  await page.keyboard.press('Escape')
  await expect(enlarge).toBeFocused()
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download', exact: true }).click()
  expect((await readFile(await (await download).path())).equals(bytes)).toBe(true)
  expect(resources.some((url) => url.includes('pdf.worker'))).toBe(true)
  expect(resources.some((url) => url.includes('standard_fonts'))).toBe(true)
  expect(resources.filter((url) => new URL(url).origin !== new URL(page.url()).origin)).toEqual([])
  await expectAccessible(page)
})

test('income accepts a receipt later and detaches it only on confirmation', async ({ page, request }) => {
  await request.post(`${apiOrigin}/v1/businesses/${business}/money-accounts`, {
    headers: { cookie: 'mock_session=1' },
    data: { name: 'Bank', type: 'bank' },
  })
  const base = `/en-US/businesses/${business}`
  await page.goto(base + '/other-income/new')
  await page.getByRole('textbox', { name: 'Description' }).fill('Workshop')
  await page.getByRole('textbox', { name: 'Amount (EUR)' }).fill('119')
  await page.getByRole('button', { name: 'Record income' }).click()
  await page.getByRole('link', { name: 'Workshop' }).click()
  const save = page.getByRole('button', { name: 'Save receipt' })
  await expect(save).toBeDisabled()
  for (const name of ['workshop.pdf', 'second.pdf']) {
    await page
      .locator('input[type=file]')
      .first()
      .setInputFiles({ ...receipt, name, buffer: sampleDocument() })
    const dialog = page.getByRole('dialog')
    await expect(dialog.locator('canvas')).toBeVisible()
    await dialog.getByRole('checkbox').check()
    await dialog.getByRole('button', { name: 'Upload receipt' }).click()
    await save.click()
    await expect(save).toBeDisabled()
    await page.reload()
    await expect(page.getByText(name, { exact: true })).toBeVisible()
  }
  await page.getByRole('button', { name: 'Remove link' }).click()
  await save.click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click()
  await save.click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Remove link' }).click()
  await expect(save).toBeDisabled()
  await page.reload()
  await expect(page.getByRole('button', { name: 'Choose a receipt' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Remove link' })).toHaveCount(0)
  await expectAccessible(page)
})

test.describe('booking lists recover when business details fail', () => {
  test.use({ allowStatuses: [401, 500] })

  for (const [resource, actionRole, actionName] of [
    ['other-income', 'button', 'Record income'],
    ['expenses', 'link', 'Choose a receipt'],
    ['assets', 'link', 'Bought before you used Solobill'],
  ] as const) {
    test(`retry business details on ${resource}`, async ({ page }) => {
      const path = `/businesses/${business}`
      const url = '/v1' + path
      let failing = true
      await page.route(url, (route) =>
        failing
          ? route.fulfill({
              status: 500,
              contentType: 'application/problem+json',
              json: { title: 'Internal error', status: 500, code: 'internal' },
            })
          : route.continue(),
      )
      await page.goto('/en-US' + path + '/' + resource)
      const main = page.getByRole('main')
      const retry = main.getByRole('button', { name: 'Try again' })
      const action = main.getByRole(actionRole, { name: actionName }).first()
      await expect(retry).toBeVisible()
      await expect(action).toBeHidden()

      failing = false
      await retry.press('Enter')
      await expect(action).toBeVisible()
      await expect(retry).toBeHidden()
    })
  }
})

test('clearing an expense requires a replacement before saving', async ({ page, request }) => {
  await upload(page, request)
  await page.getByLabel('Payment date').fill('2026-03-04')
  await page.getByRole('combobox', { name: 'Money account' }).selectOption({ index: 1 })
  await page.getByLabel('Paid to').fill('Shop')
  await page.getByLabel('What for').fill('Paper')
  await page.getByRole('combobox', { name: 'Category' }).selectOption('goods')
  await page.getByRole('textbox', { name: 'Amount' }).fill('119')
  await page.locator('summary').filter({ hasText: 'VAT' }).click()
  await page.getByRole('textbox', { name: 'VAT on the receipt' }).fill('19.03')
  await page.getByRole('button', { name: 'Book expense' }).click()
  await page.getByRole('link', { name: 'Paper', exact: true }).click()
  await expect(page.getByRole('main')).toContainText('-€19.03')
  await page.getByRole('button', { name: 'Remove link' }).click()
  const save = page.getByRole('button', { name: 'Save receipt' })
  await expect(save).toBeDisabled()
  await page
    .locator('input[type=file]')
    .first()
    .setInputFiles({ ...receipt, name: 'new.pdf' })
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText(/Cannot display this file/)).toBeVisible()
  await dialog.getByRole('checkbox').check()
  await dialog.getByRole('button', { name: 'Upload receipt' }).click()
  await save.click()
  await expect(save).toBeDisabled()
  await page.reload()
  await expect(page.getByText('new.pdf', { exact: true })).toBeVisible()
  await expect(page.getByRole('main')).toContainText('-€119.00')
  await expect(page.getByRole('main')).toContainText('-€19.03')
})

test('local XML never becomes markup and a replacement image paints', async ({ page }) => {
  await page.goto(`/en-US/businesses/${business}/expenses/new`)
  await page
    .locator('input[type=file]')
    .first()
    .setInputFiles({
      name: 'sample.xml',
      mimeType: 'application/xml',
      buffer: Buffer.from('<test><button>Embedded</button></test>'),
    })
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('Download the XML file')
  await expect(dialog.getByText('Embedded')).toHaveCount(0)
  const image = await page.evaluate(() => document.createElement('canvas').toDataURL().split(',')[1]!)
  await dialog
    .locator('input[type=file]')
    .setInputFiles({ name: 'example.png', mimeType: 'image/png', buffer: Buffer.from(image, 'base64') })
  await expect(dialog.locator('canvas')).toBeVisible()
})

for (const [locale, feedback, download] of [
  ['de-DE', 'Diese PDF ist passwortgeschützt', 'Herunterladen'],
  ['en-US', 'This PDF requires a password', 'Download'],
] as const) {
  test(`protected PDF download and replacement in ${locale}`, async ({ page }) => {
    const buffer = await readFile(new URL('./locked.pdf', import.meta.url))
    await page.goto(`/${locale}/businesses/${business}/expenses/new`)
    await page
      .locator('input[type=file]')
      .first()
      .setInputFiles({ ...receipt, buffer })
    const dialog = page.getByRole('dialog')
    await expect(dialog).toContainText(feedback)
    const pending = page.waitForEvent('download')
    await dialog.getByRole('button', { name: download, exact: true }).click()
    expect(await readFile(await (await pending).path())).toEqual(buffer)
    await dialog.locator('input[type=file]').setInputFiles({ ...receipt, buffer: sampleDocument() })
    await expect(dialog.locator('canvas')).toBeVisible()
    await expect(dialog).not.toContainText(feedback)
  })
}

test('late invoice proposals update untouched expense fields', async ({ page, request }) => {
  const base = apiOrigin + '/v1/businesses/' + business
  const headers = { cookie: 'mock_session=1' }
  await request.post(base + '/money-accounts', { headers, data: { name: 'Bank', type: 'bank' } })
  async function store(name: string) {
    return (
      await (
        await request.post(base + '/receipts', {
          headers,
          multipart: { file: { name, mimeType: 'application/xml', buffer: Buffer.from('<invoice/>') } },
        })
      ).json()
    ).id
  }
  const first = await store('first.xml')
  const second = await store('second.xml')
  await page.goto(`/en-US/businesses/${business}/expenses/new`)
  const description = page.getByRole('textbox', { name: 'What for' })
  const amount = page.getByRole('textbox', { name: 'Amount' })
  await expect(description).toHaveValue('')
  async function select(name: string, id: string) {
    await page.getByRole('button', { name }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('combobox').selectOption(id)
    await dialog.getByRole('button', { name: 'Use receipt' }).click()
    await expect(dialog).toBeHidden()
  }
  await select('Choose a receipt', first)
  await expect(description).toHaveValue('Paper')
  await expect(amount).toHaveValue('119.00')
  const gate = Promise.withResolvers<boolean>()
  await page.route('**/receipts/*/e-invoice', async (route) => {
    const response = await route.fetch()
    const json = await response.json()
    json.proposal.lines[0].gross_cents = 23800
    json.proposal.lines[0].vat_cents = 3800
    json.proposal.description = 'Second invoice'
    await gate.promise
    await route.fulfill({ response, json })
  })
  await page.getByText('Replace receipt', { exact: true }).first().click()
  await select('Replace receipt', second)
  await description.fill('Office supplies')
  gate.resolve(true)
  await expect(amount).toHaveValue('238.00')
  await expect(description).toHaveValue('Office supplies')
  await page.locator('summary').filter({ hasText: 'VAT' }).click()
  await expect(page.getByRole('textbox', { name: 'VAT on the receipt' })).toHaveValue('38.00')
})

test('an assigned year locks receipt edits until reopened', async ({ page, request }) => {
  const base = apiOrigin + '/v1/businesses/' + business
  const headers = { cookie: 'mock_session=1' }
  const account = await (
    await request.post(base + '/money-accounts', { headers, data: { name: 'Bank', type: 'bank' } })
  ).json()
  const file = await (
    await request.post(base + '/receipts', { headers, multipart: { file: receipt } })
  ).json()
  const entry = await (
    await request.post(base + '/other-income', {
      headers,
      data: {
        payment_date: '2026-01-05',
        description: 'Refund',
        category: 'vat_refund',
        gross_cents: 500,
        vat_rate_permyriad: 0,
        money_account_id: account.id,
        receipt_id: file.id,
      },
    })
  ).json()
  await page.route('**/tax-years/2026/turn-of-year-entries*', (route) =>
    route.fulfill({
      json: { items: [{ ...entry, booking_id: entry.id, tax_year: 2025, reviewed: true }], next_cursor: '' },
    }),
  )
  const year = base + '/tax-years/2025'
  await request.post(year + '/close', { headers, data: { figures_sha256: 'a'.repeat(64) } })
  await page.goto(`/en-US/businesses/${business}/bookings/${entry.id.toUpperCase()}`)
  await expect(page.getByText('Closed · 2025')).toBeVisible()
  await expect(page.locator('input[type=file]')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Remove link' })).toHaveCount(0)
  if (page.viewportSize()!.width < 768) await page.getByRole('button', { name: 'Document preview' }).click()
  await expect(page.getByRole('button', { name: 'Download', exact: true })).toBeVisible()
  await request.post(year + '/reopen', { headers, data: { reason: 'Correction' } })
  await page.reload()
  await expect(page.getByRole('button', { name: 'Remove link' })).toBeVisible()
  await expect(page.locator('input[type=file]').first()).toBeVisible()
})

test('defer and reopen a receipt, then check an explicit match again before booking', async ({
  page,
  request,
}) => {
  await upload(page, request)
  await page.getByRole('link', { name: 'Book later' }).click()
  await page.getByRole('link', { name: 'Book expense paper.pdf' }).click()
  await expect(page.locator('canvas')).toBeVisible()
  if (page.viewportSize()!.width < 768) {
    const preview = page.getByRole('button', { name: 'Document preview', exact: true })
    await preview.press('Enter')
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(preview).toBeFocused()
  }
  const date = '2026-03-04'
  const account = page.getByRole('combobox', { name: 'Money account' })
  const id = await account.locator('option').nth(1).getAttribute('value')
  const debit = {
    booking_date: date,
    amount_cents: -1100,
    rest_cents: -1000,
    state: 'open',
    money_account_id: id,
    counterparty_name: 'Shop',
    purpose: 'Ink',
  }
  let settled = false
  await page.route('**/bank-transactions?*', async (route) => {
    const params = new URL(route.request().url()).searchParams
    expect(params.get('state')).toBe('open')
    const next = params.has('cursor')
    await route.fulfill({
      json: {
        items: next
          ? [
              { ...debit, id: 'first', state: settled ? 'settled' : 'open' },
              { ...debit, id: 'second' },
            ]
          : [],
        next_cursor: next ? '' : 'later',
      },
    })
  })
  await page.getByLabel('Payment date').fill(date)
  await page.getByLabel('Paid to').fill('Stationery shop')
  await page.getByLabel('What for').fill('Ink')
  await page.getByRole('combobox', { name: 'Category' }).selectOption('goods')
  await page.getByRole('textbox', { name: 'Amount' }).fill('8')
  await page.getByRole('button', { name: 'Add line' }).click()
  await page.getByLabel('What for').last().fill('Pens')
  await page.getByRole('combobox', { name: 'Category' }).last().selectOption('work_equipment')
  const amount = page.getByRole('textbox', { name: 'Amount' }).last()
  await amount.fill('2')
  const assign = page.getByRole('button', { name: 'Assign', exact: true })
  await expect(assign).toHaveCount(2)
  await expect(account).toHaveValue('')
  await assign.first().click()
  await expect(account).toHaveValue(id!)
  await amount.fill('3')
  await expect(page.getByRole('button', { name: 'Remove match' })).toHaveCount(0)
  await amount.fill('2')
  await assign.first().click()
  await page.getByRole('button', { name: 'Remove match' }).click()
  await assign.first().click()
  settled = true
  const save = page.getByRole('button', { name: 'Book expense' })
  await save.click()
  await expect(page.getByText(/payment no longer matches/)).toBeVisible()
  await expect(amount).toHaveValue('2')
  await expect(assign).toHaveCount(1)
  await assign.click()
  const post = page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/expenses'))
  await save.click()
  expect((await post).postDataJSON()).toMatchObject({
    payee: 'Stationery shop',
    description: 'Ink',
    bank_transaction_id: 'second',
    lines: [{ description: 'Ink' }, { description: 'Pens' }],
  })
  await page.getByRole('link', { name: 'Ink', exact: true }).click()
  await expect(page.getByRole('main')).toContainText('Stationery shop')
  await expect(page.getByRole('main')).toContainText('Pens')
})

test.describe('expense retry', () => {
  test.use({ allowStatuses: [401, 409] })
  test('a dropped file needs confirmation and a failed save keeps the unassigned expense', async ({
    page,
    request,
  }) => {
    await request.post(apiOrigin + '/v1/businesses/' + business + '/money-accounts', {
      headers: { cookie: 'mock_session=1' },
      data: { name: 'Bank', type: 'bank' },
    })
    await page.goto('/en-US/businesses/' + business + '/expenses')
    await expect(page.getByRole('button', { name: 'Upload receipt' }).first()).toBeEnabled()
    const transfer = await page.evaluateHandle(() => {
      const data = new DataTransfer()
      data.items.add(new File(['%PDF-1.7'], 'drop.pdf', { type: 'application/pdf' }))
      return data
    })
    await page
      .getByRole('heading', { name: 'Expenses', exact: true })
      .dispatchEvent('drop', { dataTransfer: transfer })
    const dialog = page.getByRole('dialog')
    await expect(dialog).toContainText('drop.pdf')
    await expect(dialog).toContainText('until Dec 31, 2034')
    await dialog.getByRole('checkbox', { name: 'I know that I cannot remove this file.' }).check()
    await dialog.getByRole('button', { name: 'Upload receipt' }).click()
    await page.getByLabel('Payment date').fill('2026-03-04')
    await page.getByRole('combobox', { name: 'Money account' }).selectOption({ index: 1 })
    await page.getByLabel('Paid to').fill('Shop')
    await page.getByLabel('What for').fill('Pens')
    await page.getByRole('combobox', { name: 'Category' }).selectOption('goods')
    await page.getByRole('textbox', { name: 'Amount' }).fill('10')
    let attempts = 0
    await page.route('**/expenses', async (route) => {
      if (route.request().method() !== 'POST') return route.continue()
      expect(route.request().postDataJSON()).not.toHaveProperty('bank_transaction_id')
      if (attempts++) return route.continue()
      await route.fulfill({
        status: 409,
        contentType: 'application/problem+json',
        json: { status: 409, code: 'conflict', title: 'Conflict', detail: 'Retry' },
      })
    })
    const save = page.getByRole('button', { name: 'Book expense' })
    await save.click()
    await expect(page.getByRole('main').getByRole('alert')).toBeVisible()
    await expect(page.getByLabel('What for')).toHaveValue('Pens')
    await expect(page.getByLabel('Paid to')).toHaveValue('Shop')
    await save.click()
    await expect(page.getByRole('link', { name: 'Pens', exact: true })).toBeVisible()
    expect(attempts).toBe(2)
  })
})
