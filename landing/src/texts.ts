import type { LocaleCode } from '@ostendorf-cloud/govue'

// The texts of the shell around the pages: the brand, the navigation, the
// placeholders. The marketing copy of the start page is in locales/ and the
// legal texts are the owner's. govue ships the texts of its own components.

export interface Texts {
  brand: string
  nav: { home: string; login: string }
  legalPlaceholder: { heading: string; text: string }
  legalDocument: {
    draftNotice: string
    bindingNotice: string
    noteDecision: string
    noteUnverified: string
  }
  /** The footer link to the data processing agreement, which govue has no page type for. */
  dpaLink: string
  notFound: { title: string; lead: string; back: string }
}

export const texts: Record<LocaleCode, Texts> = {
  de: {
    brand: 'solobill',
    nav: { home: 'Start', login: 'Anmelden' },
    legalPlaceholder: {
      heading: 'Platzhalter',
      text: 'Dies ist ein Platzhalter und kein rechtlicher Text. Der Betreiber ergänzt hier seinen eigenen Text.',
    },
    legalDocument: {
      draftNotice:
        'Entwurf. Kein Rechtsrat. Der Eigentümer und eine Rechtsanwältin oder ein Rechtsanwalt prüfen den Text vor jeder öffentlichen Registrierung.',
      bindingNotice: 'Verbindlich ist die deutsche Fassung.',
      noteDecision: 'OWNER DECISION:',
      noteUnverified: 'NOT VERIFIED:',
    },
    dpaLink: 'Auftragsverarbeitung (AVV)',
    notFound: {
      title: 'Seite nicht gefunden',
      lead: 'Diese Adresse gibt es nicht.',
      back: 'Zur Startseite',
    },
  },
  en: {
    brand: 'solobill',
    nav: { home: 'Home', login: 'Log in' },
    legalPlaceholder: {
      heading: 'Placeholder',
      text: 'This is a placeholder and no legal text. The operator adds their own text here.',
    },
    legalDocument: {
      draftNotice:
        'Draft. Not legal advice. The owner and a lawyer review the text before any public registration.',
      bindingNotice:
        'The German version is binding. This English text is a convenience translation.',
      noteDecision: 'OWNER DECISION:',
      noteUnverified: 'NOT VERIFIED:',
    },
    dpaLink: 'Data processing agreement',
    notFound: {
      title: 'Page not found',
      lead: 'This address does not exist.',
      back: 'Back to the start page',
    },
  },
}
