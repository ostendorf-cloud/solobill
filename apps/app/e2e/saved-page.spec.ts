// SPDX-License-Identifier: Elastic-2.0

import { expect, test } from '@playwright/test'
import { savedPage } from './saved-page.ts'

test('a saved page has its styles inside and no script in any spelling', async ({ page }) => {
  const saved = await savedPage(
    page,
    `<!DOCTYPE html><html lang="de-DE"><head>
      <link rel="preload" href="/a.js"><link crossorigin href="/a.css" rel="stylesheet">
      <script src="/a.js"></script><SCRIPT>window.ran = 1</SCRIPT>
    </head><body><p>Rechnung</p>
      <script>window.ran = 2</script ><scr<script></script>ipt>window.ran = 3</script>
    </body></html>`,
    async (href) => `p::before{content:"${href} $&"}`,
  )
  expect(saved).toMatch(/^<!DOCTYPE html><html lang="de-DE">/)
  expect(saved).toContain('<style>p::before{content:"/a.css $&"}</style>')

  await page.setContent(saved)
  await expect(page.locator('p')).toHaveText('Rechnung')
  await expect(page.locator('script, link')).toHaveCount(0)
  expect(await page.evaluate(() => 'ran' in window)).toBe(false)
})
