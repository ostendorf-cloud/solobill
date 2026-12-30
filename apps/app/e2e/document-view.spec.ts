// SPDX-License-Identifier: Elastic-2.0

import { apiOrigin, expect, signIn, test } from './fixtures.ts'
import { sampleDocument } from './document.ts'

for (const locale of ['de-DE', 'en-US']) {
  test(`document actions fit at twice the text size in ${locale}`, async ({ page, context, request }) => {
    const { business } = await (await request.post(apiOrigin + '/__mock/example')).json()
    await signIn(context)
    const base = `${apiOrigin}/v1/businesses/${business}`
    const headers = { cookie: 'mock_session=1' }
    await request.post(base + '/money-accounts', { headers, data: { name: 'Bank', type: 'bank' } })
    const receipt = await (
      await request.post(base + '/receipts', {
        headers,
        multipart: { file: { name: 'example.pdf', mimeType: 'application/pdf', buffer: sampleDocument() } },
      })
    ).json()
    const invoices = await (await request.get(base + '/invoices', { headers })).json()
    const issued = invoices.items.find((item: { state: string }) => item.state === 'issued')
    await page.route(/\/(content|pdf)$/, (route) =>
      route.fulfill({ contentType: 'application/pdf', body: sampleDocument() }),
    )
    for (const path of [
      'expenses/new?receipt=' + receipt.id,
      'other-income/new?receipt=' + receipt.id,
      'invoices/' + issued.id,
    ]) {
      const viewport = page.viewportSize()!
      await page.setViewportSize({ width: 1280, height: 900 })
      await page.goto(`/${locale}/businesses/${business}/${path}`)
      await page.locator('canvas').first().waitFor({ state: 'attached' })
      await page.evaluate(async () => {
        document.documentElement.style.fontSize = '200%'
        await document.fonts.ready
      })
      await page.setViewportSize(viewport)
      await page.waitForFunction(
        () =>
          getComputedStyle(document.documentElement).fontSize === '32px' &&
          document.getAnimations().every((a) => a.playState !== 'running'),
      )
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth))
        .toBeLessThanOrEqual(0)
    }
  })
}

test.describe('a failed receipt change', () => {
  test.use({ allowStatuses: [401, 409] })
  test('keeps the selection for retry without changing the saved link', async ({
    page,
    context,
    request,
  }) => {
    const { business } = await (await request.post(apiOrigin + '/__mock/seed')).json()
    await signIn(context)
    const base = `${apiOrigin}/v1/businesses/${business}`
    const headers = { cookie: 'mock_session=1' }
    const account = await (
      await request.post(base + '/money-accounts', { headers, data: { name: 'Bank', type: 'bank' } })
    ).json()
    const entry = await (
      await request.post(base + '/other-income', {
        headers,
        data: {
          description: 'Refund',
          category: 'vat_refund',
          gross_cents: 500,
          vat_rate_permyriad: 0,
          payment_date: '2026-03-04',
          money_account_id: account.id,
        },
      })
    ).json()
    await page.goto(`/en-US/businesses/${business}/bookings/${entry.id}`)
    await page
      .locator('input[type=file]')
      .first()
      .setInputFiles({ name: 'refund.pdf', mimeType: 'application/pdf', buffer: sampleDocument() })
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('checkbox').check()
    await dialog.getByRole('button', { name: 'Upload receipt' }).click()
    await page.route(
      '**/bookings/*/receipt',
      (route) => route.fulfill({ status: 409, json: { code: 'year_closed' } }),
      { times: 1 },
    )
    const save = page.getByRole('button', { name: 'Save receipt' })
    await save.click()
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page.getByText('refund.pdf', { exact: true })).toBeVisible()
    const saved = async () =>
      (await (await request.get(base + '/bookings/' + entry.id, { headers })).json()).receipt_id
    expect(await saved()).toBeUndefined()
    await save.click()
    await expect(save).toBeDisabled()
    expect(await saved()).toBeTruthy()
  })
})
