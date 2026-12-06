/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { describe, expect, it } from 'vitest'

import { applyMeta } from './meta'

const page = '<html><head><title>solobill</title><!-- head --></head><body></body></html>'

describe('applyMeta', () => {
  it('replaces the title and adds the description after it', () => {
    const html = applyMeta(page, { title: 'solobill in Entwicklung', description: 'Geplant.' })

    expect(html).toContain('<title>solobill in Entwicklung</title>')
    expect(html).toContain('<meta name="description" content="Geplant." />')
    expect(html).not.toContain('<title>solobill</title>')
    expect(html.indexOf('<title>')).toBeLessThan(html.indexOf('name="description"'))
  })

  it('escapes markup and quotes in both texts', () => {
    const html = applyMeta(page, { title: 'A & <B>', description: 'say "hi" & $& $1' })

    expect(html).toContain('<title>A &amp; &lt;B&gt;</title>')
    expect(html).toContain('content="say &quot;hi&quot; &amp; $&amp; $1"')
  })

  it('refuses a page without a title', () => {
    expect(() => applyMeta('<html><head></head></html>', { title: 't', description: 'd' })).toThrow(
      /no <title>/,
    )
  })
})
