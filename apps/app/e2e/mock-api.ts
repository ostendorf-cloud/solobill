// SPDX-License-Identifier: Elastic-2.0

// A small stand-in for the solobill API, for the browser tests. It answers the calls of the web app
// and keeps the changes in memory. It is not a server.
// `POST /__mock/reset` empties the data, `POST /__mock/seed` puts one business with a customer and
// a draft in, `POST /__mock/role?role=` sets the role in it, `POST /__mock/outsider` makes a person
// who may not create a business. `POST /__mock/example` fills it with the made up data that the
// screenshots of the landing page show (screenshot.ts).
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http'
import type { Schemas } from '../../../packages/api-client/src/index.ts'

type Business = Schemas['Business']
type Customer = Schemas['Customer']
type Invoice = Schemas['Invoice']

const port = Number(process.env.E2E_API_PORT)
const appOrigin = `http://127.0.0.1:${process.env.E2E_APP_PORT}`
const cookie = 'mock_session'

let counter = 0
const id = () => `0199f3a2-7c10-7b3e-9d52-${String(++counter).padStart(12, '0')}`
const me: Schemas['Me'] = {
  id: id(),
  email: 'erika@example.com',
  name: 'Erika Muster',
  can_create_businesses: true,
}

interface State {
  me: Schemas['Me']
  businesses: Business[]
  customers: Customer[]
  invoices: Invoice[]
  periods: Schemas['VatRegimePeriod'][]
  invitations: Schemas['Invitation'][]
  series: Schemas['NumberSeries'][]
}
const empty = (): State => ({
  me: { ...me },
  businesses: [],
  customers: [],
  invoices: [],
  periods: [],
  invitations: [],
  series: [],
})
let state = empty()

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
    default_language: 'de-DE' as const,
    invoice_number_format: 'RE-{year}{seq:4}',
  }
  return { ...blank, ...fields, id: id(), role: 'owner', current_vat_regime: period?.regime ?? '' }
}

function invoice(input: Schemas['InvoiceInput'], company: Business, previous?: Invoice): Invoice {
  const customer = state.customers.find((item) => item.id === input.customer_id)!
  const lines = input.lines.map((line, index) => ({
    ...line,
    position: index + 1,
    net_cents: Math.round((line.quantity_thousandths * line.unit_price_cents) / 1000),
  }))
  const net = lines.reduce((sum, line) => sum + line.net_cents, 0)
  const rates = [...new Set(lines.map((line) => line.vat_rate_permyriad).filter(Boolean))]
  const vat = rates.map((rate) => {
    const base = lines.filter((line) => line.vat_rate_permyriad === rate).reduce((s, l) => s + l.net_cents, 0)
    return { rate_permyriad: rate, net_cents: base, vat_cents: Math.round((base * rate) / 10_000) }
  })
  const vatSum = vat.reduce((sum, entry) => sum + entry.vat_cents, 0)
  return {
    payment_terms: '',
    notes: '',
    customer_reference: '',
    language: customer.language,
    ...input,
    id: previous?.id ?? id(),
    state: 'draft',
    revision: (previous?.revision ?? 0) + 1,
    vat_regime: company.current_vat_regime || 'standard',
    number: '',
    customer_name: customer.name,
    lines,
    totals: { net_cents: net, vat, vat_cents: vatSum, gross_cents: net + vatSum },
  }
}

function seed() {
  const company = business({
    legal_name: 'Erika Muster IT',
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

function send(response: ServerResponse, status: number, body?: unknown) {
  if (body === undefined) return void response.writeHead(status).end()
  const type = status >= 400 ? 'application/problem+json' : 'application/json'
  response.writeHead(status, { 'Content-Type': type }).end(JSON.stringify(body))
}

const problem = (response: ServerResponse, status: number, code: string, errors?: Schemas['FieldError'][]) =>
  send(response, status, { title: code, status, code, errors })

async function read(request: IncomingMessage) {
  let text = ''
  for await (const chunk of request) text += chunk
  return text ? JSON.parse(text) : {}
}

const page = <T>(items: T[]) => ({ items, next_cursor: '' })

createServer(async (request, response) => {
  const url = new URL(request.url ?? '/', `http://127.0.0.1:${port}`)
  const path = url.pathname
  const method = request.method ?? 'GET'

  response.setHeader('Access-Control-Allow-Origin', appOrigin)
  response.setHeader('Access-Control-Allow-Credentials', 'true')
  response.setHeader('Vary', 'Origin')
  response.setHeader('Access-Control-Expose-Headers', 'Content-Disposition')
  if (method === 'OPTIONS') {
    response.setHeader('Access-Control-Allow-Methods', 'GET, POST, PUT, DELETE')
    response.setHeader('Access-Control-Allow-Headers', 'Content-Type')
    return send(response, 204)
  }

  if (path === '/health') return send(response, 200, {})
  if (path === '/__mock/reset') return ((state = empty()), send(response, 200, {}))
  if (path === '/__mock/seed') return send(response, 200, seed())
  if (path === '/__mock/example' && method === 'POST') return send(response, 200, example())
  if (path === '/__mock/role') {
    state.businesses[0]!.role = url.searchParams.get('role') as Business['role']
    return send(response, 200, {})
  }
  if (path === '/__mock/outsider') return ((state.me.can_create_businesses = false), send(response, 200, {}))

  if (path === '/v1/auth/login') {
    response.writeHead(302, {
      'Set-Cookie': `${cookie}=1; Path=/; HttpOnly; SameSite=Lax`,
      Location: `${appOrigin}/${url.searchParams.get('locale')}/`,
    })
    return void response.end()
  }
  if (!request.headers.cookie?.includes(`${cookie}=1`)) return problem(response, 401, 'unauthenticated')
  if (path === '/v1/auth/logout') {
    response.writeHead(204, { 'Set-Cookie': `${cookie}=; Path=/; Max-Age=0` })
    return void response.end()
  }
  if (path === '/v1/me') return send(response, 200, state.me)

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
    if (method === 'PUT') Object.assign(company, await read(request))
    return send(response, 200, company)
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
    if (method === 'GET') return send(response, 200, page(state.periods))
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
  if (resource === 'invoices') {
    if (!itemId) {
      if (method === 'GET') {
        return send(
          response,
          200,
          page(
            state.invoices.map((item) => ({
              ...item,
              gross_cents: item.totals.gross_cents,
              created_at: '2026-03-04T09:15:00Z',
            })),
          ),
        )
      }
      const created = invoice(await read(request), company)
      state.invoices.unshift(created)
      return send(response, 201, created)
    }
    const index = state.invoices.findIndex((item) => item.id === itemId)
    const current = state.invoices[index]
    if (!current) return problem(response, 404, 'not_found')
    if (action === 'pdf') {
      response.writeHead(200, {
        'Content-Type': 'application/pdf',
        'Content-Disposition': `attachment; filename="${current.number || 'entwurf'}.pdf"`,
      })
      return void response.end('%PDF-1.7\n% mock\n')
    }
    if (action === 'issue') {
      const { revision } = await read(request)
      if (revision !== current.revision) return problem(response, 409, 'draft_changed')
      const errors: Schemas['FieldError'][] = []
      if (!company.tax_number && !company.vat_id)
        errors.push({ field: 'seller.tax_number', code: 'required' })
      if (!current.service_date_from) errors.push({ field: 'service_period', code: 'required' })
      if (errors.length) return problem(response, 400, 'validation_failed', errors)
      Object.assign(current, { state: 'issued', number: 'RE-20260001', issue_date: '2026-03-04' })
      state.series = [{ year: 2026, last_number: 1, issued_count: 1, next_number: 'RE-20260002' }]
      return send(response, 200, current)
    }
    if (method === 'DELETE') {
      state.invoices.splice(index, 1)
      return send(response, 204)
    }
    if (method === 'PUT') {
      const { revision, ...input } = await read(request)
      if (revision !== current.revision) return problem(response, 409, 'draft_changed')
      state.invoices[index] = invoice(input, company, current)
    }
    return send(response, 200, state.invoices[index])
  }
  return problem(response, 404, 'not_found')
}).listen(port, '127.0.0.1')
