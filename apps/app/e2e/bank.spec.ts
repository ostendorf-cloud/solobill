// SPDX-License-Identifier: Elastic-2.0

import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

const file = (name: string) => ({ name, mimeType: 'application/xml', buffer: Buffer.from('<Document/>') })
const headers = { cookie: 'mock_session=1' }

let business: string
test.beforeEach(async ({ page, context, request }) => {
  void page
  business = (await (await request.post(`${apiOrigin}/__mock/example`)).json()).business
  await request.post(`${apiOrigin}/v1/businesses/${business}/money-accounts`, {
    headers,
    data: { name: 'Business account', type: 'bank' },
  })
  await signIn(context)
})

test('a file is imported and its transactions are matched, split and marked', async ({ page }) => {
  await page.goto(`/en-US/businesses/${business}/bank`)
  await expect(page.getByText('No bank file yet')).toBeVisible()
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Import file' }).first().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Import file' }).click()
  await expect(dialog).toContainText('Fill in this field.')
  await dialog.getByLabel('File', { exact: true }).setInputFiles(file('march.xml'))
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Import file' }).click()
  await expect(dialog).toBeHidden()

  const main = page.getByRole('main')
  await expect(main).toContainText('3 added')
  await expect(main).toContainText('The balance of €1,000.00 on Mar 31, 2026 agrees')
  const rows = page.getByRole('list', { name: 'Transactions' }).getByRole('listitem')
  await expect(rows).toHaveCount(3)
  await expect(rows.first()).toContainText('Max Mustermann')
  await expectAccessible(page)

  // Confirm a suggestion.
  await rows.filter({ hasText: 'Testbäckerei' }).getByRole('link').click()
  await page.getByRole('button', { name: 'Record payment RE-20260001' }).click()
  await expect(dialog.getByRole('textbox', { name: 'Amount (EUR)' })).toHaveValue('223.13')
  await expect(dialog.getByLabel('Payment date')).toHaveValue('2026-03-10')
  await expect(dialog).toContainText('Business account')
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Record payment' }).click()
  await expect(dialog).toBeHidden()
  await expect(main).toContainText('Payment of an invoice')
  await expect(main).toContainText('Settled')
  await expectAccessible(page)

  // Split one transaction over two invoices.
  await page.getByRole('link', { name: 'Bank', exact: true }).first().click()
  await expect(rows).toHaveCount(2)
  await rows.filter({ hasText: 'Muster & Partner' }).getByRole('link').click()
  await page.getByRole('button', { name: 'Record payment RE-20260003' }).click()
  await expect(dialog.getByRole('textbox', { name: 'Amount (EUR)' })).toHaveValue('2430.58')
  await dialog.getByRole('button', { name: 'Record payment' }).click()
  await expect(main).toContainText('Not yet booked: €285.60')
  await page.getByRole('button', { name: 'Record payment RE-20260004' }).click()
  await expect(dialog.getByRole('textbox', { name: 'Amount (EUR)' })).toHaveValue('285.60')
  await dialog.getByRole('button', { name: 'Record payment' }).click()
  await expect(main).toContainText('Settled')
  await page
    .getByRole('button', { name: /^Remove match/ })
    .first()
    .click()
  await expect(main).toContainText('Not yet booked')
  await page.getByRole('button', { name: /^Confirm match/ }).click()
  await expect(main).toContainText('Settled')

  // Mark one as private. The filter stays in the address.
  await page.goto(`/en-US/businesses/${business}/bank`)
  await rows.first().getByRole('link').click()
  await page.getByRole('button', { name: 'Mark as private' }).click()
  await expect(main).toContainText('Private')
  await expect(page.getByRole('button', { name: 'Remove mark' })).toBeVisible()
  await expectAccessible(page)
})

test('another invoice is chosen by hand, also when the dialog opens again', async ({ page, request }) => {
  const account = await request.get(`${apiOrigin}/v1/businesses/${business}/money-accounts`, { headers })
  const id = (await account.json()).items[0].id
  await request.post(`${apiOrigin}/v1/businesses/${business}/money-accounts/${id}/bank-imports`, {
    headers,
    multipart: { file: file('march.xml') },
  })
  await page.goto(`/en-US/businesses/${business}/bank`)
  await page.getByRole('link', { name: /Testbäckerei/ }).click()
  const dialog = page.getByRole('dialog')
  const invoice = dialog.getByRole('combobox', { name: 'Invoice' })
  await page.getByRole('button', { name: 'Pay another invoice' }).click()
  await expect(invoice).not.toHaveValue('')
  await expectAccessible(page)
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()

  // The invoices are in the cache now.
  await page.getByRole('button', { name: 'Pay another invoice' }).click()
  await expect(invoice).not.toHaveValue('')
  const option = invoice.getByRole('option', { name: /RE-20260003/ })
  await invoice.selectOption((await option.getAttribute('value'))!)
  await dialog.getByRole('button', { name: 'Use invoice' }).click()
  // The invoice has more open than the transaction, so the whole transaction is proposed.
  await expect(dialog.getByRole('textbox', { name: 'Amount (EUR)' })).toHaveValue('223.13')
})

test('the filter is in the address', async ({ page, request }) => {
  const account = await request.get(`${apiOrigin}/v1/businesses/${business}/money-accounts`, { headers })
  const id = (await account.json()).items[0].id
  await request.post(`${apiOrigin}/v1/businesses/${business}/money-accounts/${id}/bank-imports`, {
    headers,
    multipart: { file: file('march.xml') },
  })
  await page.goto(`/en-US/businesses/${business}/bank`)
  await page.getByRole('combobox', { name: 'Show' }).selectOption('settled')
  await expect(page).toHaveURL(/show=settled/)
  await expect(page.getByText('No settled transaction yet.')).toBeVisible()
  await page.reload()
  await expect(page.getByRole('combobox', { name: 'Show' })).toHaveValue('settled')
})

test('an expense takes a receipt and the values of the transaction', async ({ page, request }) => {
  const account = await request.get(`${apiOrigin}/v1/businesses/${business}/money-accounts`, { headers })
  const id = (await account.json()).items[0].id
  await request.post(`${apiOrigin}/v1/businesses/${business}/money-accounts/${id}/bank-imports`, {
    headers,
    multipart: { file: file('march.xml') },
  })
  await page.goto(`/en-US/businesses/${business}/bank`)
  await page.getByRole('link', { name: /Max Mustermann/ }).click()
  await page.getByRole('button', { name: 'Book expense' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('No receipt is stored yet.')
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Upload receipt' }).click()
  await dialog
    .getByLabel('File', { exact: true })
    .setInputFiles({ name: 'paper.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.7\n') })
  await dialog.getByRole('checkbox').check()
  await dialog.getByRole('button', { name: 'Upload receipt' }).click()

  await expect(page).toHaveURL(/expenses\/new\?receipt=.+&transaction=/)
  await expect(page.getByRole('textbox', { name: 'Description' })).toHaveValue('Max Mustermann, Pocket money')
  await expect(page.getByRole('textbox', { name: 'Amount' })).toHaveValue('50.00')
  await expect(page.getByLabel('Payment date')).toHaveValue('2026-03-15')
  await page.getByRole('combobox', { name: 'Category' }).selectOption('work_equipment')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Book expense' }).click()
  await expect(page).toHaveURL(/\/bank\/[^/]+$/)
  await expect(page.getByRole('main')).toContainText('Settled')
  await page.getByRole('link', { name: 'Max Mustermann, Pocket money', exact: true }).click()
  await expect(page.getByText('paper.pdf', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Save receipt' })).toBeDisabled()
})

test.describe('a refused file', () => {
  test.use({ allowStatuses: [401, 400] })

  test('a file with other columns is refused with their names', async ({ page }) => {
    await page.goto(`/en-US/businesses/${business}/bank`)
    await page.getByRole('button', { name: 'Import file' }).first().click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('File', { exact: true }).setInputFiles(file('columns.csv'))
    await dialog.getByRole('button', { name: 'Import file' }).click()
    await expect(dialog.getByRole('alert')).toContainText(
      'Unknown or repeated: Betrag. Missing: Amount (EUR).',
    )
    await expectAccessible(page)
  })
})

test('a reader sees the transactions and no action', async ({ page, request }) => {
  const account = await request.get(`${apiOrigin}/v1/businesses/${business}/money-accounts`, { headers })
  const id = (await account.json()).items[0].id
  await request.post(`${apiOrigin}/v1/businesses/${business}/money-accounts/${id}/bank-imports`, {
    headers,
    multipart: { file: file('march.xml') },
  })
  await request.post(`${apiOrigin}/__mock/role?role=read_only`)
  await page.goto(`/en-US/businesses/${business}/bank`)
  await expect(page.getByRole('button', { name: 'Import file' })).toHaveCount(0)
  await page.getByRole('link', { name: /Testbäckerei/ }).click()
  await expect(page.getByRole('heading', { name: 'Suggestions' })).toBeVisible()
  await expect(
    page.getByRole('button', { name: /Record|Confirm|Mark as|Book expense|Pay another/ }),
  ).toHaveCount(0)
})

test('without an encryption key the page says that the connection is off', async ({ page }) => {
  await page.goto(`/en-US/businesses/${business}/bank`)
  await page.getByRole('link', { name: 'Bank connection' }).click()
  await expect(page.getByRole('main')).toContainText('The operator of this installation has to set')
  await expect(page.getByRole('main')).toContainText('import a file')
  await expect(page.getByRole('button', { name: 'Connect bank' })).toBeHidden()
  await expectAccessible(page)
})

test('an application is added, a bank connected and its account assigned', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/bank`)
  await page.goto(`/en-US/businesses/${business}/bank/connection`)
  const main = page.getByRole('main')
  await expect(main).toContainText('/v1/bank-callback')
  await expectAccessible(page)

  await page.getByLabel('Application ID').fill('mock-application')
  await page.getByLabel('Private key').setInputFiles(file('not-a-key.pem'))
  await expect(main).toContainText('This file is no private key.')
  await page.getByLabel('Private key').setInputFiles({
    name: 'app.pem',
    mimeType: 'application/x-pem-file',
    buffer: Buffer.from('-----BEGIN PRIVATE KEY-----\nbW9jaw==\n-----END PRIVATE KEY-----\n'),
  })
  await page.getByRole('button', { name: 'Save application' }).click()
  await expect(main).toContainText('mock-application')

  await page.getByRole('button', { name: 'Show banks' }).click()
  await page.getByLabel('Bank', { exact: true }).selectOption('Test Sparkasse')
  // The kind of account is asked only when the bank has both.
  await expect(page.getByLabel('Kind of account')).toBeHidden()
  await page.getByLabel('Bank', { exact: true }).selectOption('Muster Bank')
  await expect(page.getByLabel('Kind of account')).toHaveValue('business')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Connect bank' }).click()

  // Back from the bank the dialog opens by itself.
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('Do this now.')
  await expect(dialog).toContainText('cannot be deleted')
  await expect(dialog).toContainText('Not in euros')
  await expectAccessible(page)
  await dialog.getByLabel(/Current account/).selectOption({ label: 'Business account' })
  await dialog.getByRole('button', { name: 'Save and read' }).click()
  await expect(dialog).toBeHidden()
  // The page asks again while the sync waits.
  await expect(main).toContainText('3 transactions imported', { timeout: 10_000 })
  await expect(main).toContainText('Business account, read until')
  await expectAccessible(page)

  await page.getByRole('button', { name: /^Sync now/ }).click()
  await expect(main).toContainText('No new transaction', { timeout: 10_000 })

  await page.getByRole('link', { name: 'Bank', exact: true }).first().click()
  await expect(main).toContainText('Bank connection: Muster Bank')
  await expect(main).not.toContainText('nothing to compare')
  await expect(page.getByRole('list', { name: 'Transactions' }).getByRole('listitem')).toHaveCount(3)
})

test('the banner names a consent that ends or has ended and a failed sync', async ({ page, request }) => {
  const banner = page.getByRole('region', { name: 'Bank connection needs attention' })
  for (const [state, text] of [
    ['ending', 'The consent for Muster Bank ends on'],
    ['ended', 'The consent for Muster Bank has ended.'],
    ['failed', 'The last sync of Muster Bank failed.'],
  ]) {
    await request.post(`${apiOrigin}/__mock/bank?consent=${state}`)
    await page.goto(`/en-US/businesses/${business}/invoices`)
    await expect(banner).toContainText(text!)
  }
  await expectAccessible(page)
  await banner.getByRole('link', { name: 'Open the bank connection' }).click()
  await expect(page.getByRole('main')).toContainText('The bank did not answer.')
  // The page says it on the connection, so the banner is not there.
  await expect(banner).toBeHidden()
})

test('a reader sees the connection and can change nothing, on a narrow screen', async ({ page, request }) => {
  await page.setViewportSize({ width: 360, height: 800 })
  await request.post(`${apiOrigin}/__mock/bank?consent=ending`)
  await request.post(`${apiOrigin}/__mock/role?role=read_only`)
  await page.goto(`/en-US/businesses/${business}/bank/connection`)
  const main = page.getByRole('main')
  await expect(main).toContainText('Muster Bank')
  await expect(main).toContainText('The consent ends soon.')
  for (const name of [/^Sync now/, /^Renew consent/, /^Remove/, /^Assign accounts/, 'Show banks'])
    await expect(main.getByRole('button', { name })).toHaveCount(0)
  await expectAccessible(page)

  await page.goto(`/de-DE/businesses/${business}/bank/connection`)
  await expect(main).toContainText('Die Zustimmung endet bald.')
  await expectAccessible(page)
})
