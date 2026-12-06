/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { createGovueI18n } from '@ostendorf-cloud/govue'
import { render, screen, within } from '@testing-library/vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, type Component } from 'vue'

import { messages } from '../locales'
import { FORMALITY } from '../site'
import * as waitlist from '../waitlist'
import type * as WaitlistModule from '../waitlist'
import WaitlistSection from './WaitlistSection.vue'

vi.mock('../waitlist', async (importOriginal) => ({
  ...(await importOriginal<typeof WaitlistModule>()),
  goTo: vi.fn(),
}))

function renderSection(locale: 'de' | 'en', stubs: Record<string, Component> = {}) {
  return render(WaitlistSection, {
    global: { plugins: [createGovueI18n({ locale, formality: FORMALITY })], stubs },
  })
}

beforeEach(() => {
  vi.mocked(waitlist.goTo).mockClear()
})

describe.each(['de', 'en'] as const)('the waitlist section in %s', (locale) => {
  const m = messages[locale].waitlist

  it('shows the form with the email field, the consent box and a submit button', () => {
    renderSection(locale)

    const section = screen.getByRole('region', { name: m.heading })
    expect(within(section).getByRole('textbox')).toHaveAttribute('type', 'email')
    expect(within(section).getByRole('checkbox')).not.toBeChecked()
    expect(within(section).getByRole('heading', { level: 3 })).toHaveTextContent(m.formTitle)
    expect(within(section).getByRole('button')).toBeInTheDocument()
  })

  it('names the launch notice and product news in the consent text and links the privacy policy', () => {
    renderSection(locale)

    const label = screen.getByRole('checkbox').closest('label')
    expect(label).toHaveTextContent(m.consent.label)
    expect(
      within(label as HTMLElement).getByRole('link', { name: m.consent.privacyLink }),
    ).toHaveAttribute('href', `/${locale}/privacy`)
  })

  it('keeps the submit button off in a browser that cannot run the proof of work', async () => {
    // jsdom has no Worker, which is what such a browser lacks.
    renderSection(locale)

    expect(await screen.findByRole('button')).toBeDisabled()
    expect(
      await screen.findByText(/Browser kann die Spam-Prüfung|browser cannot run the spam check/),
    ).toBeInTheDocument()
  })

  it('says that the form needs JavaScript, in the markup a browser without script shows', () => {
    const { container } = renderSection(locale)

    const notice = container.querySelector('noscript')
    expect(notice).not.toBeNull()
    expect(notice?.textContent).toMatch(/JavaScript/)
  })

  it('shows the privacy facts next to the form: what, how long, basis, unsubscribe', () => {
    renderSection(locale)

    const section = screen.getByRole('region', { name: m.privacy.heading })
    expect(
      within(section)
        .getAllByRole('term')
        .map((el) => el.textContent),
    ).toEqual(m.privacy.items.map((i) => i.title))
    expect(section).toHaveTextContent('48')
    expect(section).toHaveTextContent('12')
    expect(section).toHaveTextContent('6')
  })

  it('stays on the page until the API accepted the request', () => {
    renderSection(locale)

    expect(waitlist.goTo).not.toHaveBeenCalled()
  })

  it('leads to the check your inbox page once the API accepted the request', () => {
    const Form = defineComponent({
      emits: ['requested'],
      setup(_, { emit }) {
        return () => h('button', { type: 'button', onClick: () => emit('requested') }, 'accepted')
      },
    })
    renderSection(locale, { GovueWaitlistForm: Form })

    screen.getByRole('button', { name: 'accepted' }).click()

    expect(waitlist.goTo).toHaveBeenCalledWith('/waitlist/check-inbox', locale)
  })
})
