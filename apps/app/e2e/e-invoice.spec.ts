// SPDX-License-Identifier: Elastic-2.0

import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

let seeded: { business: string; customer: string; invoice: string }
test.beforeEach(async ({ page, context, request }) => {
  void page
  seeded = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  await signIn(context)
})

test('the issue dialog says what an e-invoice lacks, and the XRechnung is downloaded', async ({ page }) => {
  const invoice = `/en-US/businesses/${seeded.business}/invoices/${seeded.invoice}`
  await page.goto(invoice)
  await page.getByRole('button', { name: 'Issue invoice' }).click()
  const dialog = page.getByRole('alertdialog')
  await expect(dialog).toContainText('issued as a PDF only')
  await expect(dialog.getByRole('link', { name: 'Tax number in the settings' })).toBeVisible()
  await expectAccessible(page)
  await dialog.getByRole('link', { name: 'Tax number in the settings' }).click()
  await page.getByRole('textbox', { name: 'Tax number' }).fill('12/345/67890')
  await page.getByRole('textbox', { name: 'Phone' }).fill('+49 30 1234567')
  await page.getByRole('textbox', { name: 'Contact person' }).fill('Erika Muster')
  await page.getByRole('button', { name: 'Save business data' }).click()
  await expect(page.getByText('Business data saved')).toBeVisible()

  await page.goto(invoice)
  await page.getByRole('textbox', { name: 'Buyer reference' }).fill('PO-7')
  await page.getByLabel('Service date from').fill('2026-03-01')
  // The dialog speaks about the saved draft, so the change is saved first.
  await page.getByRole('button', { name: 'Issue invoice' }).click()
  await expect(dialog).toContainText('issued as a ZUGFeRD e-invoice')
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Issue invoice' }).click()
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download XRechnung' }).click()
  expect((await download).suggestedFilename()).toBe('RE-20260001.xml')
  await expectAccessible(page)
})

test('a reverse charge has no VAT rate', async ({ page }) => {
  await page.goto(`/en-US/businesses/${seeded.business}/invoices/${seeded.invoice}`)
  await expect(page.getByRole('combobox', { name: 'VAT rate' })).toBeVisible()
  await page.getByRole('combobox', { name: 'Taxation' }).selectOption('reverse_charge')
  await expect(page.getByRole('combobox', { name: 'VAT rate' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Save draft' }).click()
  await expect(page.getByRole('main')).toContainText('the recipient owes it (section 13b UStG)')
  await expectAccessible(page)
})

test('a received e-invoice fills the expense, and its text stays text', async ({ page, request }) => {
  await request.post(`${apiOrigin}/v1/businesses/${seeded.business}/money-accounts`, {
    headers: { cookie: 'mock_session=1' },
    data: { name: 'Business account', type: 'bank' },
  })
  await page.goto(`/en-US/businesses/${seeded.business}/expenses`)
  await page.getByRole('button', { name: 'Upload receipt' }).first().click()
  const upload = page.getByRole('dialog')
  await upload
    .getByLabel('File', { exact: true })
    .setInputFiles({ name: 'r.xml', mimeType: 'application/xml', buffer: Buffer.from('<Invoice/>') })
  await upload.getByRole('checkbox', { name: 'I know that I cannot remove this file.' }).check()
  await upload.getByRole('button', { name: 'Upload receipt' }).click()

  await expect(page.getByRole('heading', { name: 'From the e-invoice' })).toBeVisible()
  await expect(page.getByRole('main')).toContainText('Muster <b>Supplier</b>')
  await expect(page.getByRole('textbox', { name: 'Description' })).toHaveValue('Muster Supplier S-7')
  await expect(page.getByRole('textbox', { name: 'Amount' })).toHaveValue('119.00')
  await expectAccessible(page)
  await page.getByRole('combobox', { name: 'Category' }).selectOption('work_equipment')
  await page.getByRole('button', { name: 'Book expense' }).click()
  await expect(page).toHaveURL(/expenses$/)
})
