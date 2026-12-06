/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { createGovueI18n } from '@ostendorf-cloud/govue'
import { fireEvent, render, screen, within } from '@testing-library/vue'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { blockNotes } from '../legal/document'
import { privacyDe } from '../legal/privacy.de'
import { privacyEn } from '../legal/privacy.en'
import PrivacyPage from './PrivacyPage.vue'

function renderPage(locale: 'de' | 'en') {
  return render(PrivacyPage, { global: { plugins: [createGovueI18n({ locale })] } })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('PrivacyPage', () => {
  it('renders the German notice with one h1, the draft notice and the binding notice', () => {
    renderPage('de')

    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1)
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Datenschutzerklärung')
    expect(screen.getByTestId('legal-draft-notice')).toHaveTextContent('Entwurf. Kein Rechtsrat.')
    expect(screen.getByTestId('legal-binding-notice')).toHaveTextContent(
      'Verbindlich ist die deutsche Fassung.',
    )
  })

  it('renders every section of the German text as an h2', () => {
    renderPage('de')

    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual(privacyDe.sections.map((s) => s.title))
  })

  it('renders the English notice with the convenience translation notice', () => {
    renderPage('en')

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Privacy notice')
    expect(screen.getByTestId('legal-binding-notice')).toHaveTextContent(
      'The German version is binding.',
    )
    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual(privacyEn.sections.map((s) => s.title))
  })

  it('covers the website and the app in one notice', () => {
    for (const text of [privacyDe, privacyEn]) {
      const intro = text.intro[0]
      const words = intro.type === 'p' ? intro.text : ''
      expect(words).toMatch(/website solobill\.de/i)
      expect(words).toContain('app.solobill.de')
      expect(words).not.toMatch(/eigene Erklärung|own policy/)
    }
  })

  it('shows every open note visibly with a label that is the same in both languages', () => {
    renderPage('en')

    const notes = screen.getAllByTestId('legal-note')
    expect(notes.length).toBeGreaterThan(0)
    const expected = [...privacyEn.intro, ...privacyEn.sections.flatMap((s) => s.blocks)].flatMap(
      blockNotes,
    )
    expect(notes).toHaveLength(expected.length + privacyEn.stand.notes.length)
    for (const note of notes) {
      const label = within(note).getByText(/^(OWNER DECISION:|NOT VERIFIED:)$/)
      expect(label).toBeVisible()
    }
  })

  it('renders the cookie table with its head and five rows', () => {
    renderPage('en')

    const table = screen.getByRole('table', { name: '4. Cookies and local storage' })
    expect(within(table).getAllByRole('columnheader')).toHaveLength(3)
    expect(within(table).getAllByRole('row')).toHaveLength(6)
    expect(within(table).getByRole('cell', { name: '__Host-session' })).toBeVisible()
  })

  it('links back to the start page of the language', () => {
    renderPage('de')

    expect(screen.getByRole('link', { name: 'Zurück zur Startseite' })).toHaveAttribute(
      'href',
      '/de/',
    )
  })

  it('links the imprint, the privacy page, the terms and the agreement in the footer', () => {
    renderPage('en')

    const footer = screen.getByRole('contentinfo')
    const hrefs = within(footer)
      .getAllByRole('link')
      .map((a) => a.getAttribute('href'))
    expect(hrefs).toEqual(['/en/imprint', '/en/privacy', '/en/terms', '/en/agreement'])
  })

  it('switches the language to the privacy page of the other language', async () => {
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign })
    renderPage('de')

    await fireEvent.update(screen.getByRole('combobox'), 'en')

    expect(assign).toHaveBeenCalledWith('/en/privacy')
  })
})
