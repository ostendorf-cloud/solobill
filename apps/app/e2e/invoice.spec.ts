// SPDX-License-Identifier: Elastic-2.0

import { readFile } from 'node:fs/promises'
import { sampleDocument } from './document.ts'
import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'
import type { Page } from '@playwright/test'

/** Opens a page of the business through the sidebar, which a phone hides behind a button. */
async function navigate(page: Page, name: string) {
  if (page.viewportSize()!.width < 768) await page.getByRole('button', { name: 'Toggle the sidebar' }).click()
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name }).click()
}

/** Takes a single day, which is not one of the months to choose from. */
async function serviceOn(page: Page, day: string) {
  await page.getByRole('combobox', { name: 'Service' }).selectOption('other')
  await page.getByLabel('Service date from').fill(day)
}

test.use({ allowStatuses: [401, 400] })
// The long path checks every view with axe in both color modes.
test.describe.configure({ timeout: 90_000 })

test('from a new business to the PDF of an issued invoice', async ({ page }) => {
  await page.goto('/en-US/')
  await expect(page).toHaveURL(/\/en-US\/sign-in$/)
  await expect(page.getByText('Solobill', { exact: true })).toBeVisible()
  await expect(page).toHaveTitle(/Solobill$/)
  const manifest = await page.locator('link[rel="manifest"]').evaluate((link: HTMLLinkElement) => link.href)
  expect(new URL(manifest).pathname).toBe('/manifest.json')
  expect(await (await page.request.get(manifest)).json()).toMatchObject({
    name: 'Solobill',
    short_name: 'Solobill',
    scope: './',
    start_url: './',
  })
  await expectAccessible(page)
  await page.getByRole('button', { name: /^Sign in with Example ID$/ }).click()

  await expect(page.getByRole('heading', { level: 1, name: 'Your businesses' })).toBeVisible()
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Create business' }).click()
  await page.getByRole('textbox', { name: 'Legal name' }).fill('Erika Muster IT')
  await page.getByRole('combobox', { name: 'VAT regime' }).selectOption('standard')
  await page.getByLabel('Applies from').fill('2026-01-01')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Create business' }).click()

  await expect(page.getByRole('heading', { level: 1, name: 'Overview' })).toBeVisible()
  await expect(page).toHaveURL(/\/businesses\/[^/]+$/)
  await expect(page.getByRole('main')).toContainText('All done')
  await expectAccessible(page)
  if (page.viewportSize()!.width >= 768) {
    await expect(page.getByRole('complementary').getByText('Solobill', { exact: true })).toBeVisible()
  }
  await navigate(page, 'Customers')
  await expect(page.getByText('No customers yet')).toBeVisible()
  await page.getByRole('link', { name: 'Create customer' }).first().click()
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill('Beispiel GmbH')
  await page.getByRole('textbox', { name: 'City' }).fill('Hamburg')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Create customer' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Beispiel GmbH' })).toBeVisible()

  await navigate(page, 'Invoices')
  await page.getByRole('link', { name: 'New invoice' }).first().click()
  await page.getByRole('combobox', { name: 'Customer', exact: true }).selectOption({ label: 'Beispiel GmbH' })
  await page.getByLabel('Subject', { exact: true }).fill('Summer workshop')
  await expect(page.getByRole('combobox', { name: 'Payment term', exact: true })).toHaveValue(
    '0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e',
  )
  await page.getByRole('combobox', { name: 'Payment term', exact: true }).selectOption({ label: 'Bar' })
  await expect(page.getByText(/Issuing records the full/)).toBeVisible()
  await page.getByRole('combobox', { name: 'Payment term', exact: true }).selectOption({ label: '14 Tage' })
  await page.getByRole('textbox', { name: 'Description' }).fill('Consulting')
  await page.getByRole('textbox', { name: 'Quantity' }).fill('2.5')
  await page.getByRole('textbox', { name: 'Unit price (EUR)' }).fill('90')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Keep as draft' }).click()

  await expect(page.getByRole('heading', { level: 1, name: 'Draft invoice' })).toBeVisible()
  await expect(page.getByRole('main')).toContainText('€267.75')
  await expectAccessible(page)

  // Issuing names what the invoice and the business still lack.
  await page.getByRole('button', { name: 'Issue', exact: true }).click()
  await expectAccessible(page)
  await page.getByRole('alertdialog').getByRole('button', { name: 'Issue invoice' }).click()
  const alert = page.getByRole('alert').filter({ hasText: 'cannot be issued yet' })
  await expect(alert).toContainText('Your business: Tax number is missing.')
  await expect(alert).toContainText('Service period is missing.')
  await expectAccessible(page)
  await alert.getByRole('link', { name: 'Change it in the business settings' }).click()
  await page.getByRole('textbox', { name: 'Tax number' }).fill('12/345/67890')
  await page.keyboard.press('Tab')
  await expect(page.getByText('Business data saved')).toBeVisible()

  await navigate(page, 'Invoices')
  await page.getByRole('link', { name: /Beispiel GmbH/ }).click()
  await page.getByRole('link', { name: 'Edit draft' }).click()
  await serviceOn(page, '2026-03-01')

  // The download saves the unsaved change first.
  await page.getByRole('button', { name: 'More details' }).click()
  const update = page.waitForResponse(
    (response) => response.request().method() === 'PUT' && response.url().includes('/invoices/'),
  )
  const preview = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download PDF' }).click()
  expect((await preview).suggestedFilename()).toBe('entwurf.pdf')

  const saved = await (await update).json()
  expect(saved.service_date_from).toBe('2026-03-01')
  const original = sampleDocument()
  await page.route('**/invoices/*/pdf', (route) =>
    route.fulfill({
      body: original,
      contentType: 'application/pdf',
      headers: { 'Content-Disposition': 'attachment; filename=RE-20260001.pdf' },
    }),
  )
  const issue = page.waitForRequest('**/issue')
  await page.getByRole('button', { name: 'Issue', exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Issue invoice' }).click()
  expect((await issue).postDataJSON().revision).toBe(saved.revision)
  await expect(page.getByRole('heading', { level: 1, name: 'Invoice RE-20260001' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Keep as draft' })).toHaveCount(0)
  await expectAccessible(page)

  if (page.viewportSize()!.width < 768) await page.getByRole('button', { name: 'Document preview' }).click()
  await expect(page.locator('canvas')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Email and history' })).toBeVisible()
  await expect(page.getByText('No payment yet')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Remove link' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Rotate clockwise' }).click()
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download PDF' }).click()
  const file = await download
  expect(file.suggestedFilename()).toBe('RE-20260001.pdf')
  expect((await readFile(await file.path())).equals(original)).toBe(true)
})

test('German input is read as German and unsaved input is not lost silently', async ({
  page,
  context,
  request,
}) => {
  const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  await signIn(context)
  await page.goto(`/de-DE/businesses/${ids.business}/invoices/${ids.invoice}`)
  await expect(page.getByRole('textbox', { name: 'Menge' })).toHaveValue('2,5')
  await page.getByRole('textbox', { name: 'Einzelpreis (EUR)' }).fill('1.5')
  await page.getByRole('button', { name: 'Als Entwurf behalten' }).click()
  await expect(page.getByRole('textbox', { name: 'Einzelpreis (EUR)' })).toBeFocused()
  await page.getByRole('textbox', { name: 'Einzelpreis (EUR)' }).fill('1.000,50')
  await page.getByRole('link', { name: 'Rechnungen' }).first().click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Abbrechen' }).click()
  await page.getByRole('button', { name: 'Als Entwurf behalten' }).click()
  await expect(page.getByRole('main')).toContainText('2.976,49 €')
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Weitere Angaben' }).click()
  await page.getByRole('button', { name: 'Entwurf löschen' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Entwurf löschen' }).click()
  await expect(page.getByText('Noch keine Rechnungen')).toBeVisible()
})

test('from a quote to an invoice, its correction and its cancellation', async ({
  page,
  context,
  request,
}) => {
  const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  await request.post(`${apiOrigin}/__mock/tax-number`)
  await signIn(context)
  await page.goto(`/en-US/businesses/${ids.business}/quotes`)
  await expect(page.getByText('No quotes yet')).toBeVisible()
  await expectAccessible(page)
  await page.getByRole('link', { name: 'New quote' }).first().click()
  await page.getByRole('combobox', { name: 'Customer', exact: true }).selectOption({ label: 'Beispiel GmbH' })
  await page.getByRole('button', { name: 'More details' }).click()
  await page.getByLabel('Valid until').fill('2026-04-30')
  await page.getByRole('textbox', { name: 'Description' }).fill('Consulting')
  await page.getByRole('textbox', { name: 'Quantity' }).fill('10')
  await page.getByRole('textbox', { name: 'Unit price (EUR)' }).fill('100')
  await page.getByRole('button', { name: 'More for line 1' }).click()
  await page.getByRole('combobox', { name: 'Line discount' }).selectOption('percent')
  await page.getByRole('textbox', { name: 'Discount in percent' }).fill('10')
  await page.getByRole('button', { name: 'Introduction, closing text and discount' }).click()
  await page.getByRole('combobox', { name: 'Discount on the whole document' }).selectOption('amount')
  await page.getByRole('textbox', { name: 'Discount (EUR)' }).fill('100')
  await page.getByLabel('Reason for line discount').fill('Volume')
  await page.getByLabel('Reason for document discount').fill('Loyalty')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Keep as draft' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Draft quote' })).toBeVisible()
  await page.getByRole('button', { name: 'More for line 1' }).click()
  await expect(page.getByLabel('Reason for line discount')).toHaveValue('Volume')
  await page.getByRole('button', { name: 'Introduction, closing text and discount' }).click()
  await page.getByLabel('Reason for document discount').fill('Returning customer')
  await page.getByRole('button', { name: 'Keep as draft' }).click()
  await expect(page.getByRole('main')).toContainText('€952.00')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Issue', exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Issue quote' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Quote AN-20260001' })).toBeVisible()
  await expect(page.getByRole('main')).toContainText('Discount 10%')
  const reason = page.getByText('Returning customer', { exact: true })
  await expect(reason).toBeVisible()
  expect(
    await reason.evaluate((element) => {
      const range = document.createRange()
      range.selectNodeContents(element)
      return range.getClientRects().length
    }),
  ).toBe(1)
  await expect(page.getByRole('main')).toContainText('Volume')
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Create invoice' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Draft invoice' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Made from quote AN-20260001' })).toBeVisible()
  await serviceOn(page, '2026-03-01')
  await page.getByRole('button', { name: 'Issue', exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Issue invoice' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Invoice RE-20260001' })).toBeVisible()
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Correct invoice' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Draft correction' })).toBeVisible()
  await expect(page.getByRole('combobox', { name: 'Customer', exact: true })).toHaveCount(0)
  await expectAccessible(page)
  // A correction keeps the regime of the day of its invoice, so the notice does not speak of today.
  await request.post(`${apiOrigin}/__mock/regime-changed`)
  await page.reload()
  await expect(page.getByRole('main')).toContainText('the date of the corrected invoice')
  await expect(page.getByRole('main')).not.toContainText('Today it is')
  await page.getByRole('textbox', { name: 'Quantity' }).fill('8')
  await page.getByRole('button', { name: 'Issue', exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Issue correction' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Correction RE-20260001-1' })).toBeVisible()
  await expectAccessible(page)

  await page.getByRole('link', { name: 'Corrects invoice RE-20260001' }).click()
  await expect(page.getByRole('button', { name: 'Correct invoice' })).toHaveCount(0)
  await page.getByRole('link', { name: /Replaced by RE-20260001-1/ }).click()

  await page.getByRole('button', { name: 'Cancel invoice' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Draft cancellation' })).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Description' })).toHaveCount(0)
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Issue', exact: true }).click()
  await expect(page.getByRole('alertdialog')).toContainText('canceled in full. This cannot be undone.')
  await expectAccessible(page)
  await page.getByRole('alertdialog').getByRole('button', { name: 'Issue cancellation' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Cancellation RE-20260001-2' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Correct invoice' })).toHaveCount(0)
  await expectAccessible(page)

  await navigate(page, 'Invoices')
  await expect(page.getByRole('main')).toContainText('Superseded')
  await expect(page.getByRole('main')).toContainText('Canceled')
  await expectAccessible(page)
})

test('payments, a write-off and other income', async ({ page, context, request }) => {
  const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  await request.post(`${apiOrigin}/__mock/tax-number`)
  await signIn(context)
  await page.goto(`/en-US/businesses/${ids.business}/invoices/${ids.invoice}`)
  await serviceOn(page, '2026-03-01')
  await page.getByRole('button', { name: 'Issue', exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Issue invoice' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Invoice RE-20260001' })).toBeVisible()
  await expect(page.getByText('No payment yet')).toBeVisible()
  await expectAccessible(page)

  // Without a money account the dialog says so and links to the settings.
  await page.getByRole('button', { name: 'Record payment' }).click()
  await expectAccessible(page)
  await page.getByRole('link', { name: 'Open the money accounts' }).click()
  await expect(page.getByText('No money account yet')).toBeVisible()
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Create money account' }).click()
  await page.getByRole('textbox', { name: 'Name' }).fill('Business account')
  await expectAccessible(page)
  await page.getByRole('dialog').getByRole('button', { name: 'Create money account' }).click()
  await expect(page.getByText('Money account saved')).toBeVisible()
  await expectAccessible(page)

  await page.goto(`/en-US/businesses/${ids.business}/invoices/${ids.invoice}`)
  const main = page.getByRole('main')
  const dialog = page.getByRole('dialog')
  await page.getByRole('button', { name: 'Record payment' }).click()
  await expect(dialog.getByRole('textbox', { name: 'Amount (EUR)' })).toHaveValue('267.75')
  await dialog.getByRole('textbox', { name: 'Amount (EUR)' }).fill('100')
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Record payment' }).click()
  await expect(main.getByText('Partly paid')).toBeVisible()
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Write off rest' }).click()
  await dialog.getByRole('textbox', { name: 'Reason' }).fill('Bank fee')
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Write off rest' }).click()
  await expect(main.getByText('Rest written off').first()).toBeVisible()
  await expectAccessible(page)

  await page.getByRole('button', { name: /^Reverse Write-off/ }).click()
  await expectAccessible(page)
  await page.getByRole('alertdialog').getByRole('button', { name: 'Reverse' }).click()
  await expect(main.getByText('Partly paid')).toBeVisible()

  await page.getByRole('button', { name: 'Record payment' }).click()
  await expect(dialog.getByRole('textbox', { name: 'Amount (EUR)' })).toHaveValue('167.75')
  await dialog.getByRole('button', { name: 'Record payment' }).click()
  await expect(main.getByText('Paid', { exact: true }).first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'Write off rest' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Record refund' })).toBeVisible()
  await expectAccessible(page)

  await navigate(page, 'Invoices')
  await expect(page.getByRole('heading', { level: 1, name: 'Invoices' })).toBeVisible()
  await expect(page.getByRole('link', { name: /Beispiel GmbH.*Paid/ })).toBeVisible()
  await expectAccessible(page)

  await navigate(page, 'Other income')
  await expect(page.getByText('No other income yet')).toBeVisible()
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Record income' }).first().click()
  await main.getByRole('textbox', { name: 'Description' }).fill('Old laptop')
  await main.getByRole('textbox', { name: 'Amount (EUR)' }).fill('119')
  await main.getByRole('combobox', { name: 'Category' }).selectOption('asset_sale')
  await expectAccessible(page)
  await main.getByRole('button', { name: 'Record income' }).click()
  await expect(main).toContainText('Sale of an asset, VAT 19%')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Reverse Old laptop' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Reverse' }).click()
  await expect(main.getByText('Reversal', { exact: true })).toBeVisible()
  await expectAccessible(page)
})

test('without a VAT period the form of a quote speaks of the draft', async ({ page, context, request }) => {
  const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  await request.post(`${apiOrigin}/__mock/no-regime`)
  await signIn(context)
  await page.goto(`/en-US/businesses/${ids.business}/quotes/new`)
  await expect(page.getByRole('alert')).toContainText('the draft cannot be saved')
})

test.describe('mail request recovery', () => {
  test.use({ allowStatuses: [401, 409, 503] })
  test('replay keeps the edited request and a stale copy needs fresh confirmation', async ({
    page,
    context,
    request,
  }) => {
    const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
    await request.post(`${apiOrigin}/__mock/tax-number`)
    await signIn(context)
    let pending: unknown
    const concurrentId = crypto.randomUUID()
    const attempts: Record<string, unknown>[] = []
    await page.route('**/mail-preview', (route) =>
      route.fulfill({
        json: {
          configured: true,
          attachment: 'RE.pdf',
          recipient: '',
          subject: 'Invoice',
          body: 'Hello',
          bcc: 'archive@example.org',
        },
      }),
    )
    await page.route('**/mail-attempts', async (route) => {
      if (route.request().method() === 'GET')
        return route.fulfill({ json: { items: attempts, next_cursor: '' } })
      if (!pending) {
        pending = route.request().postDataJSON()
        return route.fulfill({ status: 503, json: {} })
      }
      const submission = route.request().postDataJSON()
      if (!attempts.length) expect(submission).toEqual(pending)
      else {
        expect(submission.confirm_copy).toBe(true)
        expect(submission.expected_latest_id).toBe(attempts[0]?.id)
        if (attempts.length === 1) {
          attempts.unshift({ ...attempts[0], id: concurrentId, actor_id: 'other', state: 'unknown' })
          return route.fulfill({
            status: 409,
            contentType: 'application/problem+json',
            json: {
              status: 409,
              code: 'conflict',
              title: 'Check the relay settings and latest sending history',
            },
          })
        }
      }
      const row = {
        ...route.request().postDataJSON(),
        actor_id: 'member',
        created_at: '2026-03-01T10:00:00Z',
        expires_at: '2026-05-30T10:00:00Z',
        state: 'accepted',
      }
      attempts.unshift(row)
      await route.fulfill({ json: row })
    })
    await page.goto(`/en-US/businesses/${ids.business}/invoices/${ids.invoice}`)
    await serviceOn(page, '2026-03-01')
    await page.getByRole('button', { name: 'Issue', exact: true }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Issue invoice' }).click()
    await page.getByRole('button', { name: 'Email and history' }).press('Enter')
    await page.getByLabel('Recipient', { exact: true }).fill('buyer@example.org')
    await page.getByLabel('Subject', { exact: true }).fill('Edited')
    await page.getByRole('button', { name: 'Send email' }).dblclick()
    const replay = page.getByRole('button', { name: 'Retry the same request and send if needed' })
    await expect(replay).toBeVisible()
    await page.getByRole('button', { name: 'Email and history' }).click()
    await expect(replay).toBeEnabled()
    const recipient = page.getByLabel('Recipient', { exact: true })
    await expect(recipient).toHaveValue('buyer@example.org')
    await expect(recipient).toBeDisabled()
    await expect(page.getByLabel('Subject', { exact: true })).toHaveValue('Edited')
    await replay.click()
    await expect(page.getByRole('checkbox', { name: 'Send another copy' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Send email' })).toBeDisabled()
    expect(attempts).toHaveLength(1)
    expect(attempts[0]?.subject).toBe('Edited')

    const copy = page.getByRole('checkbox', { name: 'Send another copy' })
    const send = page.getByRole('button', { name: 'Send email' })
    await copy.check()
    await send.click()
    await page.getByRole('button', { name: 'Refresh and edit' }).click()
    await expect(
      page.getByText('Outcome unknown. Check the relay before sending again.', { exact: true }),
    ).toBeVisible()
    await expect(copy).not.toBeChecked()
    await expect(send).toBeDisabled()
    await copy.check()
    await send.click()
    await expect(page.getByRole('article')).toHaveCount(3)
    expect(attempts[0]?.expected_latest_id).toBe(concurrentId)
    await expectAccessible(page)
  })
})

test('a payment term refresh preserves a manual choice and edited text', async ({
  page,
  context,
  request,
}) => {
  const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  await signIn(context)
  await page.goto(`/en-US/businesses/${ids.business}/invoices/new`)
  await page.getByRole('combobox', { name: 'Customer', exact: true }).selectOption(ids.customer)
  const choice = page.getByRole('combobox', { name: 'Payment term', exact: true })
  await expect(choice).toHaveValue('0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e')
  await choice.selectOption('manual')
  const terms = page.getByRole('textbox', { name: 'Payment terms', exact: true })
  await terms.fill('As agreed')
  await page.route('**/payment-terms', async (route) => {
    const response = await route.fetch()
    const json = await response.json()
    json.items[0].is_default = false
    json.items[1].is_default = true
    json.items[1].name = 'Cash'
    await route.fulfill({ response, json })
  })
  await page.clock.setFixedTime(new Date(Date.now() + 60_000))
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await expect(choice).toContainText('Cash')
  await expect(choice).toHaveValue('manual')
  await expect(terms).toHaveValue('As agreed')
})

test.describe('write recovery', () => {
  test.use({ allowStatuses: [401, 503, 409] })
  const unavailable = {
    contentType: 'application/problem+json',
    status: 503,
    json: { title: 'unavailable', status: 503, code: 'unavailable' },
  }

  for (const draft of [true, false]) {
    test(`protect the ${draft ? 'draft' : 'customer'} during a save`, async ({ page, context, request }) => {
      const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
      await signIn(context)
      const path = `/businesses/${ids.business}/${draft ? 'invoices/' + ids.invoice : 'customers/' + ids.customer}`
      await page.goto('/en-US' + path)
      const field = page.getByRole('textbox', { name: draft ? 'Subject' : 'Name', exact: true })
      const save = page.getByRole('button', { name: draft ? 'Keep as draft' : 'Save customer' })
      const reference = page.getByLabel('Buyer reference', { exact: true })
      const customerFields = draft
        ? []
        : [
            reference,
            page.getByLabel('Payment term', { exact: true }),
            page.getByLabel('Invoice language', { exact: true }),
          ]
      const second = draft ? await context.newPage() : undefined
      if (second) {
        await second.goto(page.url())
        await second.getByLabel('Subject', { exact: true }).fill('Other tab')
      }
      await field.fill('First edit')
      const url = '/v1' + path
      const gate = Promise.withResolvers<null>()
      await page.route(
        url,
        async (route) => {
          const response = await route.fetch()
          await gate.promise
          await route.fulfill({ response })
        },
        { times: 1 },
      )
      const pending = page.waitForRequest(url)
      await save.click()
      await pending
      try {
        await expect(field).toBeDisabled()
        for (const control of customerFields) await expect(control).toBeDisabled()
        if (draft) await expect(page.getByRole('button', { name: 'Add line', exact: true })).toBeDisabled()
      } finally {
        gate.resolve(null)
      }
      await expect(field).toBeEditable()
      for (const control of customerFields) await expect(control).toBeEditable()
      await expect(field).toHaveValue('First edit')
      await field.fill('Later edit')
      if (!draft) await reference.fill('PO-42')
      await page.route(url, (route) => route.fulfill(unavailable), { times: 1 })
      await save.click()
      await expect(page.getByRole('alert')).toBeVisible()
      await expect(field).toBeEditable()
      for (const control of customerFields) await expect(control).toBeEditable()
      await expect(field).toHaveValue('Later edit')
      if (!draft) await expect(reference).toHaveValue('PO-42')
      const retry = page.waitForRequest(url)
      await save.click()
      if (draft) expect((await retry).postDataJSON().revision).toBe(2)
      await expect(page.getByRole('alert')).toBeHidden()
      await expect(field).toBeEditable()
      await page.reload()
      await expect(field).toHaveValue('Later edit')
      if (!draft) await expect(reference).toHaveValue('PO-42')
      if (second) {
        await second.getByRole('button', { name: 'Keep as draft' }).click()
        await expect(second.getByRole('button', { name: 'Load the draft again' })).toBeVisible()
        await expect(second.getByLabel('Subject', { exact: true })).toHaveValue('Other tab')
      }
    })
  }

  for (const [resource, create] of [
    ['customers', 'Create customer'],
    ['invoices', 'New invoice'],
    ['quotes', 'New quote'],
  ] as const) {
    for (const empty of [true, false]) {
      test(`retry business on the ${empty ? 'empty' : 'populated'} ${resource} list`, async ({
        page,
        context,
        request,
      }) => {
        const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
        await signIn(context)
        const path = `/businesses/${ids.business}`
        const url = '/v1' + path
        if (empty)
          await page.route(url + '/' + resource + '*', (route) =>
            route.fulfill({ json: { items: [], next_cursor: '' } }),
          )
        else if (resource === 'quotes')
          await request.post(apiOrigin + url + '/quotes', {
            headers: { cookie: 'mock_session=1' },
            data: {
              customer_id: ids.customer,
              lines: [
                {
                  description: 'Work',
                  quantity_thousandths: 1000,
                  unit: 'hour',
                  unit_price_cents: 9000,
                  vat_rate_permyriad: 1900,
                },
              ],
            },
          })
        let failing = true
        await page.route(url, (route) => (failing ? route.fulfill(unavailable) : route.continue()))
        await page.goto('/en-US' + path + '/' + resource)
        const retry = page.getByRole('button', { name: 'Try again' })
        const action = page.getByRole('link', { name: create }).first()
        const row = page.getByRole('main').getByText('Beispiel GmbH', { exact: false }).first()
        await expect(retry).toBeVisible()
        await expect(action).toBeHidden()
        if (!empty) await expect(row).toBeVisible()
        failing = false
        const recovered = page.waitForResponse(url, { timeout: 5000 })
        await retry.click()
        expect((await recovered).ok()).toBe(true)
        await expect(retry).toBeHidden()
        await expect(action).toBeVisible()
        await expect(empty ? page.getByText(`No ${resource} yet`) : row).toBeVisible()
        await request.post(`${apiOrigin}/__mock/role?role=read_only`)
        await page.reload()
        await expect(empty ? page.getByText(`No ${resource} yet`) : row).toBeVisible()
        await expect(action).toBeHidden()
      })
    }
  }
})
