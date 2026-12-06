/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import {
  legalRouteDefs,
  legalRoutes,
  localizeRoutes,
  type LegalPages,
  type LocalizedRoute,
  type RouteDef,
} from '@ostendorf-cloud/govue'
import { h, type Component } from 'vue'

import AvvPage from './components/AvvPage.vue'
import HomePage from './components/HomePage.vue'
import ImprintPage from './components/ImprintPage.vue'
import NotFoundPage from './components/NotFoundPage.vue'
import PrivacyPage from './components/PrivacyPage.vue'
import TermsPage from './components/TermsPage.vue'
import WaitlistResultPage from './components/WaitlistResultPage.vue'
import { WAITLIST_PATHS } from './waitlist'

/**
 * One component per legal page. The terms are the terms of use of the app, so
 * the Go side sets Terms for the app host's redirects too, see
 * internal/frontendserver. The agreement is the data processing agreement
 * (AVV).
 */
const legalPages: LegalPages<Component> = {
  imprint: ImprintPage,
  privacy: { render: () => h(PrivacyPage) },
  terms: TermsPage,
  agreement: AvvPage,
}

/**
 * The route table of the site. Every public route is prerendered once per
 * language and listed in the sitemap, and the frontend server serves it at
 * its exact path. A new page is one line here and one case in componentFor.
 */
export const routes: RouteDef[] = [
  { path: '/', public: true },
  { path: WAITLIST_PATHS.checkInbox, public: true },
  { path: WAITLIST_PATHS.confirm, public: true },
  { path: WAITLIST_PATHS.unsubscribe, public: true },
  { path: WAITLIST_PATHS.expired, public: true },
  ...legalRouteDefs(legalPages),
]

/**
 * The result pages of the waitlist by route, see WaitlistResultPage. The
 * mails link to the confirm and the unsubscribe page, so the deployment's
 * WAITLIST_CONFIRM_URL and WAITLIST_UNSUBSCRIBE_URL name their paths.
 */
const waitlistPages: Record<string, Component> = {
  [WAITLIST_PATHS.checkInbox]: { render: () => h(WaitlistResultPage, { kind: 'check-inbox' }) },
  [WAITLIST_PATHS.confirm]: { render: () => h(WaitlistResultPage, { kind: 'confirm' }) },
  [WAITLIST_PATHS.unsubscribe]: { render: () => h(WaitlistResultPage, { kind: 'unsubscribe' }) },
  [WAITLIST_PATHS.expired]: { render: () => h(WaitlistResultPage, { kind: 'expired' }) },
}

/** The records of the legal pages, to find the component of a variant. */
const legalRecords = legalRoutes(legalPages)

/** The component of one language variant of a route. */
export function componentFor(variant: LocalizedRoute): Component {
  if (variant.source === '/') {
    return HomePage
  }
  const waitlist = waitlistPages[variant.source]
  if (waitlist !== undefined) {
    return waitlist
  }
  const record = legalRecords.find((r) => r.path === variant.path)
  if (record === undefined) {
    throw new Error(`landing: no component for the route ${variant.path}`)
  }
  return record.component
}

/** The prefixed paths of every page, the sitemap's locs. */
const variants = localizeRoutes(routes)

/**
 * The component of the page at a browser path, the 404 page for a path that
 * is no page. The prerendered markup is for the first paint and the client
 * mounts the same component over it.
 */
export function componentForPath(path: string): Component {
  const variant = variants.find((v) => v.path === path)
  return variant === undefined ? NotFoundPage : componentFor(variant)
}

export { NotFoundPage }
