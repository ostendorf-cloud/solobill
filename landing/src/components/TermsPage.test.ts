/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { createGovueI18n } from '@ostendorf-cloud/govue'
import { fireEvent, render, screen, within } from '@testing-library/vue'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { termsDe } from '../legal/terms.de'
import { termsEn } from '../legal/terms.en'
import TermsPage from './TermsPage.vue'

function renderPage(locale: 'de' | 'en') {
  return render(TermsPage, { global: { plugins: [createGovueI18n({ locale })] } })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('TermsPage', () => {
  it('renders the German terms with one h1, the draft notice and the binding notice', () => {
    renderPage('de')

    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1)
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(
      'Allgemeine Geschäftsbedingungen',
    )
    expect(screen.getByTestId('legal-draft-notice')).toHaveTextContent('Entwurf. Kein Rechtsrat.')
    expect(screen.getByTestId('legal-binding-notice')).toHaveTextContent(
      'Verbindlich ist die deutsche Fassung.',
    )
    expect(
      screen.getByRole('heading', { level: 2, name: '1. Geltungsbereich und Vertragspartner' }),
    ).toBeVisible()
  })

  it('renders every section of the German text as an h2', () => {
    renderPage('de')

    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual(termsDe.sections.map((s) => s.title))
  })

  it('renders the English terms with the convenience translation notice', () => {
    renderPage('en')

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Terms and conditions')
    expect(screen.getByTestId('legal-binding-notice')).toHaveTextContent(
      'The German version is binding.',
    )
    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual(termsEn.sections.map((s) => s.title))
  })

  it.each(['de', 'en'] as const)('shows every owner note visibly in %s', (locale) => {
    renderPage(locale)

    const source = locale === 'de' ? termsDe : termsEn
    const expected =
      source.sections.reduce(
        (n, s) =>
          n + (s.notes ?? []).length + s.items.reduce((m, i) => m + (i.notes ?? []).length, 0),
        0,
      ) + source.stand.notes.length
    const notes = screen.getAllByTestId('legal-note')
    expect(notes).toHaveLength(expected)
    for (const note of notes) {
      expect(within(note).getByText(/^(OWNER DECISION:|NOT VERIFIED:)$/)).toBeVisible()
    }
  })

  it('renders the bullets of a paragraph as a list inside the numbered list', () => {
    renderPage('en')

    const withBullets = termsEn.sections
      .flatMap((s) => s.items)
      .filter((i) => (i.bullets ?? []).length > 0)
    expect(withBullets.length).toBeGreaterThan(0)
    for (const item of withBullets) {
      for (const bullet of item.bullets ?? []) {
        expect(screen.getByText(bullet).closest('ul')).not.toBeNull()
      }
    }
  })

  it('links the imprint, the privacy page, the terms and the agreement in the footer', () => {
    renderPage('de')

    const footer = screen.getByRole('contentinfo')
    const hrefs = within(footer)
      .getAllByRole('link')
      .map((a) => a.getAttribute('href'))
    expect(hrefs).toEqual(['/de/imprint', '/de/privacy', '/de/terms', '/de/agreement'])
  })

  it('switches the language to the terms of the other language', async () => {
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign })
    renderPage('de')

    await fireEvent.update(screen.getByRole('combobox'), 'en')

    expect(assign).toHaveBeenCalledWith('/en/terms')
  })
})
