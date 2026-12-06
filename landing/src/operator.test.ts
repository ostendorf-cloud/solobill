/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { createGovueI18n } from '@ostendorf-cloud/govue'
import { render, screen } from '@testing-library/vue'
import { afterEach, describe, expect, it } from 'vitest'

import AvvPage from './components/AvvPage.vue'
import ImprintPage from './components/ImprintPage.vue'
import PrivacyPage from './components/PrivacyPage.vue'
import TermsPage from './components/TermsPage.vue'
import { imprintText } from './legal/imprint'
import { privacyDe } from './legal/privacy.de'
import { textStrings } from './legal/document'
import {
  addressLines,
  fillOperator,
  loadOperator,
  operator,
  OPERATOR_META,
  parseOperator,
  type Operator,
} from './operator'

// An invented operator. No fact of a real one belongs in this repository.
const fixture: Operator = {
  name: 'Example Operator',
  street: 'Example Street 1',
  postalCode: '00000',
  city: 'Exampleville',
  email: 'legal@example.com',
  country: 'Exampleland',
  phone: '+00 000 000000',
  representative: 'Eve Example',
  register: 'Example Register 0',
  vatId: 'XX000000000',
  contentResponsible: 'Eve Example, Example Street 1, 00000 Exampleville',
  dataProtection: 'privacy@example.com',
}

const required: Operator = {
  name: fixture.name,
  street: fixture.street,
  postalCode: fixture.postalCode,
  city: fixture.city,
  email: fixture.email,
}

function metaDocument(content: string | null): Document {
  const doc = document.implementation.createHTMLDocument('')
  if (content !== null) {
    const tag = doc.createElement('meta')
    tag.setAttribute('name', OPERATOR_META)
    tag.setAttribute('content', content)
    doc.head.append(tag)
  }
  return doc
}

afterEach(() => {
  operator.value = null
})

describe('parseOperator', () => {
  it.each([
    ['a missing tag', null],
    ['the unreplaced token', '__SOLOBILL_OPERATOR__'],
    ['no JSON', '{"name"'],
    ['a JSON string', '"x"'],
    ['null', 'null'],
    ['a missing required field', JSON.stringify({ ...required, city: undefined })],
    ['an empty required field', JSON.stringify({ ...required, email: '' })],
    ['a required field of the wrong type', JSON.stringify({ ...required, street: 1 })],
  ])('gives null for %s', (_, raw) => {
    expect(parseOperator(raw)).toBeNull()
  })

  it('reads every field and drops an empty or foreign optional one', () => {
    const raw = JSON.stringify({ ...fixture, phone: '', vatId: 3, extra: 'x' })
    const want: Partial<Operator> = { ...fixture }
    delete want.phone
    delete want.vatId
    expect(parseOperator(raw)).toEqual(want)
  })
})

describe('loadOperator', () => {
  it('reads the meta tag into the operator', () => {
    loadOperator(metaDocument(JSON.stringify(fixture)))
    expect(operator.value).toEqual(fixture)
  })

  it('leaves no operator when the tag is missing or still the token', () => {
    loadOperator(metaDocument(null))
    expect(operator.value).toBeNull()
    loadOperator(metaDocument('__SOLOBILL_OPERATOR__'))
    expect(operator.value).toBeNull()
  })
})

describe('fillOperator', () => {
  it('puts the operator in place of every token of the privacy notice', () => {
    const strings = textStrings(fillOperator(privacyDe, fixture, 'de')).join('\n')

    expect(strings).toContain('Example Street 1')
    expect(strings).toContain('00000 Exampleville')
    expect(strings).toContain('E-Mail: legal@example.com')
    expect(strings).toContain('privacy@example.com')
    expect(strings).not.toMatch(/\{(operator|email|contact|address)\}/)
  })

  it('uses the email for the data protection contact when none is set', () => {
    const strings = textStrings(fillOperator(privacyDe, required, 'de')).join('\n')
    expect(strings).toContain('Wenden Sie sich an legal@example.com.')
  })

  it('points to the imprint without an operator and leaves no token', () => {
    const strings = textStrings(fillOperator(privacyDe, null, 'de')).join('\n')
    expect(strings).toContain('im Impressum genannte')
    expect(strings).not.toMatch(/\{(operator|email|contact|address)\}/)
  })

  it('does not interpret a dollar sign in a value', () => {
    const op = { ...fixture, name: "$& $1 $'" }
    const strings = textStrings(fillOperator(privacyDe, op, 'de')).join('\n')
    expect(strings).toContain("$& $1 $'")
  })
})

describe('addressLines', () => {
  it('leaves the country out when it is not set', () => {
    expect(addressLines(required)).toEqual([
      'Example Operator',
      'Example Street 1',
      '00000 Exampleville',
    ])
  })
})

describe('imprintText', () => {
  it('renders every fact and no dispute resolution section', () => {
    const text = textStrings(imprintText(fixture, 'en')).join('\n')
    for (const fact of Object.values(fixture)) {
      expect(text).toContain(fact)
    }
    expect(text).not.toMatch(/dispute|Streitbeilegung/i)
  })

  it('leaves out the line of an optional fact that is not set', () => {
    const text = textStrings(imprintText(required, 'de')).join('\n')
    expect(text).toContain('E-Mail: legal@example.com')
    expect(text).not.toMatch(/Telefon|Umsatzsteuer|Redaktionell|Vertreten|Registereintrag/)
  })

  it('names no one without an operator', () => {
    const text = textStrings(imprintText(null, 'de')).join('\n')
    expect(text).not.toContain('example')
    expect(text).toContain('nicht vor')
  })
})

describe('the legal pages', () => {
  const pages = [
    ['imprint', ImprintPage],
    ['privacy', PrivacyPage],
    ['terms', TermsPage],
    ['agreement', AvvPage],
  ] as const

  it.each(pages)('the %s page shows the injected operator and escapes it', (_, page) => {
    operator.value = { ...fixture, name: '<b>Example</b> & Co' }
    const { container } = render(page, { global: { plugins: [createGovueI18n({ locale: 'de' })] } })

    expect(container.textContent).toContain('legal@example.com')
    expect(container.textContent).toContain('<b>Example</b> & Co')
    expect(container.querySelector('b')).toBeNull()
  })

  it.each(pages)('the %s page names no operator fact without one', (_, page) => {
    render(page, { global: { plugins: [createGovueI18n({ locale: 'en' })] } })

    expect(screen.queryByText(/example\.com/)).toBeNull()
    expect(document.body.textContent).not.toMatch(/\{(operator|email|contact|address)\}/)
  })
})
