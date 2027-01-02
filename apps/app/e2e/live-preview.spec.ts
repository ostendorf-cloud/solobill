// SPDX-License-Identifier: Elastic-2.0

import type { APIRequestContext, BrowserContext, Page, Request } from '@playwright/test'
import { draftDocument } from './document.ts'
import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

const live = 'Live, this is how the PDF looks'
const state = (page: Page) => page.getByTestId('preview-state')
const narrow = (page: Page) => page.viewportSize()!.width <= 900
const show = async (page: Page, tab: 'Edit' | 'Preview') => {
  if (narrow(page)) await page.getByRole('tab', { name: tab }).click()
}

async function open(page: Page, context: BrowserContext, request: APIRequestContext, path = '') {
  const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  await signIn(context)
  // What a preview must never do.
  const writes: string[] = []
  page.on('request', (sent: Request) => {
    if (sent.method() !== 'GET' && !sent.url().endsWith('/preview')) writes.push(sent.url())
  })
  await page.goto(`/en-US/businesses/${ids.business}/${path || `invoices/${ids.invoice}`}`)
  return { ids, writes }
}

/** The draft of the seed has no service period, which a preview needs. */
async function complete(page: Page) {
  await page.getByRole('combobox', { name: 'Service' }).selectOption({ index: 2 })
  await expect(state(page)).toHaveText(live)
}

const answer = (title: string, lines: string[], net = 100) => ({
  status: 200,
  contentType: 'application/pdf',
  headers: {
    'Solobill-Line-Net-Cents': lines.map(() => net).join(','),
    'Solobill-Totals': JSON.stringify({
      net_cents: net * lines.length,
      discount_cents: 0,
      net_after_discount_cents: net * lines.length,
      vat: [],
      vat_cents: 0,
      gross_cents: net * lines.length,
    }),
  },
  body: draftDocument({ title, lines: lines.map((description) => ({ description })) }),
})
const pixels = (page: Page) =>
  page.locator('canvas').evaluate((canvas: HTMLCanvasElement) => canvas.toDataURL())

for (const kind of ['invoices', 'quotes'] as const) {
  test(`a new one of ${kind} shows its PDF before it is saved`, async ({ page, context, request }) => {
    const { writes } = await open(page, context, request, `${kind}/new`)
    await show(page, 'Preview')
    await expect(state(page)).toHaveText('No preview yet')
    await expect(page.getByRole('status').getByRole('button', { name: 'Customer' })).toBeVisible()
    await expectAccessible(page)

    // The hint leads to the field, also behind the other tab.
    await page.getByRole('status').getByRole('button', { name: 'Customer' }).click()
    const customer = page.getByRole('combobox', { name: 'Customer', exact: true })
    await expect(customer).toBeFocused()
    await customer.selectOption({ label: 'Beispiel GmbH' })
    await page.getByRole('textbox', { name: 'Description' }).fill('Consulting')
    await page.getByRole('textbox', { name: 'Quantity' }).fill('2')
    await page.getByRole('textbox', { name: 'Unit price (EUR)' }).fill('90')
    if (kind === 'quotes') {
      // The date is in a closed section, which the hint opens.
      await show(page, 'Preview')
      await page.getByRole('status').getByRole('button', { name: 'Valid until' }).click()
      await expect(page.getByLabel('Valid until')).toBeFocused()
      await page.getByLabel('Valid until').fill('2026-04-30')
    } else await page.getByRole('combobox', { name: 'Service' }).selectOption({ index: 2 })

    await expect(page.getByRole('region', { name: 'Totals' })).toContainText('€214.20')
    await expect(page.getByRole('group', { name: 'Line 1' })).toContainText('€180.00')
    await show(page, 'Preview')
    await expect(state(page)).toHaveText(live)
    await expect(page.locator('canvas')).toBeVisible()
    await expectAccessible(page)
    expect(writes).toEqual([])

    await page.getByRole('button', { name: 'Keep as draft' }).click()
    await expect(page.getByRole('heading', { level: 1, name: /^Draft/ })).toBeVisible()
    expect(writes.filter((url) => url.endsWith(`/${kind}`))).toHaveLength(1)
    await expect(state(page)).toHaveText(live)
  })
}

test('only the newest input reaches the page', async ({ page, context, request }) => {
  const { writes } = await open(page, context, request)
  await complete(page)
  const sent: string[] = []
  const first = Promise.withResolvers<null>()
  await page.route('**/invoices/preview', async (route) => {
    const { input } = route.request().postDataJSON()
    sent.push(input.subject)
    if (input.subject === 'First') await first.promise
    await route
      .fulfill(answer(input.subject, ['Consulting'], input.subject === 'First' ? 111 : 222))
      .catch(() => {})
  })
  const subject = page.getByLabel('Subject', { exact: true })
  const totals = page.getByRole('region', { name: 'Totals' })
  await subject.fill('First')
  await expect.poll(() => sent).toEqual(['First'])
  // Keys faster than the pause are one request.
  await subject.fill('')
  await subject.pressSequentially('Second', { delay: 20 })
  await expect(totals).toContainText('€2.22')
  await expect(state(page)).toHaveText(live, { useInnerText: false })
  const newest = await pixels(page)
  first.resolve(null)
  await page.waitForTimeout(400)
  expect(await pixels(page)).toBe(newest)
  await expect(totals).toContainText('€2.22')
  expect(sent).toEqual(['First', 'Second'])
  expect(writes).toEqual([])
  await expect(subject).toBeFocused()
})

test.describe('trouble', () => {
  test.use({ allowStatuses: [401, 400, 429, 503] })

  test('the field a person types in keeps its place', async ({ page, context, request }) => {
    await open(page, context, request)
    await complete(page)
    await page.getByRole('button', { name: 'Introduction, closing text and discount' }).click()
    const field = page.getByLabel('Introduction', { exact: true })
    const totals = page.getByRole('region', { name: 'Totals' })
    let gate = Promise.withResolvers<null>()
    let refusal: Parameters<import('@playwright/test').Route['fulfill']>[0]
    await page.route('**/invoices/preview', async (route) => {
      await gate.promise
      await (refusal ? route.fulfill(refusal) : route.fallback()).catch(() => {})
    })
    await field.click()
    const place = async () => (await field.boundingBox())!.y
    const before = await place()

    for (const word of ['Thank', ' you', ' all']) {
      gate = Promise.withResolvers<null>()
      await field.pressSequentially(word)
      await expect(state(page)).toHaveText('Updating')
      expect(await place()).toBe(before)
      gate.resolve(null)
      await expect(state(page)).toHaveText(live)
      expect(await place()).toBe(before)
    }
    await expect(totals).not.toContainText('not current')

    // The same while the API refuses, asks to wait or is out of order.
    for (const [status, code, headers] of [
      [400, 'validation_failed', {}],
      [429, 'rate_limited', { 'Retry-After': '60' }],
      [503, 'unavailable', {}],
    ] as const) {
      gate = Promise.withResolvers<null>()
      refusal = { status, headers, json: { title: code, status, code } }
      await field.pressSequentially('.')
      await expect(state(page)).toHaveText('Updating')
      expect(await place()).toBe(before)
      gate.resolve(null)
      await expect(state(page)).toHaveText('From before your last change')
      await expect(totals).toContainText('Total (not current)')
      expect(await place()).toBe(before)
    }
    await expect(field).toBeFocused()
    await expectAccessible(page)
  })

  test('a screen reader hears that the page falls behind, not every pause', async ({
    page,
    context,
    request,
  }) => {
    await open(page, context, request)
    await complete(page)
    const heard: string[] = []
    await page.exposeFunction('hear', (text: string) => heard.push(text))
    await page.getByTestId('preview-announcement').evaluate((element) => {
      new MutationObserver(() =>
        (window as unknown as { hear: (text: string) => void }).hear(element.textContent),
      ).observe(element, { childList: true, characterData: true, subtree: true })
    })
    const subject = page.getByLabel('Subject', { exact: true })
    for (const text of ['One', 'Two']) {
      const answered = page.waitForResponse('**/invoices/preview')
      await subject.fill(text)
      await answered
      await expect(state(page)).toHaveText(live)
    }
    expect(heard).toEqual([])
    const quantity = page.getByRole('textbox', { name: 'Quantity' })
    await quantity.fill('')
    await expect.poll(() => heard).toEqual(['From before your last change'])
    await quantity.fill('2')
    await expect.poll(() => heard).toEqual(['From before your last change', live])
  })

  test('preview hints open and focus both discount fields', async ({ page, context, request }) => {
    await open(page, context, request)
    await page.route('**/invoices/preview', (route) =>
      route.fulfill({
        status: 400,
        json: {
          title: 'Invalid discounts',
          status: 400,
          code: 'validation_failed',
          errors: ['discount.amount_cents', 'lines[0].discount.percent_permyriad'].map((field) => ({
            field,
            code: 'invalid',
            detail: '',
          })),
        },
      }),
    )
    await page.getByRole('combobox', { name: 'Service' }).selectOption({ index: 2 })
    for (const [hint, field] of [
      ['Discount', 'Discount on the whole document'],
      ['Line 1: Discount', 'Line discount'],
    ] as const) {
      await show(page, 'Preview')
      await page.getByRole('status').getByRole('button', { name: hint, exact: true }).click()
      await expect(page.getByRole('combobox', { name: field })).toBeFocused()
    }
  })

  test('the last good page stays until there is a new one', async ({ page, context, request }) => {
    await open(page, context, request)
    await complete(page)
    const good = await pixels(page)
    const sent: string[] = []
    const problem = (status: number, code: string, more: object = {}) => ({
      status,
      contentType: 'application/problem+json',
      body: JSON.stringify({ title: code, status, code, ...more }),
    })
    let next: () => Parameters<import('@playwright/test').Route['fulfill']>[0] = () => ({})
    await page.route('**/invoices/preview', async (route) => {
      sent.push(route.request().postDataJSON().input.subject)
      await route.fulfill(next())
    })
    const subject = page.getByLabel('Subject', { exact: true })

    // Incomplete here: nothing is sent.
    const description = page.getByRole('textbox', { name: 'Description' })
    await description.fill('')
    await show(page, 'Preview')
    await expect(state(page)).toHaveText('From before your last change')
    await expect(page.getByRole('status').getByRole('button', { name: 'Line 1: Description' })).toBeVisible()
    await expectAccessible(page)
    expect(await pixels(page)).toBe(good)
    expect(sent).toEqual([])
    await show(page, 'Edit')
    await description.fill('Consulting')

    // Refused by the API, with the field it names.
    next = () =>
      problem(400, 'validation_failed', {
        errors: [{ field: 'seller.tax_number', code: 'required', detail: '' }],
      })
    await subject.fill('Refused')
    await expect.poll(() => sent.at(-1)).toBe('Refused')
    await show(page, 'Preview')
    await expect(page.getByRole('link', { name: 'Your business: Tax number' })).toBeVisible()
    expect(await pixels(page)).toBe(good)

    // Out of order: a button tries again.
    await show(page, 'Edit')
    next = () => problem(503, 'unavailable')
    await subject.fill('Down')
    await show(page, 'Preview')
    await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
    await expectAccessible(page)
    expect(await pixels(page)).toBe(good)
    next = () => answer('Up', ['Consulting'])
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(state(page)).toHaveText(live)
    const recovered = await pixels(page)
    expect(recovered).not.toBe(good)

    // Throttled: waits as long as asked, then sends the current input once more by itself.
    await show(page, 'Edit')
    sent.length = 0
    next = () => ({ ...problem(429, 'rate_limited'), headers: { 'Retry-After': '1' } })
    await subject.fill('Old')
    await expect.poll(() => sent).toEqual(['Old'])
    await subject.fill('Current')
    await expect.poll(() => sent).toEqual(['Old', 'Current'])
    next = () => answer('Current', ['Consulting'])
    await show(page, 'Preview')
    await expect(state(page)).toHaveText('From before your last change')
    expect(await pixels(page)).toBe(recovered)
    await expect(state(page)).toHaveText(live)
    expect(sent).toEqual(['Old', 'Current', 'Current'])
  })
})

test('the edited line is marked by its number on every page', async ({ page, context, request }) => {
  const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  const line = {
    description: 'Same text',
    quantity_thousandths: 1000,
    unit: 'hour',
    unit_price_cents: 9000,
    vat_rate_permyriad: 1900,
  }
  const draft = await (
    await request.post(`${apiOrigin}/v1/businesses/${ids.business}/invoices`, {
      headers: { cookie: 'mock_session=1' },
      data: {
        customer_id: ids.customer,
        service_date_from: '2026-03-01',
        service_date_to: '2026-03-31',
        lines: Array.from({ length: 25 }, () => line),
      },
    })
  ).json()
  await signIn(context)
  await page.goto(`/en-US/businesses/${ids.business}/invoices/${draft.id}`)
  await expect(state(page)).toHaveText(live)
  const mark = page.getByTestId('edited-row')
  await expect(mark).toHaveCount(0)
  const price = (number: number) =>
    page
      .getByRole('group', { name: `Line ${number}`, exact: true })
      .getByRole('textbox', { name: 'Unit price (EUR)' })
  const top = () => mark.evaluate((element: HTMLElement) => parseFloat(element.style.top))

  await price(2).fill('91')
  await expect(mark).toHaveCount(1)
  const second = await top()
  await price(3).fill('92')
  await expect.poll(top).toBeGreaterThan(second + 2)
  // The 23rd line stands on the second page, as the third row there.
  await price(23).fill('93')
  await show(page, 'Preview')
  await expect(page.getByText('Page 2 of 2')).toBeVisible()
  await expect(mark).toHaveCount(1)
  await expect(mark).toHaveClass(/opacity-0/)

  // Zoom and page belong to the person, and a new page keeps them.
  await page.getByRole('button', { name: 'Zoom in' }).click()
  await expect(page.getByText('125%')).toBeVisible()
  await expect(page.locator('canvas')).toHaveCount(1)
  await expectAccessible(page)
  await show(page, 'Edit')
  await page.getByLabel('Subject', { exact: true }).fill('Kept')
  await show(page, 'Preview')
  await expect(state(page)).toHaveText(live)
  await expect(page.getByText('125%')).toBeVisible()
  await expect(page.getByText('Page 2 of 2')).toBeVisible()
  await page.getByRole('button', { name: 'Previous page' }).click()
  await expect(page.getByText('Page 1 of 2')).toBeVisible()

  // A shorter document has no second page any more.
  await page.getByRole('button', { name: 'Next page' }).click()
  await expect(page.getByText('Page 2 of 2')).toBeVisible()
  await page.route('**/invoices/preview', (route) => route.fulfill(answer('Short', ['One'])))
  await show(page, 'Edit')
  await page.getByLabel('Subject', { exact: true }).fill('Short')
  await show(page, 'Preview')
  await expect(page.getByText('Page 1 of 1')).toBeVisible()
})

test('the tabs of a narrow window are in the address and keep the form', async ({
  page,
  context,
  request,
}) => {
  await page.setViewportSize({ width: 900, height: 800 })
  await open(page, context, request)
  await page.getByLabel('Subject', { exact: true }).fill('Typed')
  const edit = page.getByRole('tab', { name: 'Edit' })
  await edit.focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('tab', { name: 'Preview' })).toHaveAttribute('aria-selected', 'true')
  await expect(page).toHaveURL(/\?view=preview$/)
  await expect(page.getByLabel('Subject', { exact: true })).toBeHidden()
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  await page.keyboard.press('ArrowLeft')
  await expect(page).not.toHaveURL(/view=/)
  await expect(page.getByLabel('Subject', { exact: true })).toHaveValue('Typed')

  // Wider, both stand side by side with the gap of the draft.
  await page.setViewportSize({ width: 1440, height: 1000 })
  await expect(page.getByRole('tab')).toHaveCount(0)
  const [left, right] = await Promise.all(
    ['edit', 'preview'].map((name) => page.locator(`[role=tabpanel][id$="${name}"]`).boundingBox()),
  )
  expect(right!.x - left!.x - left!.width).toBeCloseTo(28, 0)
  expect(right!.width).toBeCloseTo(left!.width, 0)
})

test('a new draft is issued only after a question on its own page', async ({ page, context, request }) => {
  const { ids } = await open(page, context, request, 'invoices/new')
  await request.post(`${apiOrigin}/__mock/tax-number`)
  await page.getByRole('combobox', { name: 'Customer', exact: true }).selectOption(ids.customer)
  await page.getByRole('combobox', { name: 'Service' }).selectOption({ index: 2 })
  await page.getByRole('textbox', { name: 'Description' }).fill('Consulting')
  await page.getByRole('textbox', { name: 'Unit price (EUR)' }).fill('90')
  await page.getByRole('button', { name: 'Issue', exact: true }).click()
  const dialog = page.getByRole('alertdialog')
  await expect(dialog).toContainText('Issue this invoice?')
  await expect(page).toHaveURL(/invoices\/[0-9a-f-]+$/)
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  // A reload does not ask again.
  await page.reload()
  await expect(page.getByRole('button', { name: 'Issue', exact: true })).toBeVisible()
  await expect(state(page)).toHaveText(live)
  await expect(dialog).toHaveCount(0)
  await page.getByRole('button', { name: 'Issue', exact: true }).click()
  await dialog.getByRole('button', { name: 'Issue invoice' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Invoice RE-20260001' })).toBeVisible()
})

test('preview hints separate invalid values and focus the add line button', async ({
  page,
  context,
  request,
}) => {
  await open(page, context, request)
  await complete(page)
  await page.getByRole('textbox', { name: 'Quantity' }).fill('abc')
  await page.getByRole('textbox', { name: 'Unit price (EUR)' }).fill('xyz')
  await show(page, 'Preview')
  const hints = page.getByRole('status').filter({ has: page.getByRole('button') })
  await expect(hints).toHaveText(
    'Check these fields for the preview: Line 1: Quantity is not valid, Line 1: Unit price (EUR) is not valid.',
  )
  await show(page, 'Edit')
  await page.getByRole('button', { name: 'More for line 1' }).click()
  await page.getByRole('button', { name: 'Remove line 1' }).click()
  await show(page, 'Preview')
  await hints.getByRole('button', { name: 'Lines', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Add line', exact: true })).toBeFocused()
})

test('the fields look the same as on the expense page', async ({ page, context, request }) => {
  const ids = await (await request.post(`${apiOrigin}/__mock/demo`)).json()
  await signIn(context)
  const look = (field: HTMLElement) => {
    const { backgroundColor, borderTopColor } = getComputedStyle(field)
    return { backgroundColor, borderTopColor }
  }
  const looks = async (path: string, text: string, choice: string) => {
    await page.goto(`/en-US/businesses/${ids.business}/${path}`)
    const select = page.getByRole('combobox', { name: choice, exact: true })
    await expect(select).toBeVisible()
    const result = []
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' })
      await expect(page.locator('html')).toHaveClass(colorScheme === 'dark' ? /dark/ : /^((?!dark).)*$/)
      await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== 'running'))
      result.push({
        text: await page.getByRole('textbox', { name: text, exact: true }).evaluate(look),
        select: await select.evaluate(look),
        amount: await page.locator('[data-slot=input-group]').first().evaluate(look),
        label: await page
          .locator('label', { hasText: choice })
          .first()
          .evaluate((label) => getComputedStyle(label).color),
      })
    }
    return result
  }
  const expense = await looks(`expenses/new?receipt=${ids.plain}`, 'Paid to', 'Category')
  for (const theme of expense) {
    for (const field of [theme.text, theme.select, theme.amount]) {
      expect(field.backgroundColor).toBe('rgba(0, 0, 0, 0)')
    }
  }
  expect(await looks('invoices/new', 'Subject', 'Customer')).toEqual(expense)
  expect(await looks('quotes/new', 'Subject', 'Customer')).toEqual(expense)
  // A text of several lines has no counterpart on the expense page.
  const description = page.getByRole('textbox', { name: 'Description' })
  expect((await description.evaluate(look)).backgroundColor).toBe('rgba(0, 0, 0, 0)')
})
