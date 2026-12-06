/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { describe, expect, it } from 'vitest'

import AvvPage from './components/AvvPage.vue'
import HomePage from './components/HomePage.vue'
import NotFoundPage from './components/NotFoundPage.vue'
import TermsPage from './components/TermsPage.vue'
import { componentForPath } from './pages'

describe('componentForPath', () => {
  const cases = [
    { name: 'the German start page', path: '/de/', want: HomePage },
    { name: 'the English start page', path: '/en/', want: HomePage },
    { name: 'an unknown path', path: '/de/unknown', want: NotFoundPage },
    { name: 'a path without a language', path: '/unknown', want: NotFoundPage },
    { name: 'the slash form of a page', path: '/de/imprint/', want: NotFoundPage },
    { name: 'the German terms', path: '/de/terms', want: TermsPage },
    { name: 'the English terms', path: '/en/terms', want: TermsPage },
    { name: 'the unprefixed terms, a redirect of the server', path: '/terms', want: NotFoundPage },
    { name: 'the German alias, a redirect of the server', path: '/agb', want: NotFoundPage },
  ]

  for (const tc of cases) {
    it(tc.name, () => {
      expect(componentForPath(tc.path)).toBe(tc.want)
    })
  }

  it.each(['check-inbox', 'confirm', 'unsubscribe', 'expired'])(
    'serves the waitlist page %s in both languages, not the 404 page',
    (name) => {
      for (const code of ['de', 'en']) {
        const component = componentForPath(`/${code}/waitlist/${name}`)
        expect(component).not.toBe(NotFoundPage)
        expect(component).not.toBe(HomePage)
      }
      expect(componentForPath(`/waitlist/${name}`)).toBe(NotFoundPage)
    },
  )

  it('gives the legal pages their own component, not the start page', () => {
    expect(componentForPath('/de/imprint')).not.toBe(HomePage)
    expect(componentForPath('/en/privacy')).not.toBe(NotFoundPage)
  })

  it('serves the privacy notice and the agreement as documents, not as placeholders', () => {
    expect(componentForPath('/de/agreement')).toBe(AvvPage)
    expect(componentForPath('/en/agreement')).toBe(AvvPage)
    expect(componentForPath('/de/privacy')).not.toBe(componentForPath('/de/imprint'))
  })
})
