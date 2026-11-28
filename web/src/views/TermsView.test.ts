import { createGovueI18n, legalPath } from '@ostendorf-cloud/govue'
import userEvent from '@testing-library/user-event'
import { render, screen, within } from '@testing-library/vue'
import { beforeEach, describe, expect, it } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

import { de, en } from '../i18n/locales'
import { legalRoutes } from '../router/routes/legal'
import { followUrlLocale, withLocale } from '../router/locale'
import TermsView from './TermsView.vue'

async function renderAt(path: string) {
  const router: Router = createRouter({
    history: createMemoryHistory(),
    routes: withLocale(
      legalRoutes,
      () => router,
      () => 'de',
    ),
  })
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, de } })
  const govueI18n = createGovueI18n({ i18n })
  followUrlLocale(router, govueI18n.language)
  await router.push(path)
  await router.isReady()
  const view = render(TermsView, { global: { plugins: [router, i18n, govueI18n] } })
  return { router, view }
}

describe('TermsView', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('is the path govue fixes for the terms in each language', async () => {
    for (const locale of ['de', 'en'] as const) {
      const { router } = await renderAt(legalPath('terms', locale))
      expect(router.currentRoute.value.name).toBe('terms')
      expect(router.currentRoute.value.fullPath).toBe(`/${locale}/terms`)
    }
  })

  it('renders the German text with one h1 and the binding notice', async () => {
    const { view } = await renderAt('/de/terms')

    expect(view.container.querySelectorAll('h1')).toHaveLength(1)
    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe(
      'Allgemeine Geschäftsbedingungen',
    )
    expect(screen.getByTestId('terms-binding-notice').textContent).toBe(de.legal.bindingNotice)
    expect(screen.getByTestId('terms-draft-notice').textContent).toBe(de.legal.draftNotice)
    expect(
      screen.getByRole('heading', { level: 2, name: '1. Geltungsbereich und Vertragspartner' }),
    ).toBeVisible()
    expect(view.container.querySelectorAll('h2')).toHaveLength(12)
  })

  it('renders the English text with the notice that the German text is binding', async () => {
    const { view } = await renderAt('/en/terms')

    expect(view.container.querySelectorAll('h1')).toHaveLength(1)
    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('Terms and conditions')
    expect(screen.getByTestId('terms-binding-notice').textContent).toBe(en.legal.bindingNotice)
    expect(screen.getByTestId('terms-binding-notice').textContent).toMatch(/German version/)
    expect(screen.getByRole('heading', { level: 2, name: '2. Service' })).toBeVisible()
  })

  it.each(['de', 'en'])('shows every owner note visibly in %s', async (locale) => {
    await renderAt(`/${locale}/terms`)

    const notes = screen.getAllByTestId('terms-note')
    expect(notes.length).toBeGreaterThan(10)
    const decisions = notes.filter((n) => n.dataset.kind === 'decision')
    const unverified = notes.filter((n) => n.dataset.kind === 'unverified')
    expect(decisions.length).toBeGreaterThan(0)
    expect(unverified.length).toBeGreaterThan(0)
    for (const note of decisions) {
      expect(within(note).getByText('OWNER DECISION:')).toBeVisible()
    }
    for (const note of unverified) {
      expect(within(note).getByText('NOT VERIFIED:')).toBeVisible()
    }
  })

  it('has the same number of notes in both languages', async () => {
    const counts: number[] = []
    for (const locale of ['de', 'en']) {
      const { view } = await renderAt(`/${locale}/terms`)
      counts.push(screen.getAllByTestId('terms-note').length)
      view.unmount()
    }
    expect(counts[0]).toBe(counts[1])
  })

  it('moves to the other language through the router, with no reload', async () => {
    const user = userEvent.setup()
    const { router } = await renderAt('/en/terms')

    await user.selectOptions(screen.getByRole('combobox', { name: 'Language' }), 'de')

    expect(router.currentRoute.value.fullPath).toBe('/de/terms')
  })
})
