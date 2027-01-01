// SPDX-License-Identifier: Elastic-2.0

import type { APIRequestContext, Page } from '@playwright/test'
import { softwareReceipt } from './document.ts'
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
  await page.getByRole('button', { name: 'Issue', exact: true }).click()
  const dialog = page.getByRole('alertdialog')
  await expect(dialog).toContainText('issued as a PDF only')
  await expect(dialog.getByRole('link', { name: 'Tax number in the settings' })).toBeVisible()
  await expectAccessible(page)
  await dialog.getByRole('link', { name: 'Tax number in the settings' }).click()
  await page.getByRole('textbox', { name: 'Tax number' }).fill('12/345/67890')
  await page.getByRole('textbox', { name: 'Phone' }).fill('+49 30 1234567')
  await page.getByRole('textbox', { name: 'Contact person' }).fill('Erika Muster')
  await page.keyboard.press('Tab')
  await expect(page.getByText('Business data saved')).toBeVisible()

  await page.goto(invoice)
  await page.getByRole('button', { name: 'More details' }).click()
  await page.getByRole('textbox', { name: 'Buyer reference' }).fill('PO-7')
  await page.getByRole('combobox', { name: 'Service' }).selectOption('other')
  await page.getByLabel('Service date from').fill('2026-03-01')
  // The dialog speaks about the saved draft, so the change is saved first.
  await page.getByRole('button', { name: 'Issue', exact: true }).click()
  await expect(dialog).toContainText('issued as a ZUGFeRD e-invoice')
  await expect(dialog).not.toContainText('cannot be added after issuing')
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Issue invoice' }).click()
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download XRechnung' }).click()
  expect((await download).suggestedFilename()).toBe('RE-20260001.xml')
  await expectAccessible(page)
})

test('a reverse charge has no VAT rate', async ({ page }) => {
  await page.goto(`/en-US/businesses/${seeded.business}/invoices/${seeded.invoice}`)
  await page.getByRole('button', { name: 'More for line 1' }).click()
  await expect(page.getByRole('combobox', { name: 'VAT rate' })).toBeVisible()
  await page.getByRole('button', { name: 'More details' }).click()
  await page.getByRole('combobox', { name: 'Taxation' }).selectOption('reverse_charge')
  await expect(page.getByRole('combobox', { name: 'VAT rate' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Keep as draft' }).click()
  await expect(page.getByRole('main')).toContainText('the recipient owes it (section 13b UStG)')
  await expectAccessible(page)
})

test('an exempt supply names its reason', async ({ page }) => {
  await page.goto(`/en-US/businesses/${seeded.business}/invoices/${seeded.invoice}`)
  await page.getByRole('button', { name: 'More details' }).click()
  await page.getByRole('combobox', { name: 'Taxation' }).selectOption('exempt')
  await page
    .getByRole('textbox', { name: 'Reason for the exemption' })
    .fill('Exempt under section 4 no. 21 UStG')
  await expect(page.getByRole('combobox', { name: 'VAT rate' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Keep as draft' }).click()
  await expect(page.getByRole('main')).toContainText('the service is exempt')
  await expect(page.getByRole('textbox', { name: 'Reason for the exemption' })).toHaveValue(
    'Exempt under section 4 no. 21 UStG',
  )
  await expectAccessible(page)
})

test('a changed customer brings their buyer reference, unless one was typed', async ({ page, request }) => {
  for (const [name, reference] of [
    ['First office', 'REF-1'],
    ['Second office', 'REF-2'],
  ]) {
    await request.post(`${apiOrigin}/v1/businesses/${seeded.business}/customers`, {
      headers: { cookie: 'mock_session=1' },
      data: { name, buyer_reference: reference },
    })
  }
  await page.goto(`/en-US/businesses/${seeded.business}/invoices/${seeded.invoice}`)
  const customer = page.getByRole('combobox', { name: 'Customer' })
  const reference = page.getByRole('textbox', { name: 'Buyer reference' })
  await page.getByRole('button', { name: 'More details' }).click()
  await customer.selectOption({ label: 'First office' })
  await expect(reference).toHaveValue('REF-1')
  await page.getByRole('button', { name: 'Keep as draft' }).click()
  await expect(page.getByText('Draft saved')).toBeVisible()
  await customer.selectOption('')
  await expect(reference).toHaveValue('')
  await customer.selectOption({ label: 'Second office' })
  await expect(reference).toHaveValue('REF-2')
  await page.getByRole('button', { name: 'Keep as draft' }).click()
  await expect(page.getByRole('button', { name: 'Keep as draft' })).toBeEnabled()
  await page.reload()
  await page.getByRole('button', { name: 'More details' }).click()
  await expect(reference).toHaveValue('REF-2')
  await customer.selectOption({ label: 'Beispiel GmbH' })
  await expect(reference).toHaveValue('')
  await reference.fill('PO-7')
  await customer.selectOption({ label: 'First office' })
  await expect(reference).toHaveValue('PO-7')
})

async function uploadReceipt(
  page: Page,
  request: APIRequestContext,
  name: string,
  mimeType = 'application/xml',
) {
  await request.post(`${apiOrigin}/v1/businesses/${seeded.business}/money-accounts`, {
    headers: { cookie: 'mock_session=1' },
    data: { name: 'Business account', type: 'bank' },
  })
  await page.goto(`/en-US/businesses/${seeded.business}/expenses`)
  await page.getByRole('button', { name: 'Upload receipt' }).first().click()
  const upload = page.getByRole('dialog')
  await upload
    .getByLabel('File', { exact: true })
    .setInputFiles({ name, mimeType, buffer: Buffer.from('<Invoice/>') })
  await upload.getByRole('checkbox', { name: 'I know that I cannot remove this file.' }).check()
  await upload.getByRole('button', { name: 'Upload receipt' }).click()
}

test('a received e-invoice fills the expense, and its text stays text', async ({ page, request }) => {
  await uploadReceipt(page, request, 'r.xml')
  await expect(page.getByRole('heading', { name: 'From the e-invoice' })).toBeVisible()
  await expect(page.getByRole('main')).toContainText('Muster <b>Supplier</b>')
  await expect(page.getByRole('textbox', { name: 'What for' })).toHaveValue('Paper')
  await expect(page.getByLabel('Paid to')).toHaveValue('Muster <b>Supplier</b>')
  await expect(page.getByRole('textbox', { name: 'Amount' })).toHaveValue('119.00')
  const proposal = page.url()
  await page.getByRole('main').getByRole('link', { name: 'Expenses' }).click()
  await expect(page).toHaveURL(/expenses$/)
  await page.goto(proposal)
  await expect(page.getByRole('textbox', { name: 'Amount' })).toHaveValue('119.00')
  await expectAccessible(page)
  await page.getByLabel('Paid on').fill('2026-03-04')
  await page.getByRole('combobox', { name: 'Paid from' }).selectOption({ index: 1 })
  await page.getByRole('combobox', { name: 'Category' }).selectOption('work_equipment')
  await page.getByRole('button', { name: 'Book expense' }).click()
  await expect(page).toHaveURL(/expenses$/)
})

test('a received e-invoice without a proposal says why and leaves the form empty', async ({
  page,
  request,
}) => {
  await uploadReceipt(page, request, 'owed.xml')
  await expect(page.getByRole('main')).toContainText('You owe the VAT yourself (reverse charge).')
  await expect(page.getByRole('textbox', { name: 'What for' })).toHaveValue('')
  await expect(page.getByRole('textbox', { name: 'Amount' })).toHaveValue('')
  await expectAccessible(page)
})

test('one VAT group for several items uses the summary and keeps a manual edit', async ({
  page,
  request,
}) => {
  await page.route('**/receipts/*/e-invoice', async (route) => {
    const response = await route.fetch()
    const json = await response.json()
    json.invoice.lines = [
      { ...json.invoice.lines[0], name: 'Ink', net_cents: 5000 },
      { ...json.invoice.lines[0], name: 'Pens', net_cents: 5000 },
    ]
    json.invoice.line_count = 2
    await route.fulfill({ response, json })
  })
  await uploadReceipt(page, request, 'group.xml')
  const line = page.getByLabel('What for')
  await expect(line).toHaveValue('Muster Supplier S-7')
  await expect(line).toHaveAccessibleDescription('From the e-invoice')
  await line.fill('Supplies')
  await expect(line).toHaveAccessibleDescription('')
  await expect(page.getByLabel('Paid on')).toHaveValue('')
  await expect(page.getByRole('combobox', { name: 'Paid from' })).toHaveValue('')
  await expect(page.getByRole('combobox', { name: 'Category' })).toHaveValue('')
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download', exact: true }).click()
  expect((await download).suggestedFilename()).toBe('group.xml')
})

test('a PDF that holds a broken e-invoice shows its warnings beside the document', async ({
  page,
  request,
}) => {
  let checked = true
  await page.route('**/receipts/*/content', (route) =>
    route.fulfill({ body: softwareReceipt(), contentType: 'application/pdf' }),
  )
  await page.route('**/receipts/*/e-invoice', async (route) => {
    const response = await route.fetch()
    const { proposal, ...json } = await response.json()
    expect(proposal).toBeTruthy()
    await route.fulfill({
      response,
      json: {
        ...json,
        no_proposal_reason: 'reverse_charge',
        rules_checked: checked,
        violated_rules: checked ? ['BR-CO-15'] : [],
      },
    })
  })
  await uploadReceipt(page, request, 'software.pdf', 'application/pdf')
  const main = page.getByRole('main')
  await expect(page.locator('canvas')).toBeVisible()
  await expect(main).toContainText('The e-invoice breaks rules of the format (BR-CO-15).')
  await expect(main).toContainText('You owe the VAT yourself (reverse charge).')
  await expect(page.getByRole('textbox', { name: 'Amount' })).toHaveValue('')
  await expectAccessible(page)
  checked = false
  await page.reload()
  await expect(main).toContainText('The rules of the format were not checked.')
  await expect(main).not.toContainText('breaks rules')
})

test('the VAT of the invoice survives a category without input VAT', async ({ page, request }) => {
  await page.route('**/receipts/*/e-invoice', async (route) => {
    const response = await route.fetch()
    const json = await response.json()
    json.proposal.lines[0].vat_cents = 1902
    await route.fulfill({ response, json })
  })
  await uploadReceipt(page, request, 'rounded.xml')
  const category = page.getByRole('combobox', { name: 'Category' })
  const rate = page.getByRole('combobox', { name: 'VAT' })
  const tax = page.getByRole('textbox', { name: 'VAT on the receipt', includeHidden: true })
  await category.selectOption('work_equipment')
  await expect(tax).toHaveValue('19.02')
  for (const between of ['vat_payment', '']) {
    await category.selectOption(between)
    await category.selectOption('work_equipment')
    await expect(rate).toHaveValue('1900')
    await expect(tax).toHaveValue('19.02')
  }
  // The tax of the invoice belongs to its amount, so another amount gets the computed tax.
  await page.getByRole('textbox', { name: 'Amount' }).fill('238.00')
  await category.selectOption('vat_payment')
  await category.selectOption('work_equipment')
  await expect(tax).toHaveValue('38.00')
})

test('booking without an account names the missing field', async ({ page, request }) => {
  await uploadReceipt(page, request, 'r.xml')
  await page.getByLabel('Paid on').fill('2026-03-04')
  await page.getByRole('combobox', { name: 'Category' }).selectOption('work_equipment')
  const account = page.getByRole('combobox', { name: 'Paid from' })
  const save = page.getByRole('button', { name: 'Book expense' })
  await save.click()
  await expect(account).toBeFocused()
  await expect(account).toHaveAccessibleDescription('Fill in this field.')
  await expect(page).toHaveURL(/expenses\/new/)
  await expectAccessible(page)
  await account.selectOption({ index: 1 })
  await save.click()
  await expect(page).toHaveURL(/expenses$/)
})
