// SPDX-License-Identifier: Elastic-2.0

import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

let business: string
test.beforeEach(async ({ page, context, request }) => {
  void page
  business = (await (await request.post(`${apiOrigin}/__mock/seed`)).json()).business
  await signIn(context)
})

test('a year is completed, closed and opened again', async ({ page }) => {
  // Six states of the same tax year each run axe in both themes.
  test.setTimeout(120_000)
  await page.goto(`/en-US/businesses/${business}/tax-years/2025`)
  await expect(page.getByRole('heading', { name: 'Tax year 2025' })).toBeVisible()
  await expect(page.getByRole('main')).toContainText('Payments around the turn of the year are not checked')
  await expectAccessible(page)

  // The payment of 5 January moves into 2025, and its booking shows behind the amount.
  await page.getByRole('button', { name: 'Count in 2025 Consulting' }).click()
  await expect(page.getByRole('main')).toContainText('Counts in 2025')
  await expect(page.getByRole('list', { name: 'Income', exact: true })).toContainText('€100.00')
  await page.getByRole('link', { name: 'Show entries Income with VAT' }).click()
  await expect(page).toHaveURL(/entries=taxable_income/)
  await expect(page.getByRole('list', { name: 'Income', exact: true })).toContainText('Consulting')

  await page.getByRole('button', { name: 'Enter amount Distance allowance for the way to work' }).click()
  const entry = page.getByRole('dialog')
  await entry.getByRole('button', { name: 'Save amount' }).click()
  await expect(entry.getByRole('textbox', { name: 'Amount' })).toBeFocused()
  await entry.getByRole('textbox', { name: 'Amount' }).fill('30.00')
  await entry.getByRole('textbox', { name: 'Note' }).fill('100 km')
  await expectAccessible(page)
  await entry.getByRole('button', { name: 'Save amount' }).click()
  await expect(page.getByRole('main')).toContainText('Entered by hand by')
  await expect(page.getByRole('main')).toContainText('€70.00')
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Close 2025' }).click()
  const close = page.getByRole('dialog')
  await close.getByRole('textbox', { name: 'Note' }).fill('Filed in March')
  await expectAccessible(page)
  await close.getByRole('button', { name: 'Close 2025' }).click()
  await expect(page.getByRole('main')).toContainText('2025 is closed.')
  await expect(page.getByRole('button', { name: /Enter amount|Change amount/ })).toHaveCount(0)
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Open 2025 again' }).click()
  const reopen = page.getByRole('dialog')
  await reopen.getByRole('button', { name: 'Open 2025 again' }).click()
  await expect(reopen.getByRole('textbox', { name: 'Reason' })).toBeFocused()
  await reopen.getByRole('textbox', { name: 'Reason' }).fill('A receipt was missing')
  await reopen.getByRole('button', { name: 'Open 2025 again' }).click()
  await expect(page.getByRole('main')).toContainText('Opened again by Erika Muster')
  await expect(page.getByRole('main')).toContainText('A receipt was missing')
  await expect(page.getByRole('button', { name: 'Close 2025' })).toBeEnabled()
  await expectAccessible(page)
})

test('the navigation leads to last year, and a reader sees the figures and exports', async ({
  page,
  request,
}) => {
  await request.post(`${apiOrigin}/__mock/role?role=read_only`)
  await page.goto(`/en-US/businesses/${business}/tax-years`)
  await expect(page).toHaveURL(/tax-years\/\d{4}$/)
  await page.goto(`/de-DE/businesses/${business}/tax-years/2025`)
  await expect(page.getByRole('heading', { name: 'Steuerjahr 2025' })).toBeVisible()
  await expect(page.getByRole('button', { name: /Betrag eintragen/ })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '2025 abschließen' })).toHaveCount(0)
  await expectAccessible(page)

  await page.goto(`/en-US/businesses/${business}/settings?tab=export`)
  await expectAccessible(page)
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download export' }).click()
  expect((await download).suggestedFilename()).toBe('solobill-export-2026-03-04.zip')
})

test('the asset schedule shows the lines of the form and says what it rests on', async ({
  page,
  request,
}) => {
  await page.goto(`/en-US/businesses/${business}/tax-years/2025`)
  const vehicle = page.getByRole('list', { name: 'Vehicle' })
  await expect(vehicle.getByRole('listitem')).toHaveCount(6)
  await expect(vehicle).toContainText('Line 44 · Kennzahl 404')
  await expect(vehicle).toContainText('€2,500.00')
  await expect(page.getByRole('list', { name: 'Intangible, such as software' })).toHaveCount(0)
  await expect(page.getByRole('main')).toContainText('Line 47 asks whether the business has an electric')
  await expectAccessible(page)

  await request.post(`${apiOrigin}/__mock/older-close`)
  await page.goto(`/en-US/businesses/${business}/tax-years/2024`)
  await expect(page.getByRole('main')).toContainText('not checked against the official form')
  await expect(page.getByRole('main')).toContainText('Only a copy of the BMF letter was found for 2024')
  await expect(page.getByRole('main')).toContainText('the year was closed before Solobill stored them')
  await expectAccessible(page)
})

for (const [locale, name] of [
  ['en-US', 'Deleted account'],
  ['de-DE', 'Gelöschtes Konto'],
] as const) {
  test(`records of a deleted person say so in ${locale}`, async ({ page }) => {
    const headers = { 'X-CSRF-Token': 'mock-csrf' }
    const api = `${apiOrigin}/v1/businesses/${business}`
    const year = `${api}/tax-years/2025`
    const manual = { key: 'commute_costs', amount_cents: 3000, note: '100 km' }
    const zip = { name: 'books.zip', mimeType: 'application/zip', buffer: Buffer.from('PK') }
    for (const answer of [
      await page.request.post(`${year}/manual-amounts`, { headers, data: manual }),
      await page.request.post(`${year}/close`, { headers, data: { figures_sha256: 'c'.repeat(64) } }),
      await page.request.post(`${year}/reopen`, { headers, data: { reason: 'R' } }),
      await page.request.post(`${api}/data-imports`, { headers, multipart: { file: zip } }),
      await page.request.post(`${apiOrigin}/__mock/person-deleted`),
    ])
      expect(answer.ok(), `${answer.url()} ${answer.status()}`).toBe(true)

    const main = page.getByRole('main')
    await page.goto(`/${locale}/businesses/${business}/tax-years/2025`)
    const german = locale === 'de-DE'
    await expect(main).toContainText(
      german ? `Von Hand eingetragen von ${name}` : `Entered by hand by ${name}`,
    )
    await expect(main).toContainText(german ? `Abschluss 1: ${name}` : `Close 1: ${name}`)
    await expect(main).toContainText(german ? `Wieder geöffnet von ${name}` : `Opened again by ${name}`)
    await expectAccessible(page)
    await page.goto(`/${locale}/businesses/${business}/settings?tab=import`)
    await expect(page.getByRole('listitem').filter({ hasText: 'books.zip' })).toContainText(name)
    await expectAccessible(page)
  })
}
