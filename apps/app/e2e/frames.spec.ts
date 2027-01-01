// SPDX-License-Identifier: Elastic-2.0

import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

test('page frames use the available width and stack at narrow widths', async ({ page, context, request }) => {
  const { business } = await (await request.post(apiOrigin + '/__mock/seed?demo')).json()
  const base = '/en-US/businesses/' + business
  const main = page.getByRole('main')
  const sidebar = page.getByRole('complementary', { name: 'Sidebar', exact: true })
  for (const [name, path, ready] of [
    ['sign-in', '/en-US/sign-in', 'Sign in with Example ID'],
    ['customers', base + '/customers', 'Beispiel GmbH'],
    ['overview', base, 'To do'],
    ['invoices', base + '/invoices', 'Beispiel GmbH'],
    ['tax-year', base + '/tax-years/2025', 'Turn of the year'],
    ['settings', base + '/settings?tab=business', 'Legal name'],
  ] as const) {
    if (name === 'customers') await signIn(context)
    await page.goto(path)
    await expect(main.getByText(ready, { exact: false }).first()).toBeVisible()
    await expectAccessible(page)
    for (const width of [360, 390, 1280, 1440, 1920, 2560]) {
      await page.setViewportSize({ width, height: width === 390 ? 844 : 1080 })
      await page.emulateMedia({ colorScheme: 'light' })
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
      // The sidebar follows the window in JavaScript and narrows the content area after the resize.
      if (name !== 'sign-in') await expect(sidebar).toBeVisible({ visible: width >= 768 })
      if (name === 'tax-year') {
        const left = await main
          .getByRole('heading', { name: 'Income surplus statement', exact: true })
          .boundingBox()
        const right = await main.getByRole('heading', { name: 'Turn of the year', exact: true }).boundingBox()
        expect(right!.x > left!.x + left!.width).toBe(width >= 1280)
        if (width <= 390) expect(right!.y).toBeGreaterThan(left!.y)
      }
      if (name !== 'sign-in') {
        const kind = ['customers', 'overview', 'invoices'].includes(name)
          ? 'full'
          : name === 'settings'
            ? 'settings'
            : 'split'
        const frame = main.locator(`[data-layout-frame="${kind}"]`).first()
        const area = (await main.boundingBox())!
        const box = (await frame.boundingBox())!
        expect(box.width).toBeCloseTo(
          Math.min(kind === 'settings' ? 880 : 1280, area.width - (width < 768 ? 32 : 64)),
          0,
        )
        expect(box.x + box.width / 2).toBeCloseTo(area.x + area.width / 2, 0)
      }
      if (process.env.FRAME_PICTURES)
        await page.screenshot({
          path: process.env.FRAME_PICTURES + '/' + name + '-' + width + '.png',
          animations: 'disabled',
        })
    }
    await page.setViewportSize({ width: 360, height: 740 })
    await page.evaluate(() => (document.documentElement.style.fontSize = '200%'))
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(360)
  }
})

test('all German settings tabs fit and the selected tab is underlined', async ({
  page,
  context,
  request,
}) => {
  const { business } = await (await request.post(apiOrigin + '/__mock/seed')).json()
  await request.post(apiOrigin + '/__mock/push')
  await signIn(context)
  await page.goto('/de-DE/businesses/' + business + '/settings?tab=business')
  const tabs = page.locator('[data-layout-settings-tabs]')
  await expect(tabs.getByRole('link')).toHaveCount(8)
  await expect.poll(() => tabs.locator('ul').evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)
  await expect
    .poll(() =>
      tabs
        .locator('[aria-current="page"]')
        .evaluate((el) => getComputedStyle(el, '::after').borderBottomWidth),
    )
    .toBe('2px')
})
