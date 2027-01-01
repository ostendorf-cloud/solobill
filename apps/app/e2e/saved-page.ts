// SPDX-License-Identifier: Elastic-2.0

import type { Page } from '@playwright/test'

/**
 * The HTML of a page without its scripts and with its styles inside. The browser parses it in a document
 * that runs nothing, so every spelling of a tag counts that a browser would accept.
 * `styles` returns the CSS of the address of a stylesheet.
 */
export async function savedPage(
  page: Page,
  html: string,
  styles: (href: string) => Promise<string>,
): Promise<string> {
  const hrefs = await page.evaluate(
    (html) =>
      [...new DOMParser().parseFromString(html, 'text/html').querySelectorAll('link[rel="stylesheet"]')].map(
        (link) => link.getAttribute('href') ?? '',
      ),
    html,
  )
  const sheets = await Promise.all(hrefs.map(styles))
  return page.evaluate(
    ({ html, sheets }) => {
      const saved = new DOMParser().parseFromString(html, 'text/html')
      for (const script of saved.querySelectorAll('script')) script.remove()
      for (const [index, link] of saved.querySelectorAll('link[rel="stylesheet"]').entries()) {
        const style = saved.createElement('style')
        style.textContent = sheets[index]!
        link.replaceWith(style)
      }
      for (const link of saved.querySelectorAll('link')) link.remove()
      return `<!DOCTYPE html>${saved.documentElement.outerHTML}`
    },
    { html, sheets },
  )
}
