// SPDX-License-Identifier: Elastic-2.0

import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

const receipt = { name: 'laptop.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.7\n') }

let business: string
test.beforeEach(async ({ page, context, request }) => {
  void page
  business = (await (await request.post(`${apiOrigin}/__mock/seed`)).json()).business
  await signIn(context)
})

test('a purchase is booked, registered and disposed of', async ({ page, request }) => {
  await request.post(`${apiOrigin}/v1/businesses/${business}/money-accounts`, {
    headers: { cookie: 'mock_session=1' },
    data: { name: 'Business account', type: 'bank' },
  })
  await page.goto(`/en-US/businesses/${business}/assets`)
  await expect(page.getByText('No assets yet')).toBeVisible()
  await expectAccessible(page)

  await page.goto(`/en-US/businesses/${business}/expenses`)
  await page.getByRole('button', { name: 'Upload receipt' }).first().click()
  const upload = page.getByRole('dialog')
  await upload.getByLabel('File', { exact: true }).setInputFiles(receipt)
  await upload.getByRole('checkbox', { name: 'I know that I cannot remove this file.' }).check()
  await upload.getByRole('button', { name: 'Upload receipt' }).click()
  await page.getByLabel('Payment date').fill('2026-03-04')
  await page.getByRole('combobox', { name: 'Money account' }).selectOption({ index: 1 })
  await page.getByLabel('Paid to').fill('Shop')
  await page.getByLabel('What for').fill('Laptop')
  await page.getByRole('combobox', { name: 'Category' }).selectOption('asset_purchase')
  await expect(page.getByRole('main')).toContainText('This is not deducted now.')
  await page.getByRole('textbox', { name: 'Amount' }).fill('1785.00')
  await page.getByRole('button', { name: 'Book expense' }).click()
  await expect(page.getByRole('main')).toContainText('The expense is booked.')
  await expectAccessible(page)

  await page.getByRole('link', { name: 'Add €1,785.00 to the register' }).click()
  await expect(page.getByRole('textbox', { name: 'Name' })).toHaveValue('Laptop')
  await expect(page.getByRole('textbox', { name: 'Amount' })).toHaveValue('1785.00')
  const method = page.getByRole('combobox', { name: 'Depreciation method' })
  // 1,500.00 without VAT is too much for a low-value asset and for the pool.
  await expect(method.getByRole('option', { name: 'Low-value asset' })).toHaveCount(0)
  await expect(method.getByRole('option', { name: 'Pool' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Add to the register' }).click()
  await expect(page.getByRole('textbox', { name: 'Useful life in months' })).toBeFocused()
  await page.getByRole('textbox', { name: 'Useful life in months' }).fill('36')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Add to the register' }).click()

  await expect(page).toHaveURL(/assets$/)
  await expect(page.getByRole('heading', { name: 'Purchases without an entry' })).toBeHidden()
  await expectAccessible(page)
  await page.getByRole('link', { name: 'Laptop' }).click()
  await expect(page.getByRole('heading', { name: 'Depreciation by year' })).toBeVisible()
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Record disposal' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('Sale of an asset')
  await dialog.getByRole('combobox', { name: 'What happened' }).selectOption('withdrawal')
  await dialog.getByRole('button', { name: 'Record disposal' }).click()
  await expect(dialog.getByRole('textbox', { name: 'Value at the withdrawal' })).toBeFocused()
  await dialog.getByRole('textbox', { name: 'Value at the withdrawal' }).fill('500.00')
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Record disposal' }).click()
  await expect(page.getByRole('main')).toContainText('Taken for private use')
  await expect(page.getByRole('main')).toContainText('Value left at the disposal')

  await page.getByRole('button', { name: 'Reverse disposal' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Reverse disposal' }).click()
  await expect(page.getByRole('button', { name: 'Record disposal' })).toBeVisible()
})

test('an asset from before Solobill is entered', async ({ page }) => {
  await page.goto(`/en-US/businesses/${business}/assets`)
  await page.getByRole('link', { name: 'Bought before you used Solobill' }).click()
  await page.getByRole('textbox', { name: 'Name' }).fill('Camera')
  await page.getByLabel('Date of purchase').fill('2024-04-01')
  await page.getByRole('combobox', { name: 'Depreciation method' }).selectOption('degressive')
  await page.getByRole('textbox', { name: 'Price the depreciation starts from' }).fill('10000.00')
  await page.getByRole('textbox', { name: 'Useful life in months' }).fill('84')
  await page.getByRole('textbox', { name: 'First year in Solobill' }).fill('2026')
  await page.getByRole('textbox', { name: 'Value left on January 1' }).fill('6800.00')
  await expectAccessible(page)
  // Leaving with input asks first.
  await page.getByRole('link', { name: 'Assets' }).last().click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('button', { name: 'Add to the register' }).click()
  await expect(page).toHaveURL(/assets$/)
  await expect(page.getByRole('link', { name: 'Camera' })).toBeVisible()
  await page.getByRole('combobox', { name: 'Year' }).selectOption('2025')
  await expect(page).toHaveURL(/year=2025/)
  await expect(page.getByRole('main')).toContainText('Nothing in this year')
  await page.getByRole('combobox', { name: 'Year' }).selectOption('2026')
  await expect(page.getByRole('main')).toContainText('Depreciation of movable assets')
  await expectAccessible(page)
})

// The page of the form keeps the list it has read. After a reversal it must not start from that one.
test('the form starts with what the purchase has left after a reversal', async ({ page, request }) => {
  await request.post(`${apiOrigin}/v1/businesses/${business}/money-accounts`, {
    headers: { cookie: 'mock_session=1' },
    data: { name: 'Business account', type: 'bank' },
  })
  await page.goto(`/en-US/businesses/${business}/expenses`)
  await page.getByRole('button', { name: 'Upload receipt' }).first().click()
  const upload = page.getByRole('dialog')
  await upload.getByLabel('File', { exact: true }).setInputFiles(receipt)
  await upload.getByRole('checkbox', { name: 'I know that I cannot remove this file.' }).check()
  await upload.getByRole('button', { name: 'Upload receipt' }).click()
  await page.getByLabel('Payment date').fill('2026-03-04')
  await page.getByRole('combobox', { name: 'Money account' }).selectOption({ index: 1 })
  await page.getByLabel('Paid to').fill('Shop')
  await page.getByLabel('What for').fill('Laptop')
  await page.getByRole('combobox', { name: 'Category' }).selectOption('asset_purchase')
  await page.getByRole('textbox', { name: 'Amount' }).fill('1000.00')
  await page.getByRole('button', { name: 'Book expense' }).click()

  // From here on without a page load, which would empty the cache.
  await page.getByRole('link', { name: 'Add €1,000.00 to the register' }).click()
  await page.getByRole('textbox', { name: 'Amount' }).fill('300.00')
  await page.getByRole('textbox', { name: 'Useful life in months' }).fill('36')
  await page.getByRole('button', { name: 'Add to the register' }).click()
  await expect(page).toHaveURL(/assets$/)
  await page.getByRole('link', { name: 'Laptop', exact: true }).click()
  await page.getByRole('button', { name: 'Reverse entry' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Reverse entry' }).click()
  await expect(page.getByText('Entry reversed')).toBeVisible()
  await page.getByRole('link', { name: 'Assets' }).last().click()
  await page.getByRole('link', { name: 'Add to the register Laptop' }).click()

  await expect(page.getByRole('main')).toContainText('€1,000.00 of this purchase have no entry.')
  await expect(page.getByRole('textbox', { name: 'Amount' })).toHaveValue('1000.00')
})
