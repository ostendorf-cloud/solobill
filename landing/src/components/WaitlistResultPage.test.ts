/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { createGovueI18n } from '@ostendorf-cloud/govue'
import { render, screen, waitFor } from '@testing-library/vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { messages } from '../locales'
import { FORMALITY } from '../site'
import WaitlistResultPage from './WaitlistResultPage.vue'

type Kind = 'check-inbox' | 'confirm' | 'unsubscribe' | 'expired'

function renderPage(kind: Kind, locale: 'de' | 'en' = 'de') {
  return render(WaitlistResultPage, {
    props: { kind },
    global: { plugins: [createGovueI18n({ locale, formality: FORMALITY })] },
  })
}

/** Opens the page as a mail link would, with the token in the query. */
function openAt(path: string, query: string) {
  window.history.replaceState(null, '', `${path}${query}`)
}

function answer(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

let fetchMock: ReturnType<typeof vi.fn<typeof globalThis.fetch>>

beforeEach(() => {
  fetchMock = vi.fn<typeof globalThis.fetch>()
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  vi.unstubAllGlobals()
  window.history.replaceState(null, '', '/')
})

describe.each(['de', 'en'] as const)('the result pages in %s', (locale) => {
  const p = messages[locale].waitlist.pages

  it('check your inbox says to confirm and where the mail comes from', () => {
    renderPage('check-inbox', locale)

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(p.checkInbox.title)
    expect(screen.getByText(p.checkInbox.lead)).toBeInTheDocument()
    expect(screen.getByTestId('waitlist-hint')).toHaveTextContent(p.checkInbox.hint)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('link expired says what to do and sends nothing', () => {
    renderPage('expired', locale)

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(p.expired.title)
    expect(screen.getByTestId('waitlist-hint')).toHaveTextContent(p.expired.hint)
    expect(screen.getByRole('link', { name: p.back })).toHaveAttribute(
      'href',
      `/${locale}/#waitlist`,
    )
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('confirmed shows after the API accepted the token', async () => {
    openAt('/waitlist/confirm', '?token=abc')
    fetchMock.mockResolvedValue(answer(200, { ok: true }))
    renderPage('confirm', locale)

    // The first state is the check, before the answer.
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(p.working.title)
    await waitFor(() =>
      expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(p.confirmed.title),
    )
    const [url, init] = fetchMock.mock.calls[0] ?? []
    expect(url).toBe('/api/v1/waitlist/confirm')
    expect(JSON.parse(init?.body as string)).toEqual({ token: 'abc' })
  })

  it('unsubscribed shows after the API accepted the token', async () => {
    openAt('/waitlist/unsubscribe', '?token=xyz')
    fetchMock.mockResolvedValue(answer(200, { ok: true }))
    renderPage('unsubscribe', locale)

    await waitFor(() =>
      expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(p.unsubscribed.title),
    )
    expect(fetchMock.mock.calls[0]?.[0]).toBe('/api/v1/waitlist/unsubscribe')
  })

  it.each(['confirm', 'unsubscribe'] as const)(
    'link expired shows when the API refuses the token of %s',
    async (kind) => {
      openAt(`/waitlist/${kind}`, '?token=old')
      fetchMock.mockResolvedValue(
        answer(400, { error: { code: 'token_invalid', message: 'the link is not valid' } }),
      )
      renderPage(kind, locale)

      await waitFor(() =>
        expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(p.expired.title),
      )
    },
  )

  it.each(['confirm', 'unsubscribe'] as const)(
    'link expired shows without a token on %s, and nothing is sent',
    async (kind) => {
      openAt(`/waitlist/${kind}`, '')
      renderPage(kind, locale)

      await waitFor(() =>
        expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(p.expired.title),
      )
      expect(fetchMock).not.toHaveBeenCalled()
    },
  )

  it('offers a retry after a failure that is not a refused token, and the retry can succeed', async () => {
    openAt('/waitlist/confirm', '?token=abc')
    fetchMock.mockRejectedValueOnce(new TypeError('network'))
    renderPage('confirm', locale)

    const retry = await screen.findByRole('button', { name: p.failed.retry })
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(p.failed.title)

    fetchMock.mockResolvedValue(answer(200, { ok: true }))
    retry.click()

    await waitFor(() =>
      expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(p.confirmed.title),
    )
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('keeps the token in the link to the other language', async () => {
    openAt('/waitlist/confirm', '?token=abc')
    fetchMock.mockResolvedValue(answer(200, { ok: true }))
    renderPage('confirm', locale)

    const other = locale === 'de' ? 'en' : 'de'
    const links = await screen.findAllByRole('link')
    const href = links
      .map((a) => a.getAttribute('href'))
      .find((h) => h?.startsWith(`/${other}/waitlist/confirm`))
    expect(href).toBe(`/${other}/waitlist/confirm?token=abc`)
  })
})
