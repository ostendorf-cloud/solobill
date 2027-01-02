// SPDX-License-Identifier: Elastic-2.0

// A small stand-in for the solobill API, for the browser tests. It answers the calls of the web app
// and keeps the changes in memory. It is not a server.
// `POST /__mock/reset` empties the data, `POST /__mock/seed` puts one business with a customer and
// a draft in, `POST /__mock/role?role=` sets the role in it, `POST /__mock/older-close` closes 2024 without an asset schedule, `POST /__mock/outsider` makes a person
// who may not create a business, `POST /__mock/tax-number` gives the business one. `POST /__mock/example` fills it with the made up data that the
// screenshots of the landing page show (screenshot.ts). `POST /__mock/bank` switches the bank connection
// on, and with `?consent=ending`, `ended` or `failed` it adds a connection in that state. `POST /__mock/push`
// gives the server a key for notifications. `POST /__mock/demo?today=` fills a business with invented data
// for every page, counted back from that day: preview.ts and the tests of the overview use it.
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http'
import type { Schemas } from '../../../packages/api-client/src/index.ts'
import { draftDocument, sampleDocument, softwareReceipt } from './document.ts'
import { accounts, hasSession, lacksToken, resetAccount, setAccount } from './mock-accounts.ts'

type Business = Schemas['Business']
type Customer = Schemas['Customer']
type Invoice = Schemas['Invoice']
type Quote = Schemas['Quote']
type Discount = Schemas['Discount']

const port = Number(process.env.E2E_API_PORT)
const appOrigin = `http://127.0.0.1:${process.env.E2E_APP_PORT}`

/** The day the mock counts from: the one of the demo data, or the real one. */
const today = () =>
  state.today ?? new Intl.DateTimeFormat('sv-SE', { timeZone: 'Europe/Berlin' }).format(new Date())
const addDays = (day: string, days: number) =>
  new Date(Date.parse(day + 'T00:00:00Z') + days * 86_400_000).toISOString().slice(0, 10)
const daysUntil = (day: string) => (Date.parse(day) - Date.parse(today())) / 86_400_000

let counter = 0
const id = () => `0199f3a2-7c10-7b3e-9d52-${String(++counter).padStart(12, '0')}`
const me: Schemas['Me'] = {
  id: id(),
  email: 'erika@example.com',
  name: 'Erika Muster',
  can_create_businesses: true,
  deletion_needs_confirmed_email: false,
}

interface State {
  today?: string
  /** When a draft was edited last. The others say a fixed time. */
  edited: Record<string, string>
  mails: Record<string, Schemas['MailAttempt'][]>
  terms: Schemas['PaymentTerm'][]
  me: Schemas['Me']
  businesses: Business[]
  customers: Customer[]
  invoices: Invoice[]
  quotes: Quote[]
  secondPeriod?: Schemas['VatRegimePeriod']
  /** Drafts that only their address leads to, so that the lists stay short. */
  unlisted: string[]
  periods: Schemas['VatRegimePeriod'][]
  invitations: Schemas['Invitation'][]
  series: Schemas['NumberSeries'][]
  accounts: Schemas['MoneyAccount'][]
  bookings: Schemas['Booking'][]
  writeOffs: Schemas['WriteOff'][]
  receipts: Schemas['Receipt'][]
  assets: Schemas['AssetDetail'][]
  store: Schemas['FileStore']['state']
  /** The bank connection. A sync that is queued is done at the next read of the connections. */
  bank: {
    enabled: boolean
    application?: Schemas['BankApplication']
    connections: Schemas['BankConnection'][]
  }
  imports: Schemas['BankImport'][]
  transactions: Schemas['BankTransaction'][]
  /** The bank transaction of each matched booking. */
  matches: Record<string, string>
  manual: Schemas['ManualAmount'][]
  closings: Schemas['TaxYearClosing'][]
  dataImports: Schemas['DataImport'][]
  /** What a person entered of the filed statement of 2025. */
  filed: Schemas['FiledFiguresInput']['amounts']
  /** The year the one payment around the turn of 2025 counts in, once a person has chosen. */
  assigned?: number
  pushKey: string | null
  /** The person of every record deleted the account. */
  personDeleted: boolean
  devices: string[]
}
const empty = (): State => ({
  edited: {},
  mails: {},
  terms: [
    {
      id: '0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e',
      kind: 'days',
      days: 14,
      name: '14 Tage',
      text_de: 'Zahlbar bis {due_date}.',
      text_en: 'Pay by {due_date}.',
      is_default: true,
    },
    {
      id: '0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5f',
      kind: 'paid',
      name: 'Bar',
      text_de: 'Bereits bar erhalten.',
      text_en: 'Already received in cash.',
      is_default: false,
    },
  ],
  bank: { enabled: false, connections: [] },
  me: { ...me },
  businesses: [],
  customers: [],
  invoices: [],
  quotes: [],
  unlisted: [],
  periods: [],
  invitations: [],
  series: [],
  accounts: [],
  bookings: [],
  writeOffs: [],
  receipts: [],
  assets: [],
  store: 'ready',
  imports: [],
  transactions: [],
  matches: {},
  manual: [],
  closings: [],
  pushKey: null,
  personDeleted: false,
  devices: [],
  dataImports: [],
  filed: [],
})
let state: State = empty()

function business(input: Schemas['BusinessCreate']): Business {
  const { vat_regime_period: period, ...fields } = input
  if (period) {
    state.periods.push({
      id: id(),
      ...period,
      superseded: false,
      note: '',
      created_at: new Date().toISOString(),
    })
  }
  const blank = {
    street: '',
    line2: '',
    postal_code: '',
    city: '',
    country_code: '',
    tax_number: '',
    vat_id: '',
    kleinunternehmer_id: '',
    bank_name: '',
    iban: '',
    bic: '',
    email: '',
    phone: '',
    website: '',
    footer_text: '',
    contact_name: '',
    default_language: 'de-DE' as const,
    invoice_number_format: 'RE-{year}{seq:4}',
    quote_number_format: 'AN-{year}{seq:4}',
  }
  const quotes = fields.quote_number_format ?? blank.quote_number_format
  return {
    ...blank,
    ...fields,
    quote_number_format: quotes,
    id: id(),
    role: 'owner',
    current_vat_regime: period?.regime ?? '',
    logo_sha256: '',
  }
}

/** What the mock says an invoice can be issued as, from a few of the fields the server checks. */
function formats(company: Business, buyerReference: string): Schemas['EInvoiceFormats'] {
  const zugferd = company.tax_number || company.vat_id ? [] : ['seller.tax_number']
  const xrechnung = [
    ...zugferd,
    ...(company.phone ? [] : ['seller.phone']),
    ...(buyerReference ? [] : ['buyer_reference']),
  ]
  return {
    zugferd: { available: zugferd.length === 0, missing: zugferd },
    xrechnung: { available: xrechnung.length === 0, missing: xrechnung },
  }
}

const discounted = (amount: number, discount?: Discount) =>
  discount?.percent_permyriad
    ? Math.round((amount * discount.percent_permyriad) / 10_000)
    : (discount?.amount_cents ?? 0)

/** The lines and totals of a document. A document discount is spread evenly enough for a test. */
function amounts(input: { lines: Schemas['LineInput'][]; discount?: Discount }) {
  const lines = input.lines.map((line, index) => {
    const full = Math.round((line.quantity_thousandths * line.unit_price_cents) / 1000)
    return { ...line, position: index + 1, net_cents: full - discounted(full, line.discount) }
  })
  const net = lines.reduce((sum, line) => sum + line.net_cents, 0)
  const off = discounted(net, input.discount)
  const rates = [...new Set(lines.map((line) => line.vat_rate_permyriad).filter(Boolean))]
  const vat = rates.map((rate) => {
    const own = lines.filter((line) => line.vat_rate_permyriad === rate).reduce((s, l) => s + l.net_cents, 0)
    const base = own - Math.round((off * own) / net)
    return { rate_permyriad: rate, net_cents: base, vat_cents: Math.round((base * rate) / 10_000) }
  })
  const vatSum = vat.reduce((sum, entry) => sum + entry.vat_cents, 0)
  const totals = {
    net_cents: net,
    discount_cents: off,
    net_after_discount_cents: net - off,
    vat,
    vat_cents: vatSum,
    gross_cents: net - off + vatSum,
  }
  return { lines, totals }
}

function invoice(input: Schemas['InvoiceInput'], company: Business, previous?: Invoice): Invoice {
  const term = state.terms.find((t) => t.id === input.payment_term_id)
  const customer = state.customers.find((item) => item.id === input.customer_id)!
  const regime = previous?.save_vat_regime ?? (company.current_vat_regime || 'standard')
  return {
    payment_days: term?.days,
    payment_template: input.language === 'en-US' ? term?.text_en : term?.text_de,
    payment_terms: '',
    notes: '',
    customer_reference: '',
    tax_case: 'domestic',
    tax_exemption_reason: '',
    buyer_reference: '',
    language: customer.language,
    ...(previous?.corrects ? { corrects: previous.corrects } : {}),
    ...(previous?.source_quote ? { source_quote: previous.source_quote } : {}),
    ...input,
    ...amounts(input),
    id: previous?.id ?? id(),
    type: previous?.type ?? 'invoice',
    cancellation: previous?.cancellation ?? false,
    imported: false,
    state: 'draft',
    revision: (previous?.revision ?? 0) + 1,
    vat_regime: regime,
    save_vat_regime: regime,
    number: '',
    customer_name: customer.name,
    e_invoice: formats(company, input.buyer_reference ?? ''),
  }
}

function quote(input: Schemas['QuoteInput'], company: Business, previous?: Quote): Quote {
  const customer = state.customers.find((item) => item.id === input.customer_id)!
  const regime = company.current_vat_regime || 'standard'
  return {
    notes: '',
    customer_reference: '',
    tax_case: 'domestic',
    tax_exemption_reason: '',
    language: customer.language,
    ...input,
    ...amounts(input),
    id: previous?.id ?? id(),
    state: 'draft',
    revision: (previous?.revision ?? 0) + 1,
    vat_regime: regime,
    save_vat_regime: regime,
    number: '',
    customer_name: customer.name,
    invoices: [],
  }
}

/** The draft of a correction or a cancellation of an issued document. */
function follow(source: Invoice, cancellation: boolean): Invoice {
  const original = source.corrects?.id ?? source.id
  const first = state.invoices.find((item) => item.id === original)!
  return {
    ...source,
    id: id(),
    type: 'correction',
    cancellation,
    state: 'draft',
    revision: 1,
    number: '',
    issue_date: undefined,
    superseded_by: undefined,
    source_quote: undefined,
    corrects: { id: first.id, number: first.number, issue_date: first.issue_date },
    save_vat_regime: source.vat_regime,
    ...(cancellation ? { discount: undefined, ...amounts({ lines: [] }) } : {}),
  }
}

/** Gives a draft its number and marks what it replaces. */
function issue(current: Invoice) {
  const original = current.corrects
  if (!original) {
    state.series = [{ year: 2026, last_number: 1, issued_count: 1, next_number: 'RE-20260002' }]
    return Object.assign(current, { state: 'issued', number: 'RE-20260001', issue_date: '2026-03-04' })
  }
  const chain = state.invoices.filter(
    (item) => item.state === 'issued' && (item.id === original.id || item.corrects?.id === original.id),
  )
  Object.assign(current, {
    state: 'issued',
    number: `${original.number}-${chain.length}`,
    issue_date: '2026-03-04',
  })
  for (const item of chain) item.superseded_by = { id: current.id, number: current.number }
  return current
}

/** What is paid and open of an issued invoice. The mock knows no corrections of a paid one. */
function settled<T extends Invoice | Quote>(item: T) {
  if (!('type' in item) || item.state !== 'issued') return item
  const sum = (amounts: number[]) => amounts.reduce((total, amount) => total + amount, 0)
  const paid = sum(state.bookings.filter((b) => b.document_id === item.id).map((b) => b.gross_cents))
  const written = sum(state.writeOffs.filter((w) => w.document_id === item.id).map((w) => w.amount_cents))
  const open = item.totals.gross_cents - paid - written
  const late = !!item.due_date && daysUntil(item.due_date) < 0
  let status: NonNullable<Schemas['Settlement']['status']> = late ? 'overdue' : 'open'
  if (open < 0) status = 'refund_due'
  else if (open === 0) status = written ? 'written_off' : 'paid'
  else if (!late && (paid || written)) status = 'partly_paid'
  const settlement: Schemas['Settlement'] = {
    status,
    paid_cents: paid,
    written_off_cents: written,
    open_cents: open,
  }
  return { ...item, settlement }
}

function booking(input: Partial<Schemas['Booking']> & { bank_transaction_id?: string }): Schemas['Booking'] {
  const { bank_transaction_id: transaction, ...fields } = input
  const created: Schemas['Booking'] = {
    id: id(),
    kind: 'payment',
    money_account_id: '',
    payment_date: '2026-03-04',
    gross_cents: 0,
    description: '',
    lines: [],
    reversed: false,
    created_at: new Date().toISOString(),
    ...fields,
  }
  state.bookings.unshift(created)
  if (transaction) state.matches[created.id] = transaction
  return created
}

function summaries(items: (Invoice | Quote)[]) {
  const listed = items.filter((item) => !state.unlisted.includes(item.id))
  return listed.map(settled).map((item) => ({
    ...item,
    ...('superseded_by' in item ? { superseded: !!item.superseded_by } : { superseded: false }),
    gross_cents: item.totals.gross_cents,
    created_at: '2026-03-04T09:15:00Z',
    subject: item.subject ?? '',
    updated_at: state.edited[item.id] ?? '2026-03-04T09:15:00Z',
  }))
}

function layoutSeed() {
  const ids = seed(true)
  const account = id()
  state.accounts.push({ id: account, name: 'Studio', type: 'bank', archived: false })
  importFile(account, 'demo.xml')
  const transaction = state.transactions[0]!
  transaction.purpose = 'Studio'.repeat(24)
  const offer = quote(
    {
      customer_id: ids.customer,
      lines: [
        {
          description: 'Consulting',
          quantity_thousandths: 1000,
          unit: 'hour',
          unit_price_cents: 9000,
          vat_rate_permyriad: 1900,
        },
      ],
    },
    state.businesses[0]!,
  )
  state.quotes.push(offer)
  const asset = entry({
    name: 'Laptop',
    asset_group: 'office_equipment',
    method: 'linear',
    useful_life_months: 36,
    acquired_on: '2025-01-01',
    opening: { cost_cents: 150000, opening_year: 2026, opening_value_cents: 100000 },
  })
  state.assets.push(asset)
  const expense = booking({
    kind: 'expense',
    money_account_id: account,
    description: 'Studio',
    gross_cents: 9000,
  })
  booking({ kind: 'other_income', money_account_id: account, description: 'Workshop', gross_cents: 12000 })
  state.pushKey = 'AQIDBA'
  return { ...ids, transaction: transaction.id, quote: offer.id, asset: asset.asset.id, booking: expense.id }
}

function seed(demo: boolean) {
  if (demo) state.me = { ...state.me, name: 'Demo', email: 'demo@example.com' }
  const company = business({
    legal_name: demo ? 'Example Studio' : 'Erika Muster IT',
    vat_regime_period: { regime: 'standard', valid_from: '2026-01-01' },
  })
  state.businesses.push(company)
  state.customers.push({
    id: id(),
    archived: false,
    name: 'Beispiel GmbH',
    name_line2: '',
    street: 'Ring 2',
    postal_code: '20095',
    city: 'Hamburg',
    country_code: 'DE',
    email: '',
    vat_id: '',
    buyer_reference: '',
    language: 'de-DE',
  })
  state.invoices.push(
    invoice(
      {
        customer_id: state.customers[0]!.id,
        lines: [
          {
            description: 'Consulting',
            quantity_thousandths: 2500,
            unit: 'hour',
            unit_price_cents: 9000,
            vat_rate_permyriad: 1900,
          },
        ],
      },
      company,
    ),
  )
  return { business: company.id, customer: state.customers[0]!.id, invoice: state.invoices[0]!.id }
}

/** One business with a few customers and six invoices. Every name is made up. */
function example() {
  state = empty()
  const company = business({
    legal_name: 'Erika Muster IT',
    vat_regime_period: { regime: 'standard', valid_from: '2026-01-01' },
  })
  state.businesses.push(company)
  const customers = [
    'Beispiel GmbH',
    'Muster & Partner',
    'Testbäckerei Mustermann',
    'Beispielverein e. V.',
  ].map((name): Customer => ({
    id: id(),
    archived: false,
    name,
    name_line2: '',
    street: 'Ring 2',
    postal_code: '20095',
    city: 'Hamburg',
    country_code: 'DE',
    email: '',
    vat_id: '',
    buyer_reference: '',
    language: 'de-DE',
  }))
  state.customers.push(...customers)
  // The newest first, as the API lists them: customer, hours, price of an hour, number, issue date.
  const invoices: [number, number, number, string, string][] = [
    [2, 6, 7500, '', ''],
    [0, 12, 9000, '', ''],
    [3, 3, 8000, 'RE-20260004', '2026-12-18'],
    [1, 21.5, 9500, 'RE-20260003', '2026-11-30'],
    [0, 40, 9000, 'RE-20260002', '2026-11-02'],
    [2, 2.5, 7500, 'RE-20260001', '2026-10-05'],
  ]
  for (const [customer, hours, price, number, issueDate] of invoices) {
    const draft = invoice(
      {
        customer_id: customers[customer]!.id,
        lines: [
          {
            description: 'Consulting',
            quantity_thousandths: hours * 1000,
            unit: 'hour',
            unit_price_cents: price,
            vat_rate_permyriad: 1900,
          },
        ],
      },
      company,
    )
    state.invoices.push(number ? { ...draft, state: 'issued', number, issue_date: issueDate } : draft)
  }
  return { business: company.id }
}

// The bank. An upload adds the same three transactions, whose amounts fit the example invoices.
function importFile(accountId: string, name: string): Schemas['BankImport'] {
  const created: Schemas['BankImport'] = {
    id: id(),
    money_account_id: accountId,
    source: 'camt053',
    file_name: name,
    account_identifier: 'DE89370400440532013000',
    added_count: 3,
    known_count: 0,
    skipped_count: 0,
    closing_balance_cents: 100000,
    closing_date: '2026-03-31',
    computed_balance_cents: 100000,
    difference_cents: 0,
    created_at: '2026-04-01T09:15:00Z',
  }
  state.imports.unshift(created)
  const rows: [string, number, string, string][] = [
    ['2026-03-10', 22313, 'Testbäckerei Mustermann', 'RE-20260001'],
    ['2026-03-12', 271618, 'Muster & Partner', 'RE-20260003 and RE-20260004'],
    ['2026-03-15', -5000, 'Max Mustermann', 'Pocket money'],
  ]
  for (const [date, amount, counterparty, purpose] of rows)
    state.transactions.push({
      id: id(),
      import_id: created.id,
      money_account_id: accountId,
      source: 'camt053',
      booking_date: date,
      value_date: date,
      amount_cents: amount,
      counterparty_name: counterparty,
      counterparty_identifier: '',
      purpose,
      bank_reference: '',
      bank_code: '',
      rest_cents: amount,
      mark: 'none',
      state: 'open',
    })
  return created
}

const inDays = (days: number) => new Date(Date.now() + days * 86_400_000).toISOString()

function connection(input: Schemas['BankConnectionInput']): Schemas['BankConnection'] {
  return {
    id: id(),
    bank_name: input.bank_name,
    country: input.country,
    psu_type: input.psu_type,
    state: 'pending',
    consent_expires_at: null,
    consent_by_member: true,
    last_synced_at: null,
    accounts: [],
    next_sync_at: null,
    next_scheduled_at: null,
  }
}

function consent(item: Schemas['BankConnection'], days: number) {
  item.state = 'active'
  item.consent_expires_at = inDays(days)
  item.accounts = [
    ['DE89370400440532013000', 'Current account', 'EUR'],
    ['CH9300762011623852957', 'Francs', 'CHF'],
  ].map(([iban, name, currency]) => ({
    id: id(),
    iban: iban!,
    name: name!,
    currency: currency!,
    money_account_id: null,
    synced_until: null,
  }))
}

// A sync adds the transactions of one file the first time, and nothing later.
function finishSyncs() {
  for (const item of state.bank.connections) {
    if (item.last_sync?.state !== 'queued') continue
    const account = item.accounts.find((entry) => entry.money_account_id)!
    let added = 0
    if (!account.synced_until) {
      const created = importFile(account.money_account_id!, item.bank_name)
      created.source = 'enable_banking'
      created.closing_balance_cents = created.closing_date = null
      created.computed_balance_cents = created.difference_cents = null
      for (const row of state.transactions) if (row.import_id === created.id) row.source = 'enable_banking'
      added = created.added_count
    }
    account.synced_until = '2026-03-31'
    item.last_synced_at = new Date().toISOString()
    item.last_sync = {
      ...item.last_sync,
      state: 'succeeded',
      added_count: added,
      finished_at: item.last_synced_at,
    }
  }
}

const sync = (state: Schemas['BankSync']['state'], error: string | null = null): Schemas['BankSync'] => ({
  state,
  error_code: error,
  added_count: 0,
  created_at: new Date().toISOString(),
  finished_at: null,
})

async function bankConnection(
  request: IncomingMessage,
  response: ServerResponse,
  [resource, itemId, action]: (string | undefined)[],
  url: URL,
) {
  const method = request.method
  const bank = state.bank
  if (resource === 'bank-application' && method === 'GET')
    return send(response, 200, {
      enabled: bank.enabled,
      redirect_url: `http://127.0.0.1:${port}/v1/bank-callback`,
      ...(bank.application && { application: bank.application }),
    })
  if (!bank.enabled) return problem(response, 409, 'bank_connection_off')
  if (state.businesses[0]!.role !== 'owner' && method !== 'GET' && action !== 'sync')
    return problem(response, 403, 'forbidden')
  if (resource === 'bank-application') {
    if (method === 'DELETE') {
      delete bank.application
      return send(response, 204)
    }
    const input = (await read(request)) as Schemas['BankApplicationInput']
    bank.application = { application_id: input.application_id, created_at: new Date().toISOString() }
    return send(response, 201, bank.application)
  }
  if (resource === 'banks')
    return send(
      response,
      200,
      page(
        ['Muster Bank', 'Test Sparkasse'].map((name, index) => ({
          name,
          country: url.searchParams.get('country'),
          psu_types: index === 0 ? ['business', 'personal'] : ['personal'],
        })),
      ),
    )
  if (!itemId) {
    if (method === 'GET') {
      const answer = structuredClone(bank.connections)
      // The answer still says that the sync waits. The next one says that it is done.
      finishSyncs()
      return send(response, 200, page(answer))
    }
    const created = connection((await read(request)) as Schemas['BankConnectionInput'])
    bank.connections.push(created)
    return send(response, 201, created)
  }
  const item = bank.connections.find((entry) => entry.id === itemId)
  if (!item) return problem(response, 404, 'not_found')
  if (method === 'DELETE') {
    bank.connections = bank.connections.filter((entry) => entry !== item)
    return send(response, 204)
  }
  if (action === 'authorize') {
    const { locale } = (await read(request)) as Schemas['BankAuthorizeInput']
    const business = state.businesses[0]!.id
    return send(response, 200, {
      url: `http://127.0.0.1:${port}/__mock/bank-consent?business=${business}&connection=${item.id}&locale=${locale}`,
    })
  }
  if (action === 'accounts') {
    const input = (await read(request)) as Schemas['BankAccountsInput']
    for (const assignment of input.accounts)
      item.accounts.find((entry) => entry.id === assignment.id)!.money_account_id =
        assignment.money_account_id
    if (item.accounts.some((entry) => entry.money_account_id)) item.last_sync = sync('queued')
    return send(response, 200, item)
  }
  item.last_sync = sync('queued')
  return send(response, 202, item)
}

function matched(transactionId: string) {
  return state.bookings.filter((item) => state.matches[item.id] === transactionId)
}

function bankView(item: Schemas['BankTransaction']): Schemas['BankTransaction'] {
  const booked = matched(item.id).filter((entry) => !entry.reversed)
  const rest = item.amount_cents - booked.reduce((sum, entry) => sum + entry.gross_cents, 0)
  return { ...item, rest_cents: rest, state: rest === 0 || item.mark !== 'none' ? 'settled' : 'open' }
}

function suggestions(item: Schemas['BankTransaction']): Schemas['BankSuggestion'][] {
  if (item.state !== 'open') return []
  const invoices = summaries(state.invoices).flatMap((entry): Schemas['BankSuggestion'][] => {
    const open = 'settlement' in entry ? (entry.settlement?.open_cents ?? 0) : 0
    if (item.rest_cents <= 0 || open <= 0 || !item.purpose.includes(entry.number)) return []
    const invoice = {
      id: entry.id,
      number: entry.number,
      customer_name: item.counterparty_name,
      open_cents: open,
    }
    return [{ kind: 'invoice', reasons: ['number'], amount_cents: Math.min(open, item.rest_cents), invoice }]
  })
  const bookings = state.bookings
    .filter((entry) => !state.matches[entry.id] && !entry.reversed && entry.gross_cents === item.rest_cents)
    .map((entry): Schemas['BankSuggestion'] => ({
      kind: 'booking',
      reasons: ['amount'],
      amount_cents: entry.gross_cents,
      booking: entry,
    }))
  return [...invoices, ...bookings]
}

/** The first open transaction that suggests each invoice. */
function payments() {
  const found: Record<string, { transaction: Schemas['BankTransaction'] }> = {}
  for (const transaction of state.transactions.map(bankView)) {
    const first = suggestions(transaction)[0]?.invoice
    if (first) found[first.id] ??= { transaction }
  }
  return found
}

function invoiceSummaries() {
  const found = payments()
  return summaries(state.invoices).map((item) => ({
    ...item,
    ...(found[item.id] ? { suggested_transaction_id: found[item.id]!.transaction.id } : {}),
  }))
}

/** The overview, from the same rows as the pages it leads to. */
function overview(): Schemas['Overview'] {
  const year = Number(today().slice(0, 4))
  const invoices = state.invoices.filter((item) => item.state === 'issued' && !item.superseded_by)
  const open = invoices.map((item) => ({ item, cents: settled(item).settlement!.open_cents }))
  const due = open.filter(({ cents }) => cents > 0)
  const late = ({ item }: { item: Invoice }) => (item.due_date ? Math.max(0, -daysUntil(item.due_date)) : 0)
  const overdue = due.filter((entry) => late(entry) > 0).sort((a, b) => late(b) - late(a))
  const balance = (items: typeof due) => ({
    count: items.length,
    open_cents: items.reduce((sum, entry) => sum + entry.cents, 0),
  })
  const reference = ({ item, cents }: (typeof due)[number]) => ({
    id: item.id,
    number: item.number,
    customer_name: item.customer_name,
    open_cents: cents,
    ...(item.due_date ? { due_date: item.due_date } : {}),
    overdue_days: late({ item }),
  })
  const transactions = state.transactions.map(bankView).filter((item) => item.state === 'open')
  const found = payments()
  const matches: Schemas['OverviewTask'][] = []
  const expenses: Schemas['OverviewTask'][] = []
  for (const transaction of transactions) {
    const [first] = suggestions(transaction)
    const entry = first?.invoice && due.find(({ item }) => item.id === first.invoice!.id)
    if (entry) matches.push({ kind: 'match_payment', transaction, invoice: reference(entry) })
    else if (!first && transaction.rest_cents < 0) expenses.push({ kind: 'record_expense', transaction })
  }
  const drafts = state.invoices.filter((item) => item.state === 'draft' && !state.unlisted.includes(item.id))
  const names = [...new Set(drafts.map((item) => item.customer_name))]
  const items: Schemas['OverviewTask'][] = [
    ...matches,
    ...expenses,
    ...overdue
      .filter(({ item }) => !found[item.id])
      .map((entry) => ({ kind: 'overdue_invoice' as const, invoice: reference(entry) })),
    ...(drafts.length
      ? [
          {
            kind: 'drafts' as const,
            drafts: {
              count: drafts.length,
              customer_count: names.length,
              customer_names: names.slice(0, 3),
            },
          },
        ]
      : []),
  ]
  const quarters = [1, 2, 3, 4].map((quarter) => {
    const own = state.bookings.filter(
      (item) =>
        Number(item.payment_date.slice(0, 4)) === year &&
        Math.ceil(Number(item.payment_date.slice(5, 7)) / 3) === quarter,
    )
    const sum = (expense: boolean) =>
      own
        .filter((item) => (item.kind === 'expense') === expense)
        .reduce((total, item) => total + item.gross_cents, 0)
    return { quarter, income_cents: sum(false), expense_cents: 0 - sum(true) }
  })
  const closing = state.closings.find((item) => item.figures.year === year - 1 && !item.reopening)
  return {
    today: today(),
    open: balance(due),
    overdue: balance(overdue),
    oldest_overdue_days: overdue[0] ? late(overdue[0]) : 0,
    year,
    income_cents: quarters.reduce((sum, item) => sum + item.income_cents, 0),
    expense_cents: quarters.reduce((sum, item) => sum + item.expense_cents, 0),
    quarters,
    previous_year: {
      year: year - 1,
      closed: !!closing,
      ...(closing ? { closed_at: closing.closed_at } : {}),
    },
    open_bank_transaction_count: transactions.length,
    task_count: items.length,
    items,
    next_cursor: '',
  }
}

/**
 * A business with something on every page, counted back from `day`. Every name is made up. Seeding
 * again gives the same data and the same addresses.
 */
function demo(day: string) {
  // The color of a customer comes from the ID. From here on the four have different ones.
  counter = 4076
  state = { ...empty(), today: day }
  const company = business({
    legal_name: 'Erika Muster IT',
    tax_number: '12/345/67890',
    email: 'erika@example.com',
    vat_regime_period: { regime: 'standard', valid_from: '2024-01-01' },
  })
  const second = business({
    legal_name: 'Muster Fotografie',
    vat_regime_period: { regime: 'kleinunternehmer', valid_from: '2024-01-01' },
  })
  state.businesses.push(company, second)
  const secondPeriod = state.periods.pop()!
  state.secondPeriod = secondPeriod
  const [bakery, limited, club, partner] = [
    ['Testbäckerei Mustermann', 'Berlin'],
    ['Beispiel GmbH', 'Hamburg'],
    ['Beispielverein e. V.', 'Köln'],
    ['Muster & Partner', 'München'],
  ].map(([name, city]): Customer => {
    const customer: Customer = {
      id: id(),
      archived: false,
      name: name!,
      name_line2: '',
      street: 'Ring 2',
      postal_code: '20095',
      city: city!,
      country_code: 'DE',
      email: 'kunde@example.com',
      vat_id: '',
      buyer_reference: '',
      language: 'de-DE',
    }
    state.customers.push(customer)
    return customer
  })
  const account = id()
  state.accounts.push({ id: account, name: 'Geschäftskonto', type: 'bank', archived: false })
  type Line = [string, number, Schemas['LineInput']['unit'], number]
  const input = (customer: Customer, subject: string, lines: Line[]) => ({
    customer_id: customer.id,
    subject,
    lines: lines.map(([description, amount, unit, price]) => ({
      description,
      quantity_thousandths: amount * 1000,
      unit,
      unit_price_cents: price,
      vat_rate_permyriad: 1900,
    })),
  })
  const offer = Object.assign(
    quote(
      input(partner!, 'Beratung', [
        ['Beratung vor Ort', 12, 'hour', 11000],
        ['Konzept', 1, 'flat_rate', 72250],
      ]),
      company,
    ),
    {
      state: 'issued',
      number: `AN-${day.slice(0, 4)}0006`,
      issue_date: addDays(day, -70),
      valid_until: addDays(day, -40),
    },
  )
  state.quotes.push(offer)
  const edited = (item: Invoice, days: number) => (state.edited[item.id] = `${addDays(day, -days)}T10:30:00Z`)
  const draft = (
    customer: Customer,
    subject: string,
    lines: Line[],
    days: number,
    more: Partial<Schemas['InvoiceInput']> = {},
  ) => {
    const item = invoice({ ...input(customer, subject, lines), ...more }, company)
    state.invoices.push(item)
    edited(item, days)
    return item
  }
  draft(bakery!, 'Neue Kasse', [['Einrichtung der Kasse', 6, 'hour', 7500]], 0)
  // The one that samples/invoice.pdf shows. internal/pdf/samples has the same data.
  const maintenance: Line[] = [
    ['Wartung der Server', 8, 'hour', 11000],
    ['Einrichtung Backup', 1, 'piece', 20000],
  ]
  const saved = draft(limited!, 'Wartung Dezember', maintenance, 1, {
    introduction: 'Vielen Dank für den Auftrag. Ich berechne wie vereinbart:',
    notes: 'Vielen Dank für die gute Zusammenarbeit.',
    service_date_from: `${day.slice(0, 7)}-01`,
    service_date_to: addDays(day, 0),
    payment_term_id: state.terms[0]!.id,
    payment_terms: `Zahlbar bis ${addDays(day, 14).split('-').reverse().join('.')}.`,
    due_date: addDays(day, 14),
  })
  const issued = (
    customer: Customer,
    subject: string,
    lines: Line[],
    number: number,
    days: number,
    due: number,
  ) => {
    const date = addDays(day, -days)
    const item: Invoice = {
      ...invoice({ ...input(customer, subject, lines), due_date: addDays(day, due) }, company),
      state: 'issued',
      number: `RE-${date.slice(0, 4)}${String(number).padStart(4, '0')}`,
      issue_date: date,
      service_date_from: addDays(date, -28),
      service_date_to: addDays(date, -3),
    }
    state.invoices.push(item)
    edited(item, days)
    return item
  }
  issued(club!, 'Webseite', [['Pflege der Webseite', 3, 'hour', 8000]], 4, 13, 5)
  const late = issued(
    partner!,
    'Beratung',
    [
      ['Beratung vor Ort', 12, 'hour', 11000],
      ['Konzept', 1, 'flat_rate', 72250],
    ],
    3,
    31,
    -17,
  )
  late.e_invoice = { zugferd: { available: true, missing: [] }, xrechnung: { available: true, missing: [] } }
  late.source_quote = { id: offer.id, number: offer.number }
  offer.invoices.push({ id: late.id, number: late.number })
  const found = issued(limited!, 'Projekt Alpen', [['Entwicklung', 40, 'hour', 9000]], 2, 59, 3)
  const paid = issued(bakery!, 'Einrichtung', [['Einrichtung', 1, 'flat_rate', 102784]], 1, 87, -73)
  booking({
    document_id: paid.id,
    money_account_id: account,
    payment_date: addDays(day, -75),
    gross_cents: paid.totals.gross_cents,
    description: 'Überweisung',
  })
  // What the year brought apart from this invoice, so that the quarters have bars.
  const year = day.slice(0, 4)
  const income = [963600, 1237000, 1093800, 1536600 - paid.totals.gross_cents]
  const spent = [199917, 330600, 176800, 276900]
  for (const [index, month] of ['02', '05', '08', '11'].entries()) {
    const line = (category: string, gross: number) => ({
      position: 1,
      category,
      vat_rate_permyriad: 1900,
      net_cents: Math.round(gross / 1.19),
      vat_cents: gross - Math.round(gross / 1.19),
      gross_cents: gross,
    })
    const common = { money_account_id: account, payment_date: `${year}-${month}-15` }
    booking({
      ...common,
      kind: 'other_income',
      description: 'Workshop',
      gross_cents: income[index]!,
      lines: [line('other', income[index]!)] as Schemas['Booking']['lines'],
    })
    booking({
      ...common,
      kind: 'expense',
      description: 'Büromaterial',
      gross_cents: -spent[index]!,
      lines: [line('office', -spent[index]!)] as Schemas['Booking']['lines'],
    })
  }
  importFile(account, 'umsaetze.xml')
  const [incoming, outgoing] = state.transactions
  state.transactions.length = 2
  state.imports[0]!.added_count = 2
  const at = addDays(day, -3)
  Object.assign(incoming!, {
    amount_cents: found.totals.gross_cents,
    rest_cents: found.totals.gross_cents,
    counterparty_name: limited!.name,
    purpose: found.number,
    booking_date: at,
    value_date: at,
  })
  Object.assign(outgoing!, {
    amount_cents: -8900,
    rest_cents: -8900,
    counterparty_name: 'Muster Software',
    purpose: 'Abo',
    booking_date: at,
    value_date: at,
  })
  const asset = entry({
    name: 'Laptop',
    asset_group: 'office_equipment',
    method: 'linear',
    useful_life_months: 36,
    acquired_on: `${Number(year) - 1}-01-15`,
    opening: { cost_cents: 150000, opening_year: Number(year), opening_value_cents: 100000 },
  })
  state.assets.push(asset)
  const proposal = quote(
    {
      ...input(limited!, 'Wartung 2027', maintenance),
      introduction: 'Vielen Dank für die Anfrage. Gern biete ich an:',
      notes: 'Ich freue mich auf deine Antwort.',
      valid_until: addDays(day, 31),
    },
    company,
  )
  state.quotes.push(proposal)
  const correction = invoice(
    {
      ...input(limited!, 'Projekt Alpen', [['Entwicklung', 38, 'hour', 9000]]),
      introduction: 'Die Rechnung enthielt zwei Stunden zu viel.',
      notes: 'Vielen Dank für die gute Zusammenarbeit.',
      service_date_from: '2026-10-01',
      service_date_to: '2026-10-31',
      payment_terms: `Zahlbar bis ${addDays(day, 14).split('-').reverse().join('.')}.`,
      due_date: addDays(day, 14),
    },
    company,
    follow(found, false),
  )
  const cancellation = { ...follow(found, true), introduction: 'Das Projekt ist abgesagt.' }
  state.invoices.push(correction, cancellation)
  state.unlisted.push(proposal.id, correction.id, cancellation.id)
  const attempt = mail(late, {
    id: id(),
    subject: `Rechnung ${late.number}`,
    body: 'Hallo,\n\nanbei die Rechnung.',
    recipient: partner!.email,
  })
  attempt.created_at = `${late.issue_date}T10:35:00Z`
  attempt.expires_at = `${addDays(late.issue_date!, 90)}T10:35:00Z`
  const plain = id(),
    electronic = id(),
    readable = id()
  for (const [key, name] of [
    [plain, 'paper.pdf'],
    [electronic, 'software.pdf'],
    [readable, 'invoice.xml'],
  ] as const) {
    state.receipts.push({
      id: key,
      name,
      content_type: name.endsWith('.xml') ? 'application/xml' : 'application/pdf',
      size_bytes: name === 'software.pdf' ? softwareReceipt().length : sampleDocument().length,
      sha256: 'b'.repeat(64),
      lock: 'governance',
      retain_until: '2034-12-31T23:00:00Z',
      booked: false,
      created_at: at + 'T12:00:00Z',
    })
  }
  return {
    business: company.id,
    second: second.id,
    customer: partner!.id,
    quote: offer.id,
    invoice: late.id,
    draft: state.invoices[0]!.id,
    saved: saved.id,
    proposal: proposal.id,
    correction: correction.id,
    cancellation: cancellation.id,
    transaction: incoming!.id,
    expense: outgoing!.id,
    plain,
    electronic,
    readable,
    booking: state.bookings.find((item) => item.kind === 'expense')!.id,
    asset: asset.asset.id,
  }
}

/** A page of the real server for the demo data, which internal/pdf/samples writes. */
function sample(resource: string, draft?: Invoice | Quote) {
  const kind = draft && 'type' in draft && draft.type !== 'invoice' ? draft : undefined
  const name = kind ? (kind.cancellation ? 'cancellation' : 'correction') : resource.slice(0, -1)
  return readFile(new URL(`samples/${name}.pdf`, import.meta.url))
}

/** An email the server took. */
function mail(
  document: Invoice | Quote,
  input: Pick<Schemas['MailSubmission'], 'id' | 'subject' | 'body' | 'recipient'>,
) {
  const attempt: Schemas['MailAttempt'] = {
    id: input.id,
    subject: input.subject,
    body: input.body,
    recipient: input.recipient,
    state: 'accepted',
    failure: '',
    actor_id: state.me.id,
    bcc: '',
    created_at: new Date().toISOString(),
    completed_at: new Date().toISOString(),
    expires_at: inDays(90),
  }
  const list = (state.mails[document.id] ??= [])
  list.unshift(attempt)
  return attempt
}

async function mailing(
  request: IncomingMessage,
  response: ServerResponse,
  document: Invoice | Quote,
  action: string,
) {
  const customer = state.customers.find((item) => item.id === document.customer_id)
  if (action === 'mail-preview') {
    const preview: Schemas['MailPreview'] = {
      configured: true,
      recipient: customer?.email ?? '',
      subject: `Rechnung ${document.number}`,
      body: 'Hallo,\n\nanbei die Rechnung.',
      bcc: '',
      attachment: `${document.number}.pdf`,
    }
    return send(response, 200, preview)
  }
  if (request.method === 'GET') return send(response, 200, page(state.mails[document.id] ?? []))
  const { state: result, failure } = mail(document, (await read(request)) as Schemas['MailSubmission'])
  return send(response, 201, { state: result, failure })
}

function send(response: ServerResponse, status: number, body?: unknown) {
  if (body === undefined) return void response.writeHead(status).end()
  const type = status >= 400 ? 'application/problem+json' : 'application/json'
  response.writeHead(status, { 'Content-Type': type }).end(JSON.stringify(body))
}

const problem = (response: ServerResponse, status: number, code: string, errors?: Schemas['FieldError'][]) =>
  send(response, status, { title: code, status, code, errors })

// A picture of one pixel, what the logo of the mock is.
const pixel = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
  'base64',
)

/** The name of the file of an upload. The body is read to its end. */
async function uploaded(request: IncomingMessage): Promise<string> {
  let text = ''
  for await (const chunk of request) text += chunk
  return /filename="([^"]*)"/.exec(text)?.[1] ?? ''
}

// The register of assets. The schedule is linear over the useful life, which is enough for the views.
function schedule(asset: Schemas['Asset']): Schemas['ScheduleYear'][] {
  if (asset.reversed) return []
  const first = asset.opening_year ?? Number(asset.acquired_on.slice(0, 4))
  const value = asset.opening_value_cents ?? asset.cost_cents
  const years = asset.useful_life_months ? Math.ceil(asset.useful_life_months / 12) : 1
  const rows: Schemas['ScheduleYear'][] = []
  let left = value
  for (let year = first; left > 0; year++) {
    const share = Math.min(left, Math.ceil(value / years))
    const gone = asset.disposal && Number(asset.disposal.disposed_on.slice(0, 4)) === year
    const deducted = gone ? Math.floor(share / 2) : share
    rows.push({
      year,
      category: 'depreciation_movable',
      opening_cents: left,
      depreciation_cents: deducted,
      remaining_value_cents: gone ? left - deducted : 0,
      closing_cents: gone ? 0 : left - deducted,
    })
    left = gone ? 0 : left - deducted
  }
  return rows
}

function entry(input: Schemas['AssetInput']): Schemas['AssetDetail'] {
  const { purchase, opening, ...fields } = input
  const line = purchases().find((item) => item.booking_id === purchase?.booking_id)
  const gross = purchase?.gross_cents ?? opening!.cost_cents
  const rate = line?.vat_rate_permyriad ?? 0
  const vat = purchase?.vat_cents ?? Math.round((gross * rate) / (10_000 + rate))
  const asset: Schemas['Asset'] = {
    ...fields,
    id: id(),
    gross_cents: gross,
    vat_cents: vat,
    cost_cents: rate ? gross - vat : gross,
    ...(purchase
      ? { booking_id: purchase.booking_id, booking_position: purchase.position }
      : { opening_year: opening!.opening_year, opening_value_cents: opening!.opening_value_cents }),
    reversed: false,
    created_at: new Date().toISOString(),
  }
  return { asset, schedule: schedule(asset) }
}

function purchases(): Schemas['AssetPurchase'][] {
  return state.bookings
    .filter((item) => item.kind === 'expense' && !item.reversed && !item.reverses_id)
    .flatMap((item) =>
      item.lines
        .filter((line) => line.category === 'asset_purchase')
        .map((line) => {
          const entries = state.assets
            .filter((e) => !e.asset.reversed && e.asset.booking_id === item.id)
            .filter((e) => e.asset.booking_position === line.position)
          const used = entries.reduce((sum, e) => sum + e.asset.gross_cents, 0)
          const usedVat = entries.reduce((sum, e) => sum + e.asset.vat_cents, 0)
          return {
            booking_id: item.id,
            position: line.position,
            payment_date: item.payment_date,
            description: item.description,
            vat_rate_permyriad: line.vat_rate_permyriad,
            gross_cents: -line.gross_cents,
            vat_cents: -line.vat_cents,
            remaining_cents: -line.gross_cents - used,
            remaining_vat_cents: -line.vat_cents - usedVat,
          }
        })
        .filter((line) => line.remaining_cents > 0),
    )
}

function depreciation(year: number): Schemas['DepreciationYear'] {
  const items = state.assets.flatMap(({ asset, schedule: rows }) =>
    rows
      .filter((row) => row.year === year)
      .map((row) => ({
        amount_cents: row.depreciation_cents,
        assets: [{ id: asset.id, name: asset.name }],
      })),
  )
  const amount = items.reduce((sum, item) => sum + item.amount_cents, 0)
  return {
    year,
    categories: items.length ? [{ category: 'depreciation_movable', amount_cents: amount, items }] : [],
  }
}

/**
 * A receipt whose name ends in .xml is an e-invoice with one line at 19 %. One whose name starts
 * with "owed" proposes no expense, because the reader owes the VAT.
 */
function received(name: string): Schemas['ReceivedEInvoice'] {
  if (name === 'software.pdf') {
    const data = received('software.xml')
    const invoice = data.invoice!
    invoice.seller.name = 'Muster Software GmbH'
    invoice.lines[0]!.name = 'Jahreslizenz Editor'
    invoice.lines[0]!.net_cents = 7479
    invoice.net_cents = 7479
    invoice.gross_cents = 8900
    invoice.tax_cents = 1421
    Object.assign(invoice.taxes[0]!, { basis_cents: 7479, tax_cents: 1421 })
    Object.assign(data.proposal!.lines[0]!, { gross_cents: 8900, vat_cents: 1421 })
    return data
  }
  if (!name.endsWith('.xml')) return { state: 'none', rules_checked: false, violated_rules: [] }
  const party = {
    name: 'Muster <b>Supplier</b>',
    street: 'Ring 1',
    postal_code: '10115',
    city: 'Berlin',
    country_code: 'DE',
    vat_id: '',
    tax_number: '',
  }
  const read: Schemas['ReceivedEInvoice'] = {
    state: 'read',
    rules_checked: true,
    violated_rules: [],
    invoice: {
      number: 'S-7',
      type_code: '380',
      currency: 'EUR',
      issue_date: '2026-03-02',
      seller: party,
      buyer: { ...party, name: 'Erika Muster IT' },
      lines: [{ name: 'Paper', description: '', quantity: '1', unit: 'C62', net_cents: 10000 }],
      line_count: 1,
      taxes: [{ category: 'S', vat_rate_permyriad: 1900, basis_cents: 10000, tax_cents: 1900, reason: '' }],
      net_cents: 10000,
      tax_cents: 1900,
      gross_cents: 11900,
      notes: [],
      payment_terms: '',
      iban: '',
    },
    proposal: {
      description: 'Muster Supplier S-7',
      lines: [{ vat_rate_permyriad: 1900, gross_cents: 11900, vat_cents: 1900 }],
    },
  }
  if (!name.startsWith('owed')) return read
  return { ...read, proposal: undefined, no_proposal_reason: 'reverse_charge' }
}

const booked = (receipt: string) =>
  state.bookings.some((b) => b.receipt_id === receipt && !b.reversed && !b.reverses_id)

async function read(request: IncomingMessage) {
  let text = ''
  for await (const chunk of request) text += chunk
  return text ? JSON.parse(text) : {}
}

const page = <T>(items: T[]) => ({ items, next_cursor: '' })

// The statement of 2025: a payment of 119.00 around the turn of the year and what was entered by hand.
const isClosed = () => state.closings.some((closing) => !closing.reopening)

// As long as the real sources in internal/euer/mapping: the address has to wrap on a phone.
const formSource =
  'BMF, Anlage EÜR 2025, 29 August 2025: https://www.bundesfinanzministerium.de/Content/DE/Downloads/BMF_Schreiben/Steuerarten/Einkommensteuer/2025-08-29-anlage-EUER-2025.pdf?__blob=publicationFile'
const copySource =
  'Copy of the BMF letter of 2 September 2024 (not from the BMF site): https://www.steuerrat24.de/images/bestand-pdf/EUER-2024-BMF-Schreiben-gesamt.pdf'

function figures(year: number): Schemas['TaxYearFigures'] {
  const counts = year === (state.assigned ?? 2026)
  const entered = state.manual.filter((item) => item.key === 'commute_allowance').at(-1)?.amount_cents ?? 0
  const rows: Schemas['TaxYearRow'][] = [
    {
      key: 'taxable_income',
      line: 15,
      code: '112',
      label: 'Umsatzsteuerpflichtige Betriebseinnahmen',
      side: 'income',
      sign: 1,
      amount_cents: counts ? 10000 : 0,
    },
    {
      key: 'commute_allowance',
      line: 73,
      code: '146',
      label: 'Entfernungspauschale',
      side: 'expense',
      sign: 1,
      amount_cents: entered,
    },
  ]
  return {
    version: 1,
    year,
    source: formSource,
    checked: true,
    income_total: { line: 23, code: '159' },
    expense_total: { line: 75, code: '199' },
    rows,
    income_cents: counts ? 10000 : 0,
    expense_cents: entered,
  }
}

// The asset schedule of a year: one vehicle with all six lines, and a group without an amount. The
// form of 2024 is not checked.
function assetSchedule(year: number): Schemas['AssetScheduleFigures'] {
  const row = (
    section: Schemas['AssetScheduleRow']['section'],
    item: Schemas['AssetScheduleRow']['item'],
    line: number,
    code: string,
    cents: number,
  ): Schemas['AssetScheduleRow'] => ({
    section,
    pool_year: 0,
    item,
    line,
    code,
    label: item === 'depreciation' ? 'Summe AfA' : 'Summe',
    amount_cents: cents,
  })
  return {
    version: 1,
    year,
    source: year === 2024 ? copySource : formSource,
    checked: year !== 2024,
    rows: [
      row('intangible', 'cost', 34, '320', 0),
      row('vehicle', 'cost', 40, '400', 3000000),
      row('vehicle', 'opening', 41, '401', 2000000),
      row('vehicle', 'additions', 42, '402', 0),
      row('vehicle', 'depreciation', 44, '404', 250000),
      row('vehicle', 'disposals', 45, '405', 0),
      row('vehicle', 'closing', 46, '406', 1750000),
      row('movable_total', 'depreciation', 63, '490', 250000),
    ],
  }
}

// The check of a ZIP: a file named "errors" has one, every other one can be imported.
function importReport(name: string): Schemas['DataImportReport'] {
  const failed = name.includes('errors')
  const table = (table: Schemas['DataImportTable']['table'], rows: number, cents: number) => ({
    table,
    rows,
    new: failed ? 0 : rows,
    known: 0,
    sum_cents: cents,
  })
  return {
    tables: [
      table('customers', 1, 0),
      table('invoices', 2, 23800),
      table('payments', 0, 0),
      table('other_income', 1, 11900),
    ],
    problems: failed
      ? [
          {
            severity: 'error',
            table: 'invoices',
            row: 3,
            column: 'gross',
            code: 'totals_differ',
            detail: '',
          },
          { severity: 'warning', table: '', row: 0, column: 'file', code: 'file_unused', detail: 'old.pdf' },
        ]
      : [],
    problem_count: failed ? 2 : 0,
    error_count: failed ? 1 : 0,
  }
}

function comparison(year: number): Schemas['FiledComparisonRow'][] {
  const computed = figures(year)
  const filed = new Map(state.filed.map((item) => [item.code, item.amount_cents]))
  const row = (
    code: string,
    line: number,
    label: string,
    cents: number,
    total?: Schemas['FiledComparisonRow']['total'],
  ): Schemas['FiledComparisonRow'] => ({
    code,
    line,
    label,
    amount_cents: cents,
    ...(total ? { total } : {}),
    ...(filed.has(code) ? { filed_cents: filed.get(code)! } : {}),
    difference_cents: (filed.get(code) ?? 0) - cents,
  })
  return [
    ...computed.rows.map((item) => row(item.code, item.line, item.label, item.amount_cents)),
    row('159', 23, '', computed.income_cents, 'income'),
    row('199', 75, '', computed.expense_cents, 'expense'),
  ]
}

const filedState = (year: number): Schemas['FiledFigures']['state'] => {
  if (year !== 2025 || state.filed.length === 0) return 'none'
  return comparison(year).every((row) => row.difference_cents === 0) ? 'equal' : 'different'
}

async function taxYears(
  request: IncomingMessage,
  response: ServerResponse,
  year: number,
  action: string,
): Promise<void> {
  const open = state.closings.find((closing) => closing.figures.year === year && !closing.reopening)
  if (action === 'asset-schedule')
    return send(response, 200, {
      figures: open?.asset_schedule ?? assetSchedule(year),
      closed: !!open,
      stored: !!open?.asset_schedule,
    })
  if (action === 'income-surplus-statement')
    return send(response, 200, {
      figures: open?.figures ?? figures(year),
      closed: !!open,
      ...(open ? { closed_at: open.closed_at } : {}),
    })
  if (action === 'entries')
    return send(
      response,
      200,
      page([
        {
          id: id(),
          booking_id: id(),
          kind: 'payment',
          payment_date: '2026-01-05',
          description: 'Consulting',
          reversal: false,
          category: 'taxable_income',
          vat_rate_permyriad: 1900,
          amount_cents: 10000,
        },
      ]),
    )
  if (action === 'turn-of-year-entries')
    return send(
      response,
      200,
      page(
        year === 2025
          ? [
              {
                booking_id: '0199f3a2-7c10-7b3e-9d52-00000000aaaa',
                kind: 'payment',
                payment_date: '2026-01-05',
                description: 'Consulting',
                gross_cents: 11900,
                tax_year: state.assigned ?? 2026,
                reviewed: state.assigned !== undefined,
              },
            ]
          : [],
      ),
    )
  if (action === 'manual-amounts') {
    const items = state.manual.filter((item) => item.created_by.endsWith(String(year)))
    if (request.method === 'GET') return send(response, 200, page(items.map(withoutDeleted)))
    const input = (await read(request)) as Schemas['ManualAmountInput']
    if (open) return problem(response, 409, 'year_closed')
    const created = {
      id: id(),
      ...input,
      revision: items.filter((item) => item.key === input.key).length + 1,
      created_at: '2026-03-04T09:15:00Z',
      created_by: `Erika Muster ${year}`,
    }
    state.manual.push(created)
    return send(response, 201, created)
  }
  if (action === 'filed-figures') {
    if (request.method === 'POST') {
      if (open) return problem(response, 409, 'year_closed')
      state.filed = ((await read(request)) as Schemas['FiledFiguresInput']).amounts
    }
    return send(response, request.method === 'POST' ? 201 : 200, {
      state: filedState(year),
      rows: comparison(year),
    })
  }
  if (action === 'closing-check')
    return send(response, 200, {
      closed: !!open,
      blockers: !open && year >= 2026 ? ['too_early'] : [],
      warnings: !open && year === 2025 && state.assigned === undefined ? ['turn_of_year_unreviewed'] : [],
      filed_figures: open ? 'none' : filedState(year),
      figures_sha256: 'c'.repeat(64),
    })
  if (action === 'closings')
    return send(
      response,
      200,
      page(state.closings.filter((closing) => closing.figures.year === year).map(withoutDeleted)),
    )
  if (action === 'close') {
    const input = (await read(request)) as Schemas['CloseTaxYearInput']
    if (filedState(year) === 'different' && !input.note) return problem(response, 409, 'filed_figures_differ')
    const created: Schemas['TaxYearClosing'] = {
      id: id(),
      revision: state.closings.length + 1,
      closed_at: '2026-03-04T09:15:00Z',
      closed_by: 'Erika Muster',
      note: input.note ?? '',
      figures: figures(year),
      figures_sha256: input.figures_sha256,
      asset_schedule: assetSchedule(year),
      asset_schedule_sha256: 'a'.repeat(64),
      ...(filedState(year) === 'none' ? {} : { filed_figures: comparison(year) }),
    }
    state.closings.unshift(created)
    return send(response, 201, created)
  }
  if (action === 'reopen' && open) {
    const input = (await read(request)) as Schemas['ReopenTaxYearInput']
    open.reopening = {
      reason: input.reason,
      reopened_at: '2026-03-05T09:15:00Z',
      reopened_by: 'Erika Muster',
    }
    return send(response, 200, open)
  }
  return problem(response, 404, 'not_found')
}

/** The API sends an empty name for a person whose account was deleted. */
function withoutDeleted<T extends object>(item: T): T {
  if (!state.personDeleted) return item
  return JSON.parse(JSON.stringify(item), (key, value) =>
    ['created_by', 'closed_by', 'reopened_by'].includes(key) ? '' : value,
  ) as T
}

createServer(async (request, response) => {
  const url = new URL(request.url ?? '/', `http://127.0.0.1:${port}`)
  const path = url.pathname
  const method = request.method ?? 'GET'

  if (path === '/health') return send(response, 200, {})
  if (path === '/__mock/reset') return ((state = empty()), resetAccount(), send(response, 200, {}))
  if (path === '/__mock/layout') return send(response, 200, layoutSeed())
  if (path === '/__mock/seed') return send(response, 200, seed(url.searchParams.has('demo')))
  if (path === '/__mock/example' && method === 'POST') return send(response, 200, example())
  if (path === '/__mock/demo') {
    const answer = demo(url.searchParams.get('today') ?? process.env.E2E_TODAY ?? today())
    return send(response, 200, answer)
  }
  if (path === '/__mock/account') return (setAccount(url.searchParams), send(response, 200, {}))
  if (path === '/__mock/person-deleted') return ((state.personDeleted = true), send(response, 200, {}))
  if (path === '/__mock/push') return ((state.pushKey = 'AQIDBA'), send(response, 200, {}))
  if (path === '/__mock/bank') {
    state.bank.enabled = true
    const wanted = url.searchParams.get('consent')
    if (wanted) {
      state.bank.application = { application_id: 'mock-application', created_at: inDays(-30) }
      const item = connection({ bank_name: 'Muster Bank', country: 'DE', psu_type: 'business' })
      consent(item, wanted === 'ending' ? 5 : 90)
      if (wanted === 'ended') item.state = 'expired'
      if (wanted === 'failed') item.last_sync = sync('failed', 'bank_unavailable')
      state.bank.connections = [item]
    }
    return send(response, 200, {})
  }
  // The page of the bank: the person agrees at once and comes back.
  if (path === '/__mock/bank-consent') {
    consent(
      state.bank.connections.find((item) => item.id === url.searchParams.get('connection'))!,
      90,
    )
    response.writeHead(302, {
      Location: `${appOrigin}/${url.searchParams.get('locale')}/businesses/${url.searchParams.get('business')}/bank/connection?result=connected&connection=${url.searchParams.get('connection')}`,
    })
    return void response.end()
  }
  if (path === '/__mock/role') {
    state.businesses[0]!.role = url.searchParams.get('role') as Business['role']
    return send(response, 200, {})
  }
  // A close of 2024 from before the asset schedule was stored.
  if (path === '/__mock/older-close') {
    state.closings.push({
      id: id(),
      revision: 1,
      closed_at: '2026-03-04T09:15:00Z',
      closed_by: 'Erika Muster',
      note: '',
      figures: figures(2024),
      figures_sha256: 'c'.repeat(64),
    })
    return send(response, 200, {})
  }
  if (path === '/__mock/tax-number') {
    state.businesses[0]!.tax_number = '12/345/67890'
    return send(response, 200, {})
  }
  // The first invoice was saved under another regime than the one its next save applies.
  if (path === '/__mock/regime-changed') {
    state.invoices[0]!.save_vat_regime = 'kleinunternehmer'
    return send(response, 200, {})
  }
  if (path === '/__mock/no-regime') {
    state.businesses[0]!.current_vat_regime = ''
    return send(response, 200, {})
  }
  if (path === '/__mock/file-store') {
    state.store = url.searchParams.get('state') as State['store']
    return send(response, 200, {})
  }
  if (path === '/__mock/outsider') return ((state.me.can_create_businesses = false), send(response, 200, {}))

  if (await accounts(request, response, url, state.me)) return
  if (!hasSession(request)) return problem(response, 401, 'unauthenticated')
  if (lacksToken(request)) return problem(response, 403, 'forbidden')
  if (path === '/v1/me') return send(response, 200, state.me)

  if (path === '/v1/push/config') return send(response, 200, { public_key: state.pushKey })
  if (path === '/v1/push/subscriptions' && method === 'POST') {
    const device = id()
    state.devices.push(device)
    return send(response, 201, { id: device })
  }
  if (path.startsWith('/v1/push/subscriptions/') && method === 'DELETE') {
    const device = path.split('/').at(-1)!
    if (!state.devices.includes(device)) return problem(response, 404, 'not_found')
    state.devices = state.devices.filter((item) => item !== device)
    return send(response, 204)
  }

  if (path === '/v1/file-store')
    return send(response, 200, {
      state: state.store,
      lock: 'governance',
      retain_until: '2034-12-31T23:00:00Z',
    })

  const [, , root, businessId, resource, itemId, action] = path.split('/')
  if (root !== 'businesses') return problem(response, 404, 'not_found')
  if (!businessId) {
    if (method === 'GET') return send(response, 200, page(state.businesses))
    const created = business(await read(request))
    state.businesses.push(created)
    return send(response, 201, created)
  }
  const company = state.businesses.find((item) => item.id === businessId)
  if (!company) return problem(response, 404, 'not_found')
  if (!resource) {
    if (method === 'PUT') {
      const input = await read(request)
      const prefix = (format = '') => format.split('{')[0]!
      const [invoices, quotes] = [prefix(input.invoice_number_format), prefix(input.quote_number_format)]
      // Like the server, a format begins with fixed text.
      for (const field of ['invoice_number_format', 'quote_number_format'])
        if (String(input[field]).startsWith('{'))
          return problem(response, 400, 'invalid_request', [{ field, code: 'invalid' }])
      if (invoices.startsWith(quotes) || quotes.startsWith(invoices))
        return problem(response, 400, 'invalid_request', [{ field: 'quote_number_format', code: 'invalid' }])
      Object.assign(company, input)
    }
    return send(response, 200, company)
  }

  if (resource === 'overview') return send(response, 200, overview())
  if (resource === 'payment-terms') {
    const revision = () => createHash('sha256').update(JSON.stringify(state.terms)).digest('hex')
    if (method === 'PUT') {
      const input = (await read(request)) as Schemas['PaymentTermsInput']
      const kept = new Set(input.items.map((item) => item.id))
      const missing = state.terms.filter((term) => !kept.has(term.id)).map((term) => term.id)
      if (
        (input.expected_revision !== undefined && input.expected_revision !== revision()) ||
        (input.removed_ids && input.removed_ids.toSorted().join() !== missing.toSorted().join())
      )
        return problem(response, 409, 'conflict')
      state.terms = input.items.map((item) => ({ ...item, id: item.id ?? id() }))
    }
    return send(response, 200, { items: state.terms, revision: revision() })
  }
  if ((resource === 'receipts' || resource === 'logo') && state.store !== 'ready')
    return problem(response, 503, 'file_store_unavailable')
  const sendFile = (type: string, name: string, content: Buffer | string) => {
    response.writeHead(200, { 'Content-Type': type, 'Content-Disposition': `attachment; filename="${name}"` })
    response.end(content)
  }
  if (resource === 'logo') {
    if (method === 'GET') return sendFile('image/png', 'logo.png', pixel)
    if (method === 'DELETE') {
      company.logo_sha256 = ''
      return send(response, 204)
    }
    await uploaded(request)
    company.logo_sha256 = 'a'.repeat(64)
    return send(response, 200, company)
  }
  if (resource === 'receipts') {
    const view = (r: Schemas['Receipt']) => ({ ...r, booked: booked(r.id) })
    if (!itemId) {
      if (method === 'GET')
        return send(
          response,
          200,
          page(
            state.receipts.map(view).filter((r) => url.searchParams.get('booked') !== 'false' || !r.booked),
          ),
        )
      const created: Schemas['Receipt'] = {
        id: id(),
        name: await uploaded(request),
        content_type: 'application/pdf',
        size_bytes: 17,
        sha256: 'b'.repeat(64),
        lock: 'governance',
        retain_until: '2034-12-31T23:00:00Z',
        booked: false,
        created_at: '2026-03-04T09:15:00Z',
      }
      if (created.name.endsWith('.xml')) created.content_type = 'application/xml'
      state.receipts.unshift(created)
      return send(response, 201, created)
    }
    const receipt = state.receipts.find((item) => item.id === itemId)
    if (!receipt) return problem(response, 404, 'not_found')
    if (action === 'content')
      return sendFile(
        receipt.content_type,
        receipt.name,
        receipt.name === 'software.pdf'
          ? softwareReceipt()
          : receipt.name.endsWith('.xml')
            ? '<Invoice/>'
            : sampleDocument(),
      )
    if (action === 'e-invoice') return send(response, 200, received(receipt.name))
    return send(response, 200, view(receipt))
  }
  if (resource === 'expenses') {
    if (method === 'GET')
      return send(response, 200, page(state.bookings.filter((item) => item.kind === 'expense')))
    const input = (await read(request)) as Schemas['ExpenseInput']
    const lines = input.lines.map((line, index) => {
      const vat =
        line.vat_cents ??
        Math.round((line.gross_cents * line.vat_rate_permyriad) / (10_000 + line.vat_rate_permyriad))
      return {
        position: index + 1,
        description: line.description ?? (index === 0 ? input.description : undefined),
        category: line.category,
        vat_rate_permyriad: line.vat_rate_permyriad,
        net_cents: vat - line.gross_cents,
        vat_cents: -vat,
        gross_cents: -line.gross_cents,
      }
    })
    return send(
      response,
      201,
      booking({
        ...input,
        kind: 'expense',
        gross_cents: lines.reduce((sum, line) => sum + line.gross_cents, 0),
        lines,
      }),
    )
  }
  if (resource === 'tax-years') return taxYears(request, response, Number(itemId), action ?? '')
  if (resource === 'export') return sendFile('application/zip', 'solobill-export-2026-03-04.zip', 'PK')
  if (resource === 'bookings' && action === 'assign-tax-year') {
    if (isClosed()) return problem(response, 409, 'year_closed')
    state.assigned = ((await read(request)) as Schemas['TaxYearAssignmentInput']).tax_year
    return send(response, 200, {
      booking_id: itemId,
      kind: 'payment',
      payment_date: '2026-01-05',
      description: 'Consulting',
      gross_cents: 11900,
      tax_year: state.assigned,
      reviewed: true,
    })
  }
  if (resource === 'asset-purchases') {
    const wanted = url.searchParams.get('booking_id')
    return send(response, 200, page(purchases().filter((line) => !wanted || line.booking_id === wanted)))
  }
  if (resource === 'depreciation') return send(response, 200, depreciation(Number(itemId)))
  if (resource === 'assets') {
    if (!itemId) {
      if (method === 'GET') return send(response, 200, page(state.assets.map((entry) => entry.asset)))
      const created = entry((await read(request)) as Schemas['AssetInput'])
      state.assets.unshift(created)
      return send(response, 201, created)
    }
    const found = state.assets.find((item) => item.asset.id === itemId)
    if (!found) return problem(response, 404, 'not_found')
    if (action === 'dispose') found.asset.disposal = (await read(request)) as Schemas['AssetDisposal']
    if (action === 'reverse-disposal') delete found.asset.disposal
    if (action === 'reverse') found.asset.reversed = true
    found.schedule = schedule(found.asset)
    return send(response, action ? 201 : 200, found)
  }
  if (resource === 'money-accounts') {
    if (action === 'bank-imports') {
      const name = await uploaded(request)
      if (name.includes('columns'))
        return problem(response, 400, 'bank_file_columns', [
          { field: 'Betrag', code: 'invalid' },
          { field: 'Amount (EUR)', code: 'required' },
        ])
      return send(response, 201, importFile(itemId!, name))
    }
    if (!itemId) {
      if (method === 'GET') return send(response, 200, page(state.accounts))
      const created = { ...(await read(request)), id: id(), archived: false }
      state.accounts.push(created)
      return send(response, 201, created)
    }
    const account = state.accounts.find((item) => item.id === itemId)
    if (!account) return problem(response, 404, 'not_found')
    if (action) account.archived = action === 'archive'
    else Object.assign(account, await read(request))
    return send(response, 200, account)
  }
  if (resource === 'bank-application' || resource === 'banks' || resource === 'bank-connections')
    return bankConnection(request, response, [resource, itemId, action], url)
  if (resource === 'data-imports') {
    if (itemId === 'check') return send(response, 200, importReport(await uploaded(request)))
    if (method === 'GET') return send(response, 200, page(state.dataImports.map(withoutDeleted)))
    const created = {
      id: id(),
      name: await uploaded(request),
      added: 3,
      known: 0,
      created_at: '2026-03-04T09:15:00Z',
      created_by: 'Erika Muster',
    }
    state.dataImports.unshift(created)
    return send(response, 201, created)
  }
  if (resource === 'bank-imports') return send(response, 200, page(state.imports))
  if (resource === 'bank-transactions') {
    if (!itemId)
      return send(
        response,
        200,
        page(
          state.transactions
            .map(bankView)
            .filter((item) => !url.searchParams.has('state') || item.state === url.searchParams.get('state')),
        ),
      )
    const found = state.transactions.find((item) => item.id === itemId)
    if (!found) return problem(response, 404, 'not_found')
    if (action === 'mark') {
      found.mark = ((await read(request)) as Schemas['BankMarkInput']).mark
      return send(response, 200, bankView(found))
    }
    const transaction = bankView(found)
    return send(response, 200, {
      transaction,
      bookings: matched(found.id),
      suggestions: suggestions(transaction),
    })
  }
  if (resource === 'bookings' && (action === 'match' || action === 'unmatch')) {
    const transaction =
      action === 'match'
        ? ((await read(request)) as Schemas['BankMatchInput']).bank_transaction_id
        : state.matches[itemId!]!
    if (action === 'match') state.matches[itemId!] = transaction
    else state.matches[itemId!] = ''
    return send(response, 200, bankView(state.transactions.find((item) => item.id === transaction)!))
  }
  if (resource === 'other-income') {
    if (method === 'GET')
      return send(response, 200, page(state.bookings.filter((item) => item.kind === 'other_income')))
    const input = (await read(request)) as Schemas['OtherIncomeInput']
    const net = Math.round((input.gross_cents * 10_000) / (10_000 + input.vat_rate_permyriad))
    return send(
      response,
      201,
      booking({
        ...input,
        kind: 'other_income',
        lines: [
          {
            position: 1,
            category: input.category,
            vat_rate_permyriad: input.vat_rate_permyriad,
            net_cents: net,
            vat_cents: input.gross_cents - net,
            gross_cents: input.gross_cents,
          },
        ],
      }),
    )
  }
  if (resource === 'bookings' || resource === 'write-offs') {
    if (resource === 'bookings') {
      const original = state.bookings.find((item) => item.id === itemId?.toLowerCase())
      if (!original) return problem(response, 404, 'not_found')
      if (method === 'GET') return send(response, 200, original)
      if (action === 'receipt') {
        const input = (await read(request)) as { receipt_id: string | null }
        if (input.receipt_id) original.receipt_id = input.receipt_id
        else delete original.receipt_id
        return send(response, 200, original)
      }
      if (original.reversed) return problem(response, 409, 'already_reversed')
      original.reversed = true
      const { id: of, reversed: _, ...fields } = original
      return send(response, 201, booking({ ...fields, gross_cents: -original.gross_cents, reverses_id: of }))
    }
    const original = state.writeOffs.find((item) => item.id === itemId)
    if (!original) return problem(response, 404, 'not_found')
    original.reversed = true
    const undone = {
      ...original,
      id: id(),
      amount_cents: -original.amount_cents,
      reason: '',
      reverses_id: original.id,
      reversed: false,
    }
    state.writeOffs.unshift(undone)
    return send(response, 201, undone)
  }
  if (resource === 'members') {
    return send(
      response,
      200,
      page([{ user_id: state.me.id, email: state.me.email, name: state.me.name, role: company.role }]),
    )
  }
  if (resource === 'invitations') {
    if (action === 'revoke') {
      state.invitations = state.invitations.filter((item) => item.id !== itemId)
      return send(response, 204)
    }
    if (method === 'GET') return send(response, 200, page(state.invitations))
    const invitation = { id: id(), created_at: new Date().toISOString(), ...(await read(request)) }
    state.invitations.push(invitation)
    return send(response, 201, invitation)
  }
  if (resource === 'vat-regime-periods') {
    if (method === 'GET')
      return send(
        response,
        200,
        page(
          state.secondPeriod && state.businesses[1]?.id === businessId ? [state.secondPeriod] : state.periods,
        ),
      )
    const input = await read(request)
    const old = state.periods.find((item) => item.id === input.supersedes_id)
    if (old) old.superseded = true
    const period = { note: '', ...input, id: id(), superseded: false, created_at: new Date().toISOString() }
    state.periods.unshift(period)
    return send(response, 201, period)
  }
  if (resource === 'number-series') {
    if (method === 'GET') return send(response, 200, page(state.series))
    const { last_number } = await read(request)
    const year = Number(itemId)
    const current = state.series.find((item) => item.year === year)
    if (current && current.issued_count > 0) return problem(response, 409, 'number_series_locked')
    const next = {
      year,
      last_number,
      issued_count: 0,
      next_number: `RE-${year}${String(last_number + 1).padStart(4, '0')}`,
    }
    state.series = [next, ...state.series.filter((item) => item.year !== year)]
    return send(response, 200, next)
  }
  if (resource === 'customers') {
    const customer = state.customers.find((item) => item.id === itemId)
    if (!itemId) {
      if (method === 'GET') return send(response, 200, page(state.customers))
      const created = {
        language: company.default_language,
        ...(await read(request)),
        id: id(),
        archived: false,
      }
      state.customers.unshift(created)
      return send(response, 201, created)
    }
    if (!customer) return problem(response, 404, 'not_found')
    if (action) customer.archived = action === 'archive'
    else if (method === 'PUT') Object.assign(customer, await read(request))
    return send(response, 200, customer)
  }
  const sendPdf = (number: string) => {
    response.writeHead(200, {
      'Content-Type': 'application/pdf',
      'Content-Disposition': `attachment; filename="${number || 'entwurf'}.pdf"`,
    })
    response.end('%PDF-1.7\n% mock\n')
  }
  if (itemId === 'preview') {
    const { input, draft_id: draftId } = (await read(request)) as Schemas['InvoicePreviewInput']
    const draft = [...state.invoices, ...state.quotes].find((item) => item.id === draftId)
    if (draftId && !draft) return problem(response, 404, 'not_found')
    const missing = input.lines.findIndex((line) => !line.description)
    if (missing >= 0)
      return problem(response, 400, 'validation_failed', [
        { field: `lines[${missing}].description`, code: 'required' },
      ])
    const { lines, totals } = amounts(input)
    response.writeHead(200, {
      'Content-Type': 'application/pdf',
      'Cache-Control': 'no-store',
      'Solobill-Line-Net-Cents': lines.map((line) => line.net_cents).join(','),
      'Solobill-Totals': JSON.stringify(totals),
    })
    return void response.end(
      state.today
        ? await sample(resource, draft)
        : draftDocument({ title: input.subject || 'Entwurf', ...input }),
    )
  }
  if (resource === 'quotes') {
    if (!itemId) {
      if (method === 'GET') return send(response, 200, page(summaries(state.quotes)))
      const created = quote(await read(request), company)
      state.quotes.unshift(created)
      return send(response, 201, created)
    }
    const index = state.quotes.findIndex((item) => item.id === itemId)
    const current = state.quotes[index]
    if (!current) return problem(response, 404, 'not_found')
    if (action?.startsWith('mail-')) return mailing(request, response, current, action)
    if (action === 'pdf') return sendPdf(current.number)
    if (action === 'issue') {
      if (!current.valid_until)
        return problem(response, 400, 'validation_failed', [{ field: 'valid_until', code: 'required' }])
      Object.assign(current, { state: 'issued', number: 'AN-20260001', issue_date: '2026-03-04' })
      return send(response, 200, current)
    }
    if (action === 'convert') {
      const { customer_id, language, lines, discount, customer_reference } = current
      const created = invoice({ customer_id, language, lines, discount, customer_reference }, company)
      created.source_quote = { id: current.id, number: current.number }
      state.invoices.unshift(created)
      current.invoices.unshift({ id: created.id, number: '' })
      return send(response, 201, created)
    }
    if (method === 'DELETE') {
      state.quotes.splice(index, 1)
      return send(response, 204)
    }
    if (method === 'PUT') {
      const { revision, ...input } = await read(request)
      if (revision !== current.revision) return problem(response, 409, 'draft_changed')
      state.quotes[index] = quote(input, company, current)
    }
    return send(response, 200, state.quotes[index])
  }
  if (resource === 'invoices') {
    if (!itemId) {
      if (method === 'GET') return send(response, 200, page(invoiceSummaries()))
      const created = invoice(await read(request), company)
      state.edited[created.id] = new Date().toISOString()
      state.invoices.unshift(created)
      return send(response, 201, created)
    }
    const index = state.invoices.findIndex((item) => item.id === itemId)
    const current = state.invoices[index]
    if (!current) return problem(response, 404, 'not_found')
    if (action === 'payments') {
      const own = state.bookings.filter((item) => item.document_id === current.id)
      if (method === 'GET') return send(response, 200, page(own))
      const input = (await read(request)) as Schemas['PaymentInput']
      return send(
        response,
        201,
        booking({
          document_id: current.id,
          money_account_id: input.money_account_id,
          payment_date: input.payment_date,
          gross_cents: input.refund ? -input.amount_cents : input.amount_cents,
          description: input.note ?? '',
          bank_transaction_id: input.bank_transaction_id,
        }),
      )
    }
    if (action === 'write-offs') {
      const own = state.writeOffs.filter((item) => item.document_id === current.id)
      if (method === 'GET') return send(response, 200, page(own))
      const input = (await read(request)) as Schemas['WriteOffInput']
      const created = {
        ...input,
        id: id(),
        document_id: current.id,
        reversed: false,
        created_at: new Date().toISOString(),
      }
      state.writeOffs.unshift(created)
      return send(response, 201, created)
    }
    if (action?.startsWith('mail-')) return mailing(request, response, current, action)
    if (action === 'pdf') return sendPdf(current.number)
    if (action === 'xrechnung') return sendFile('application/xml', `${current.number}.xml`, '<Invoice/>')
    if (action === 'correct' || action === 'cancel') {
      const created = follow(current, action === 'cancel')
      state.invoices.unshift(created)
      return send(response, 201, created)
    }
    if (action === 'issue') {
      const { revision } = await read(request)
      if (revision !== current.revision) return problem(response, 409, 'draft_changed')
      const errors: Schemas['FieldError'][] = []
      if (!company.tax_number && !company.vat_id)
        errors.push({ field: 'seller.tax_number', code: 'required' })
      if (!current.cancellation && !current.service_date_from)
        errors.push({ field: 'service_period', code: 'required' })
      if (errors.length) return problem(response, 400, 'validation_failed', errors)
      if (current.payment_term_id && current.payment_days === undefined && current.totals.gross_cents > 0) {
        if (!current.cash_account_id) return problem(response, 400, 'invalid_request')
        booking({
          document_id: current.id,
          money_account_id: current.cash_account_id,
          payment_date: current.payment_date,
          gross_cents: current.totals.gross_cents,
        })
      }
      return send(response, 200, settled(issue(current)))
    }
    if (method === 'DELETE') {
      state.invoices.splice(index, 1)
      return send(response, 204)
    }
    if (method === 'PUT') {
      const { revision, ...input } = await read(request)
      if (revision !== current.revision) return problem(response, 409, 'draft_changed')
      state.invoices[index] = invoice(input, company, current)
      state.edited[current.id] = new Date().toISOString()
    }
    return send(response, 200, settled(state.invoices[index]!))
  }
  return problem(response, 404, 'not_found')
}).listen(port, '127.0.0.1')
