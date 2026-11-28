import { createGovueI18n } from '@ostendorf-cloud/govue'
import userEvent from '@testing-library/user-event'
import { render, screen, within } from '@testing-library/vue'
import { describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

import { de, en } from '../i18n/locales'
import { blockNotes } from '../legal/document'
import { privacyDe } from '../legal/privacy.de'
import { privacyEn } from '../legal/privacy.en'
import { followUrlLocale, withLocale } from '../router/locale'
import PrivacyView from './PrivacyView.vue'

const stub = { template: '<div />' }

async function renderAt(path: string) {
  const router: Router = createRouter({
    history: createMemoryHistory(),
    routes: withLocale(
      [
        { path: '/', name: 'home', component: stub },
        { path: '/privacy', name: 'privacy', component: PrivacyView },
      ],
      () => router,
      () => 'en',
    ),
  })
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, de } })
  const govueI18n = createGovueI18n({ i18n })
  followUrlLocale(router, govueI18n.language)
  await router.push(path)
  await router.isReady()
  render(PrivacyView, { global: { plugins: [router, i18n, govueI18n] } })
  return router
}

describe('PrivacyView', () => {
  it('renders the German notice with one h1, the draft notice and the binding notice', async () => {
    await renderAt('/de/privacy')

    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1)
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Datenschutzerklärung')
    expect(screen.getByTestId('legal-draft-notice')).toHaveTextContent('Entwurf. Kein Rechtsrat.')
    expect(screen.getByTestId('legal-binding-notice')).toHaveTextContent(
      'Verbindlich ist die deutsche Fassung.',
    )
  })

  it('renders every section of the German text as an h2', async () => {
    await renderAt('/de/privacy')

    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual(privacyDe.sections.map((s) => s.title))
  })

  it('renders the English notice on the English path, with the convenience translation notice', async () => {
    await renderAt('/en/privacy')

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Privacy notice')
    expect(screen.getByTestId('legal-binding-notice')).toHaveTextContent(
      'The German version is binding.',
    )
    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual(privacyEn.sections.map((s) => s.title))
  })

  it('shows every open note visibly with a label that is the same in both languages', async () => {
    await renderAt('/en/privacy')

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

  it('renders the cookie table with its head and five rows', async () => {
    await renderAt('/en/privacy')

    const table = screen.getByRole('table', { name: '4. Cookies and local storage' })
    expect(within(table).getAllByRole('columnheader')).toHaveLength(3)
    expect(within(table).getAllByRole('row')).toHaveLength(6)
    expect(within(table).getByRole('cell', { name: '__Host-session' })).toBeVisible()
  })

  it('links back to the start page of the language of the URL', async () => {
    await renderAt('/de/privacy')

    expect(screen.getByRole('link', { name: 'Zurück zur Startseite' })).toHaveAttribute(
      'href',
      '/de',
    )
  })

  it('switches the language through the router to the same page', async () => {
    const router = await renderAt('/de/privacy')
    const user = userEvent.setup()

    await user.selectOptions(screen.getByRole('combobox'), 'en')

    await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe('/en/privacy'))
    expect(router.currentRoute.value.name).toBe('privacy')
  })
})
