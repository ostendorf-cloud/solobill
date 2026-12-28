// SPDX-License-Identifier: Elastic-2.0

import { expect, type Locator } from '@playwright/test'

// Both sites use CustomAppVersion. Check its visible text separately from its accessible name.
export async function expectVersion(footer: Locator, german: boolean, labels: string[]) {
  const items = footer.getByRole('listitem')
  await expect(items).toHaveCount(labels.length + 1)
  const links = footer.getByRole('link')
  for (const [index, label] of labels.entries()) {
    await expect(links.nth(index)).toHaveAccessibleName(label)
  }

  const item = items.last()
  const version = process.env.VERSION?.trim()
  if (!version || version === 'dev') {
    const build = german ? 'Entwicklungsversion' : 'Development build'
    await expect(item.locator('[aria-hidden="true"]')).toHaveText(build)
    await expect(links).toHaveCount(labels.length)
    await expect(item.getByRole('link')).toHaveCount(0)
    return
  }

  const tag = version.startsWith('v') ? version : `v${version}`
  const name = german ? `Versionshinweise zu Solobill ${tag}` : `Release notes for Solobill ${tag}`
  await expect(links).toHaveCount(labels.length + 1)
  const link = item.getByRole('link', { name, exact: true })
  await expect(link).toHaveAttribute(
    'href',
    `https://github.com/ostendorf-cloud/solobill/releases/tag/${tag}`,
  )
  await expect(link.locator('[aria-hidden="true"]')).toHaveText(tag)
  await expect(item.locator('[aria-hidden="true"]:visible')).toHaveCount(1)
  if (labels.length) await links.nth(labels.length - 1).press('Tab')
  else await link.focus()
  await expect(link).toBeFocused()
}
