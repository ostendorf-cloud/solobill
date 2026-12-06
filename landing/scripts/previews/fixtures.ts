// The invented data behind the interface previews (issue #157). Every name,
// address, number and amount here is made up. Customer names are fictitious
// companies, e-mail addresses use the reserved example.test domain. The shapes
// are the answers of the API routes the views call (docs/api.md), and the
// script serves them in place of the API, so the app renders unchanged.

interface Line {
  description: string
  quantity_thousandths: number
  unit: string
  unit_price_cents: number
  vat_rate_permyriad: number
}

const TENANT_ID = '00000000-0000-4000-8000-000000000001'

export const me = {
  email: 'erika.beispiel@example.test',
  name: 'Erika Beispiel',
  role: 'owner',
  tenant_id: TENANT_ID,
  csrf_token: 'preview-token',
}

export const status = {
  object_store: {
    reachable: true,
    versioning: true,
    object_lock: true,
    require_versioning: true,
    file_routes_available: true,
    gobd_protection_active: true,
    checked_at: '2026-11-20T08:00:00Z',
  },
}

function customer(n: number, name: string, city: string, postal: string, language: string) {
  return {
    id: `c0000000-0000-4000-8000-00000000000${n}`,
    name,
    number: `K-${String(n).padStart(3, '0')}`,
    email: `kontakt${n}@example.test`,
    vat_id: null,
    street: `Musterweg ${n * 3}`,
    address_line2: null,
    postal_code: postal,
    city,
    country_code: 'DE',
    document_language: language,
  }
}

export const customers = [
  customer(1, 'Nordlicht Medien GmbH', 'Hamburg', '20095', 'de'),
  customer(2, 'Atelier Beispielwerk', 'Leipzig', '04109', 'de'),
  customer(3, 'Demo Kontor GbR', 'Köln', '50667', 'de'),
  customer(4, 'Fiktiv Verlag UG', 'Freiburg', '79098', 'de'),
  customer(5, 'Sample Harbour Ltd', 'Dublin', 'D02', 'en'),
]

/** Integer money, rounded half up like the server's own calculation. */
function vatOf(netCents: number, permyriad: number): number {
  return Math.floor((netCents * permyriad + 5000) / 10000)
}

function lineNet(l: Line): number {
  return Math.round((l.quantity_thousandths * l.unit_price_cents) / 1000)
}

function totalsOf(lines: Line[]) {
  const net = lines.reduce((sum, l) => sum + lineNet(l), 0)
  const buckets = new Map<number, number>()
  for (const l of lines) {
    buckets.set(l.vat_rate_permyriad, (buckets.get(l.vat_rate_permyriad) ?? 0) + lineNet(l))
  }
  const vat = [...buckets].map(([rate, n]) => ({
    rate_permyriad: rate,
    net_cents: n,
    vat_cents: vatOf(n, rate),
  }))
  const vatTotal = vat.reduce((sum, b) => sum + b.vat_cents, 0)
  return {
    net_total_cents: net,
    document_discount_cents: 0,
    net_after_document_discount_cents: net,
    vat,
    vat_total_cents: vatTotal,
    grand_total_cents: net + vatTotal,
  }
}

function document(
  n: number,
  type: 'invoice' | 'offer',
  state: 'draft' | 'issued',
  customerNo: number,
  issuedAt: string | null,
  lines: Line[],
  paymentTerms: string | null = null,
) {
  const year = 2026
  const prefix = type === 'invoice' ? 'RE' : 'AN'
  return {
    id: `6f1f3b0e-52d1-4c53-9a4d-0d4c7a1a${String(n).padStart(4, '0')}`,
    type,
    state,
    customer_id: customers[customerNo - 1]?.id ?? '',
    corrects_document_id: null,
    source_offer_id: null,
    vat_regime: 'standard',
    language: 'de',
    service_date: issuedAt ? issuedAt.slice(0, 10) : null,
    service_date_to: null,
    due_date: type === 'invoice' && issuedAt ? '2026-12-04' : null,
    valid_until: type === 'offer' && issuedAt ? '2026-12-31' : null,
    discount_percent_permyriad: null,
    discount_amount_cents: null,
    payment_terms: paymentTerms,
    notes: null,
    customer_reference: null,
    number: state === 'issued' ? `${prefix}-${year}-${String(n).padStart(4, '0')}` : null,
    correction_seq: null,
    correction_base_seq: null,
    original_number: null,
    imported: false,
    chain_status: type === 'invoice' && state === 'issued' ? 'effective' : null,
    issued_at: issuedAt,
    lines: lines.map((l, i) => ({
      position: i + 1,
      catalogue_item_id: null,
      line_discount_percent_permyriad: null,
      line_discount_amount_cents: null,
      ...l,
    })),
    totals: totalsOf(lines),
  }
}

const work = (
  description: string,
  quantity: number,
  unit: string,
  price: number,
  vat = 1900,
): Line => ({
  description,
  quantity_thousandths: quantity * 1000,
  unit,
  unit_price_cents: price,
  vat_rate_permyriad: vat,
})

export const documents = [
  document(
    7,
    'invoice',
    'issued',
    1,
    '2026-11-04T09:12:00Z',
    [
      work('Beratung Prozessanalyse', 12.5, 'hour', 9500),
      work('Konzeptpapier', 1, 'piece', 45000),
      work('Pauschale Fahrtkosten', 1, 'piece', 8000),
    ],
    'Zahlbar innerhalb von 14 Tagen ohne Abzug.',
  ),
  document(6, 'invoice', 'issued', 2, '2026-10-28T14:40:00Z', [
    work('Workshop Markenauftritt', 2, 'day', 76000),
  ]),
  document(5, 'invoice', 'issued', 3, '2026-10-12T10:05:00Z', [
    work('Betreuung Website, Oktober', 8, 'hour', 8500),
  ]),
  document(4, 'invoice', 'issued', 4, '2026-09-30T16:22:00Z', [
    work('Lektorat Sachbuch', 30, 'hour', 6000),
  ]),
  document(3, 'offer', 'issued', 5, '2026-11-10T08:30:00Z', [
    work('Discovery phase', 3, 'day', 72000),
  ]),
  document(0, 'invoice', 'draft', 2, null, [work('Beratung Prozessanalyse', 4, 'hour', 9500)]),
]

/** The document the detail preview shows: the first one. */
export const detailDocument = documents[0]

export function documentById(id: string) {
  return documents.find((d) => d.id === id)
}

export function customerById(id: string) {
  return customers.find((c) => c.id === id)
}

/** The list answer carries no lines. */
export function listAnswer() {
  return {
    documents: documents.map((d) => ({ ...d, lines: undefined })),
  }
}

export function paymentsOf(id: string) {
  const doc = documentById(id)
  const paid = id === detailDocument?.id ? 100000 : 0
  return {
    payments:
      paid === 0
        ? []
        : [
            {
              id: 'a0000000-0000-4000-8000-000000000001',
              document_id: id,
              received_on: '2026-11-12',
              amount_cents: paid,
              method: 'bank_transfer',
              note: 'Teilzahlung',
              reverses_payment_id: null,
              imported: false,
              created_at: '2026-11-12T10:00:00Z',
            },
          ],
    paid_cents: paid,
    effective_document_id: id,
    open_cents: (doc?.totals?.grand_total_cents ?? 0) - paid,
  }
}

function euerLine(
  zeile: number,
  kennzahl: string,
  labelDe: string,
  labelEn: string,
  amount: number,
  sources: { kind: 'payment' | 'expense'; id: string; date: string; amount_cents: number }[],
  operator = '',
) {
  return {
    key: `euer.z${zeile}`,
    zeile,
    kennzahl,
    operator,
    verified: true,
    label_de: labelDe,
    label_en: labelEn,
    amount_cents: amount,
    sources,
  }
}

export const euerReport = {
  year: 2026,
  mapping: { tax_year: 2026, status: 'verified', source: 'invented preview data' },
  vat_regimes: [{ valid_from: '2026-01-01', regime: 'standard' }],
  lines: [
    euerLine(
      15,
      '112',
      'Umsatzsteuerpflichtige Betriebseinnahmen',
      'Taxable business income',
      1842000,
      [
        {
          kind: 'payment',
          id: 'a0000000-0000-4000-8000-000000000001',
          date: '2026-11-12',
          amount_cents: 1000000,
        },
        {
          kind: 'payment',
          id: 'a0000000-0000-4000-8000-000000000002',
          date: '2026-10-30',
          amount_cents: 842000,
        },
      ],
    ),
    euerLine(16, '103', 'Vereinnahmte Umsatzsteuer', 'Output VAT received', 349980, [
      {
        kind: 'payment',
        id: 'a0000000-0000-4000-8000-000000000003',
        date: '2026-10-14',
        amount_cents: 349980,
      },
    ]),
    euerLine(
      27,
      '100',
      'Waren, Rohstoffe und Hilfsstoffe',
      'Goods, raw materials and supplies',
      48600,
      [
        {
          kind: 'expense',
          id: 'b0000000-0000-4000-8000-000000000001',
          date: '2026-09-03',
          amount_cents: 48600,
        },
      ],
      '-',
    ),
    euerLine(
      30,
      '120',
      'Übrige Betriebsausgaben',
      'Other business expenses',
      212400,
      [
        {
          kind: 'expense',
          id: 'b0000000-0000-4000-8000-000000000002',
          date: '2026-08-21',
          amount_cents: 212400,
        },
      ],
      '-',
    ),
    euerLine(
      38,
      '135',
      'Beiträge, Gebühren und Versicherungen',
      'Fees, charges and insurance',
      96000,
      [
        {
          kind: 'expense',
          id: 'b0000000-0000-4000-8000-000000000003',
          date: '2026-07-01',
          amount_cents: 96000,
        },
      ],
      '-',
    ),
    euerLine(
      45,
      '281',
      'Gezahlte Vorsteuerbeträge',
      'Input VAT paid',
      60300,
      [
        {
          kind: 'expense',
          id: 'b0000000-0000-4000-8000-000000000004',
          date: '2026-06-18',
          amount_cents: 60300,
        },
      ],
      '-',
    ),
  ],
  boundary_entries: [
    {
      kind: 'payment',
      id: 'a0000000-0000-4000-8000-000000000004',
      date: '2026-01-03',
      amount_cents: 59500,
      assigned_tax_year: null,
    },
  ],
  warnings: [],
  disclaimer: 'Not tax advice.',
}

export const euerAssignments = { assignments: [] }
