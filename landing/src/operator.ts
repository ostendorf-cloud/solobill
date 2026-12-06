/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { ref } from 'vue'

/**
 * The operator the legal pages name: the provider of the imprint, the
 * controller of the privacy notice. No fact of it lives in this repository.
 * cmd/site-frontend reads it from OPERATOR_* in the deployment and writes it
 * as JSON into <meta name="solobill-operator"> of the imprint, privacy, terms
 * and agreement page, see internal/siteserver. The key names are govue's
 * operator package.
 */
export interface Operator {
  name: string
  street: string
  postalCode: string
  city: string
  email: string
  country?: string
  phone?: string
  representative?: string
  register?: string
  vatId?: string
  contentResponsible?: string
  dataProtection?: string
}

/** The name of the meta tag that carries the operator. */
export const OPERATOR_META = 'solobill-operator'

const REQUIRED = ['name', 'street', 'postalCode', 'city', 'email'] as const
const OPTIONAL = [
  'country',
  'phone',
  'representative',
  'register',
  'vatId',
  'contentResponsible',
  'dataProtection',
] as const

/**
 * The operator of a meta tag's content, or null. Null covers a missing tag, the
 * unreplaced token of the prerendered file and the build served without the
 * server, a body that is no JSON and a body without the five required fields.
 * A page then names no operator fact, see inline.
 */
export function parseOperator(raw: string | null | undefined): Operator | null {
  if (raw === null || raw === undefined) {
    return null
  }
  let body: unknown
  try {
    body = JSON.parse(raw)
  } catch {
    return null
  }
  if (typeof body !== 'object' || body === null) {
    return null
  }
  const fields = body as Record<string, unknown>
  const result: Record<string, string> = {}
  for (const key of REQUIRED) {
    const value = fields[key]
    if (typeof value !== 'string' || value === '') {
      return null
    }
    result[key] = value
  }
  for (const key of OPTIONAL) {
    const value = fields[key]
    if (typeof value === 'string' && value !== '') {
      result[key] = value
    }
  }
  return result as unknown as Operator
}

/**
 * The operator of the page. It is null in the prerendered markup and until
 * loadOperator ran: the prerender has no server to name one, and the client
 * mounts over it with createApp, so the markup is never hydrated.
 */
export const operator = ref<Operator | null>(null)

/** Reads the meta tag of the document into `operator`. */
export function loadOperator(doc: Document = document): void {
  const tag = doc.querySelector(`meta[name="${OPERATOR_META}"]`)
  operator.value = parseOperator(tag?.getAttribute('content'))
}

/** The postal address lines: name, street, postal code and city, country. */
export function addressLines(op: Operator | null): string[] {
  if (op === null) {
    return []
  }
  const lines = [op.name, op.street, `${op.postalCode} ${op.city}`]
  if (op.country !== undefined) {
    lines.push(op.country)
  }
  return lines
}

/**
 * What the tokens of a legal text become on a page that has no operator: the
 * prerendered markup and a build served without the server. The text points
 * to the imprint instead of naming a fact.
 */
const FALLBACK: Record<'de' | 'en', Record<'operator' | 'email' | 'contact', string>> = {
  de: {
    operator: 'der im Impressum genannte Anbieter',
    email: 'die im Impressum genannte E-Mail-Adresse',
    contact: 'die im Impressum genannte E-Mail-Adresse',
  },
  en: {
    operator: 'the provider named in the imprint',
    email: 'the email address in the imprint',
    contact: 'the email address in the imprint',
  },
}

/**
 * The legal text with the operator in place of its tokens. The texts name no
 * operator fact. They carry {operator} (name, address and country on one
 * line), {email}, {contact} (the data protection contact, else the email) and
 * {address}, which stands alone in a `lines` block and becomes one line per
 * part of the address. Without an operator they read as FALLBACK.
 */
export function fillOperator<T>(text: T, op: Operator | null, locale: 'de' | 'en'): T {
  const words = FALLBACK[locale]
  const tokens: Record<string, string> =
    op === null
      ? words
      : {
          operator: addressLines(op).join(', '),
          email: op.email,
          contact: op.dataProtection ?? op.email,
        }
  const fill = (s: string): string =>
    s.replace(/\{(operator|email|contact)\}/g, (_, key: string) => tokens[key] ?? '')
  const walk = (value: unknown): unknown => {
    if (typeof value === 'string') {
      return fill(value)
    }
    if (Array.isArray(value)) {
      return value.map(walk)
    }
    if (typeof value === 'object' && value !== null) {
      const entries = Object.entries(value as Record<string, unknown>)
      const isLines = entries.some(([k, v]) => k === 'type' && v === 'lines')
      return Object.fromEntries(
        entries.map(([k, v]) => {
          if (isLines && k === 'lines' && Array.isArray(v)) {
            const lines = (v as string[]).flatMap((line) =>
              line === '{address}'
                ? op === null
                  ? [words.operator]
                  : addressLines(op)
                : [fill(line)],
            )
            return [k, lines]
          }
          return [k, walk(v)]
        }),
      )
    }
    return value
  }
  return walk(text) as T
}
