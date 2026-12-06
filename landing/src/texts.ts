/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import type { LocaleCode } from '@ostendorf-cloud/govue'

// The texts of the shell around the pages: the brand, the navigation, the
// placeholders. The marketing copy of the start page is in locales/ and the
// legal texts are the owner's. govue ships the texts of its own components.

export interface Texts {
  brand: string
  nav: { home: string; login: string }
  legalDocument: {
    draftNotice: string
    bindingNotice: string
    noteDecision: string
    noteUnverified: string
  }
  notFound: { title: string; lead: string; back: string }
}

export const texts: Record<LocaleCode, Texts> = {
  de: {
    brand: 'solobill',
    nav: { home: 'Start', login: 'Anmelden' },
    legalDocument: {
      draftNotice:
        'Entwurf. Kein Rechtsrat. Der Eigentümer und eine Rechtsanwältin oder ein Rechtsanwalt prüfen den Text vor jeder öffentlichen Registrierung.',
      bindingNotice: 'Verbindlich ist die deutsche Fassung.',
      noteDecision: 'OWNER DECISION:',
      noteUnverified: 'NOT VERIFIED:',
    },
    notFound: {
      title: 'Seite nicht gefunden',
      lead: 'Diese Adresse gibt es nicht.',
      back: 'Zur Startseite',
    },
  },
  en: {
    brand: 'solobill',
    nav: { home: 'Home', login: 'Log in' },
    legalDocument: {
      draftNotice:
        'Draft. Not legal advice. The owner and a lawyer review the text before any public registration.',
      bindingNotice:
        'The German version is binding. This English text is a convenience translation.',
      noteDecision: 'OWNER DECISION:',
      noteUnverified: 'NOT VERIFIED:',
    },
    notFound: {
      title: 'Page not found',
      lead: 'This address does not exist.',
      back: 'Back to the start page',
    },
  },
}
