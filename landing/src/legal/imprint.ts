/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { decision, type LegalBlock, type LegalSection, type LegalText } from './document'
import { addressLines, type Operator } from '../operator'

// The imprint of the service (issue 225). The sections follow the imprint of
// ostendorf.tech: the address, the contact, the VAT ID and the person
// editorially responsible. There is no section on dispute resolution, see
// website-conventions. Every fact comes from the operator the deployment
// supplies, see operator.ts, and an optional fact that is not set leaves its
// section or line out.

const WORDS = {
  de: {
    title: 'Impressum',
    contact: 'Kontakt',
    phone: 'Telefon',
    email: 'E-Mail',
    representative: 'Vertreten durch',
    register: 'Registereintrag',
    vatId: 'Umsatzsteuer-ID',
    vatIdText: 'Umsatzsteuer-Identifikationsnummer gemäß § 27a Umsatzsteuergesetz:',
    responsible: 'Redaktionell verantwortlich nach § 18 Abs. 2 MStV',
    dataProtection: 'Datenschutz',
    stand: 'Stand:',
    standNote: 'Datum der Veröffentlichung',
    withoutOperator: 'Die Angaben des Anbieters liegen auf dieser Seite nicht vor.',
  },
  en: {
    title: 'Imprint',
    contact: 'Contact',
    phone: 'Phone',
    email: 'Email',
    representative: 'Represented by',
    register: 'Register entry',
    vatId: 'VAT ID',
    vatIdText: 'VAT identification number per Section 27a of the German VAT Act:',
    responsible:
      'Editorially responsible under Section 18(2) of the German Interstate Media Treaty (MStV)',
    dataProtection: 'Data protection',
    stand: 'Date:',
    standNote: 'Date of publication',
    withoutOperator: 'The details of the provider are not available on this page.',
  },
} as const

/** The imprint of one language. A null operator gives a text that names no one. */
export function imprintText(op: Operator | null, locale: 'de' | 'en'): LegalText {
  const w = WORDS[locale]
  const intro: LegalBlock[] = []
  const sections: LegalSection[] = []
  if (op === null) {
    sections.push({ title: w.contact, blocks: [{ type: 'p', text: w.withoutOperator }] })
  } else {
    const head: LegalBlock[] = [{ type: 'lines', lines: addressLines(op) }]
    if (op.representative !== undefined) {
      head.push({ type: 'p', text: `${w.representative}: ${op.representative}` })
    }
    if (op.register !== undefined) {
      head.push({ type: 'p', text: `${w.register}: ${op.register}` })
    }
    intro.push(...head)

    const contact: string[] = []
    if (op.phone !== undefined) {
      contact.push(`${w.phone}: ${op.phone}`)
    }
    contact.push(`${w.email}: ${op.email}`)
    sections.push({ title: w.contact, blocks: [{ type: 'lines', lines: contact }] })

    if (op.vatId !== undefined) {
      sections.push({
        title: w.vatId,
        blocks: [{ type: 'p', text: `${w.vatIdText} ${op.vatId}` }],
      })
    }
    if (op.contentResponsible !== undefined) {
      sections.push({
        title: w.responsible,
        blocks: [{ type: 'p', text: op.contentResponsible }],
      })
    }
    if (op.dataProtection !== undefined) {
      sections.push({
        title: w.dataProtection,
        blocks: [{ type: 'p', text: op.dataProtection }],
      })
    }
  }
  return {
    title: w.title,
    intro,
    sections,
    stand: { text: w.stand, notes: [decision(w.standNote)] },
  }
}
