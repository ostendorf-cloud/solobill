/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { createGovueI18n } from '@ostendorf-cloud/govue'
import { fireEvent, render, screen, within } from '@testing-library/vue'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { avvDe } from '../legal/avv.de'
import { avvEn } from '../legal/avv.en'
import AvvPage from './AvvPage.vue'

function renderPage(locale: 'de' | 'en') {
  return render(AvvPage, { global: { plugins: [createGovueI18n({ locale })] } })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('AvvPage', () => {
  it('renders the German agreement with its own h1 and the draft and binding notices', () => {
    renderPage('de')

    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1)
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(avvDe.title)
    expect(screen.getByTestId('legal-draft-notice')).toBeVisible()
    expect(screen.getByTestId('legal-binding-notice')).toHaveTextContent(
      'Verbindlich ist die deutsche Fassung.',
    )
    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual(avvDe.sections.map((s) => s.title))
  })

  it('renders the English agreement', () => {
    renderPage('en')

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(avvEn.title)
    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual(avvEn.sections.map((s) => s.title))
  })

  it('numbers the sub items of a clause and keeps the note under its own item', () => {
    renderPage('en')

    const lists = screen.getAllByRole('list')
    const ordered = lists.filter((l) => l.tagName === 'OL')
    expect(ordered.length).toBeGreaterThan(0)
    const first = within(ordered[0]).getAllByRole('listitem')
    expect(first[4]).toHaveTextContent('Acceptance of the agreement:')
    expect(within(first[4]).getByTestId('legal-note')).toHaveAttribute('data-kind', 'decision')
  })

  it('renders the data table of annex 1 with its three columns', () => {
    renderPage('en')

    const table = screen.getByRole('table', { name: 'Annex 1: Data and data subjects' })
    expect(within(table).getAllByRole('columnheader')).toHaveLength(3)
    expect(within(table).getAllByRole('row')).toHaveLength(12)
  })

  it('links the imprint, the privacy page, the terms and the agreement in the footer', () => {
    renderPage('de')

    const footer = screen.getByRole('contentinfo')
    const hrefs = within(footer)
      .getAllByRole('link')
      .map((a) => a.getAttribute('href'))
    expect(hrefs).toEqual(['/de/imprint', '/de/privacy', '/de/terms', '/de/agreement'])
  })

  it('switches the language to the agreement, not to the privacy notice', async () => {
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign })
    renderPage('de')

    await fireEvent.update(screen.getByRole('combobox'), 'en')

    expect(assign).toHaveBeenCalledTimes(1)
    expect(assign).toHaveBeenCalledWith('/en/agreement')
  })
})
