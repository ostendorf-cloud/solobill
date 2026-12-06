/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { createGovueI18n } from '@ostendorf-cloud/govue'
import { render, screen, within } from '@testing-library/vue'
import { beforeEach, describe, expect, it } from 'vitest'

import { FORMALITY } from '../site'
import { messages } from '../locales'
import { DEFAULT_CONFIG, siteConfig } from '../siteConfig'
import HomePage from './HomePage.vue'

function renderHome(locale: 'de' | 'en') {
  return render(HomePage, {
    global: { plugins: [createGovueI18n({ locale, formality: FORMALITY })] },
  })
}

beforeEach(() => {
  Object.assign(siteConfig, DEFAULT_CONFIG, { loaded: true })
})

describe.each(['de', 'en'] as const)('the start page in %s', (locale) => {
  const m = messages[locale]

  it('has one h1 and the six sections in order', () => {
    renderHome(locale)

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(m.hero.title)
    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual([
      m.problem.heading,
      m.capabilities.heading,
      m.previews.heading,
      m.status.heading,
      m.pricing.heading,
      m.waitlist.heading,
      m.waitlist.privacy.heading,
    ])
  })

  it('says in the hero that the product is in development', () => {
    renderHome(locale)

    expect(screen.getByTestId('status-badge')).toHaveTextContent(m.hero.status)
    expect(screen.getByText(m.hero.lead)).toBeInTheDocument()
    expect(screen.getByText(m.status.text)).toBeInTheDocument()
  })

  it('lists every problem', () => {
    renderHome(locale)

    const section = screen.getByRole('region', { name: m.problem.heading })
    expect(
      within(section)
        .getAllByRole('listitem')
        .map((li) => li.textContent),
    ).toEqual(m.problem.items)
  })

  it('lists every capability with a planned badge', () => {
    renderHome(locale)

    const section = screen.getByRole('region', { name: m.capabilities.heading })
    const items = within(section).getAllByRole('listitem')
    expect(items).toHaveLength(m.capabilities.items.length)
    items.forEach((li, i) => {
      const want = m.capabilities.items[i]
      expect(within(li).getByRole('heading', { level: 3 })).toHaveTextContent(want?.title ?? '')
      expect(li).toHaveTextContent(want?.text ?? '')
      expect(li).toHaveTextContent(m.capabilities.badge)
    })
  })

  it('says that prices follow and names no figure', () => {
    renderHome(locale)

    const section = screen.getByRole('region', { name: m.pricing.heading })
    expect(section).toHaveTextContent(m.pricing.text)
    expect(section.textContent).not.toMatch(/\d/)
  })

  it('links only the login button and the privacy policy with the default configuration', () => {
    renderHome(locale)

    const main = screen.getByRole('main')
    const hrefs = within(main)
      .getAllByRole('link')
      .map((a) => a.getAttribute('href'))
    expect(hrefs).toEqual(['https://app.solobill.de/login', `/${locale}/privacy`])
  })

  it('links the app buttons and the privacy policy when registration is enabled', () => {
    Object.assign(siteConfig, { registrationEnabled: true })
    renderHome(locale)

    const main = screen.getByRole('main')
    const hrefs = within(main)
      .getAllByRole('link')
      .map((a) => a.getAttribute('href'))
    expect(hrefs).toEqual([
      'https://app.solobill.de/login',
      'https://app.solobill.de/register',
      `/${locale}/privacy`,
    ])
  })
})
