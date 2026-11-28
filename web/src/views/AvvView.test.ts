import { createGovueI18n } from '@ostendorf-cloud/govue'
import userEvent from '@testing-library/user-event'
import { render, screen, within } from '@testing-library/vue'
import { describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

import { de, en } from '../i18n/locales'
import { avvDe } from '../legal/avv.de'
import { avvEn } from '../legal/avv.en'
import { followUrlLocale, withLocale } from '../router/locale'
import AvvView from './AvvView.vue'

const stub = { template: '<div />' }

async function renderAt(path: string) {
  const router: Router = createRouter({
    history: createMemoryHistory(),
    routes: withLocale(
      [
        { path: '/', name: 'home', component: stub },
        { path: '/privacy', name: 'privacy', component: stub },
        { path: '/dpa', name: 'dpa', component: AvvView },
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
  render(AvvView, { global: { plugins: [router, i18n, govueI18n] } })
  return router
}

describe('AvvView', () => {
  it('renders the German agreement with its own h1 and the draft and binding notices', async () => {
    await renderAt('/de/dpa')

    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1)
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(avvDe.title)
    expect(screen.getByTestId('legal-draft-notice')).toBeVisible()
    expect(screen.getByTestId('legal-binding-notice')).toHaveTextContent(
      'Verbindlich ist die deutsche Fassung.',
    )
    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual(avvDe.sections.map((s) => s.title))
  })

  it('renders the English agreement on the English path', async () => {
    await renderAt('/en/dpa')

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(avvEn.title)
    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(headings).toEqual(avvEn.sections.map((s) => s.title))
  })

  it('numbers the sub items of a clause and keeps the note under its own item', async () => {
    await renderAt('/en/dpa')

    const lists = screen.getAllByRole('list')
    const ordered = lists.filter((l) => l.tagName === 'OL')
    expect(ordered.length).toBeGreaterThan(0)
    const first = within(ordered[0]).getAllByRole('listitem')
    expect(first[4]).toHaveTextContent('Acceptance of the agreement:')
    expect(within(first[4]).getByTestId('legal-note')).toHaveAttribute('data-kind', 'decision')
  })

  it('renders the data table of annex 1 with its three columns', async () => {
    await renderAt('/en/dpa')

    const table = screen.getByRole('table', { name: 'Annex 1: Data and data subjects' })
    expect(within(table).getAllByRole('columnheader')).toHaveLength(3)
    expect(within(table).getAllByRole('row')).toHaveLength(12)
  })

  it('switches the language to the agreement, not to the privacy notice', async () => {
    const router = await renderAt('/de/dpa')
    const user = userEvent.setup()

    await user.selectOptions(screen.getByRole('combobox'), 'en')

    await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe('/en/dpa'))
    expect(router.currentRoute.value.name).toBe('dpa')
  })
})
