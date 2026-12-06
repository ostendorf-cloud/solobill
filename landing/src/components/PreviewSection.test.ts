/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { createGovueI18n } from '@ostendorf-cloud/govue'
import { render, screen, within } from '@testing-library/vue'
import { describe, expect, it, vi } from 'vitest'

import { previewFileName } from '../previews'

const rendered = vi.hoisted(() => ({ on: false }))

vi.mock('../previewAssets', async () => {
  const { previewFileName: name } = await import('../previews')
  return {
    previewUrl: (view: never, locale: never, mode: never) =>
      rendered.on ? `/assets/${name(view, locale, mode)}` : undefined,
  }
})

import PreviewSection from './PreviewSection.vue'

function renderSection(locale: 'de' | 'en') {
  return render(PreviewSection, { global: { plugins: [createGovueI18n({ locale })] } })
}

describe('the preview section', () => {
  it('is left out while no image was rendered', () => {
    rendered.on = false
    renderSection('de')
    expect(screen.queryByTestId('previews')).toBeNull()
  })

  it('labels every image and gives it a size and an alt text that says preview', () => {
    rendered.on = true
    renderSection('en')
    const figure = screen.getByTestId('preview-documents')
    expect(within(figure).getByTestId('preview-badge')).toHaveTextContent('Preview')
    const images = within(figure).getAllByRole('img', { hidden: true })
    expect(images).toHaveLength(2)
    for (const img of images) {
      expect(img.getAttribute('alt')).toMatch(/Preview/)
      expect(img).toHaveAttribute('width', '1200')
      expect(img).toHaveAttribute('height', '750')
    }
    expect(images[0]).toHaveAttribute(
      'src',
      `/assets/${previewFileName('documents', 'en', 'light')}`,
    )
    expect(images[1]).toHaveAttribute(
      'src',
      `/assets/${previewFileName('documents', 'en', 'dark')}`,
    )
  })

  it('says Vorschau in German', () => {
    rendered.on = true
    renderSection('de')
    expect(
      within(screen.getByTestId('preview-customers')).getByTestId('preview-badge'),
    ).toHaveTextContent('Vorschau')
  })
})
