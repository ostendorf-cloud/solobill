/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

/** The head texts of one page. */
export interface PageMeta {
  title: string
  description: string
}

const TITLE = /<title>[^<]*<\/title>/

function escapeHtml(text: string): string {
  return text
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
}

/**
 * Puts the title and the description of a page into its prerendered markup.
 * index.html carries the brand as the title of every page, and govue's
 * localizedFiles adds the canonical and hreflang links only. A page that
 * needs a title of its own gets it here, at build time, so a crawler and a
 * link preview read it without script.
 */
export function applyMeta(html: string, meta: PageMeta): string {
  if (!TITLE.test(html)) {
    throw new Error('landing: the page has no <title> element to replace')
  }
  const title = escapeHtml(meta.title)
  const description = escapeHtml(meta.description)
  // A function as the replacement, so a "$" in the text is never read as a pattern.
  return html.replace(
    TITLE,
    () => `<title>${title}</title>\n    <meta name="description" content="${description}" />`,
  )
}
