/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

import sharp from 'sharp'
import { describe, expect, it } from 'vitest'

import * as fx from '../scripts/previews/fixtures'
import { messages } from './locales'
import {
  PREVIEW_DIR,
  PREVIEW_HEIGHT,
  PREVIEW_LOCALES,
  PREVIEW_MAX_BYTES,
  PREVIEW_MODES,
  PREVIEW_VIEWS,
  PREVIEW_WIDTH,
  previewFileName,
} from './previews'

const dir = fileURLToPath(new URL(`../${PREVIEW_DIR}/`, import.meta.url))
const names = new Set(
  PREVIEW_VIEWS.flatMap((v) =>
    PREVIEW_LOCALES.flatMap((l) => PREVIEW_MODES.map((m) => previewFileName(v.id, l, m))),
  ),
)
const files = (() => {
  try {
    return readdirSync(dir).filter((f) => f.endsWith('.webp'))
  } catch {
    return []
  }
})()

describe('the preview texts', () => {
  it.each(PREVIEW_LOCALES)('hold one text per view in %s', (code) => {
    expect(messages[code].previews.items).toHaveLength(PREVIEW_VIEWS.length)
  })

  it('say preview in every alt text and in the badge', () => {
    for (const item of messages.de.previews.items) expect(item.alt).toMatch(/Vorschau/)
    for (const item of messages.en.previews.items) expect(item.alt).toMatch(/Preview/)
    expect(messages.de.previews.badge).toBe('Vorschau')
    expect(messages.en.previews.badge).toBe('Preview')
  })
})

describe('the rendered images', () => {
  it('are only files the manifest names', () => {
    expect(files.filter((f) => !names.has(f))).toEqual([])
  })

  it.each(files)('%s has the fixed size and stays under the budget', async (file) => {
    const meta = await sharp(dir + file).metadata()
    expect(meta.format).toBe('webp')
    expect([meta.width, meta.height]).toEqual([PREVIEW_WIDTH, PREVIEW_HEIGHT])
    const bytes = (await sharp(dir + file).toBuffer()).length
    expect(bytes).toBeLessThanOrEqual(PREVIEW_MAX_BYTES)
  })
})

describe('the fixture data', () => {
  it('names the document the detail preview opens', () => {
    const detail = PREVIEW_VIEWS.find((v) => v.id === 'document-detail')
    expect(detail?.path).toBe(`/documents/${fx.detailDocument?.id}`)
  })

  it('uses only invented addresses', () => {
    const mails = [fx.me.email, ...fx.customers.map((c) => c.email ?? '')]
    for (const mail of mails) expect(mail).toMatch(/@example\.test$/)
  })

  it('adds up every document to its totals', () => {
    for (const d of fx.documents) {
      const t = d.totals
      expect(t.grand_total_cents).toBe(t.net_total_cents + t.vat_total_cents)
      expect(t.vat.reduce((s, b) => s + b.vat_cents, 0)).toBe(t.vat_total_cents)
    }
  })

  it('refers every document to a customer that exists', () => {
    for (const d of fx.documents) expect(fx.customerById(d.customer_id)).toBeDefined()
  })
})
