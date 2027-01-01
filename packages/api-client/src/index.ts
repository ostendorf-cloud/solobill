// SPDX-License-Identifier: Elastic-2.0

import createClient, { type Middleware } from 'openapi-fetch'
import type { components, paths } from './schema'

export type { components, paths }
export type Schemas = components['schemas']
export type Problem = Schemas['Problem']
export type ErrorCode = Problem['code']
export type FieldError = Schemas['FieldError']
export type FieldErrorCode = FieldError['code']
export type Me = Schemas['Me']
export type Profile = Schemas['Profile']
export type Business = Schemas['Business']
export type BusinessInput = Schemas['BusinessInput']
export type BusinessCreate = Schemas['BusinessCreate']
export type Role = NonNullable<Business['role']>
export type Member = Schemas['Member']
export type Invitation = Schemas['Invitation']
export type VatRegimePeriod = Schemas['VatRegimePeriod']
export type VatRegimePeriodInput = Schemas['VatRegimePeriodInput']
export type VatRegime = VatRegimePeriod['regime']
export type NumberSeries = Schemas['NumberSeries']
export type Customer = Schemas['Customer']
export type CustomerInput = Schemas['CustomerInput']
export type Invoice = Schemas['Invoice']
export type DataImport = Schemas['DataImport']
export type DataImportReport = Schemas['DataImportReport']
export type DataImportProblem = Schemas['DataImportProblem']
export type FiledFigures = Schemas['FiledFigures']
export type FiledComparisonRow = Schemas['FiledComparisonRow']
export type FiledFiguresInput = Schemas['FiledFiguresInput']
export type InvoiceSummary = Schemas['InvoiceSummary']
export type Overview = Schemas['Overview']
export type OverviewTask = Schemas['OverviewTask']
export type InvoiceInput = Schemas['InvoiceInput']
export type InvoiceState = Invoice['state']
export type LineInput = Schemas['LineInput']
export type Totals = Schemas['Totals']
export type Discount = Schemas['Discount']
export type DocumentReference = Schemas['DocumentReference']
export type Quote = Schemas['Quote']
export type QuoteSummary = Schemas['QuoteSummary']
export type QuoteInput = Schemas['QuoteInput']
export type Settlement = Schemas['Settlement']
export type SettlementStatus = NonNullable<Settlement['status']>
export type MoneyAccount = Schemas['MoneyAccount']
export type MoneyAccountInput = Schemas['MoneyAccountInput']
export type MoneyAccountType = MoneyAccount['type']
export type Booking = Schemas['Booking']
export type PaymentInput = Schemas['PaymentInput']
export type OtherIncomeInput = Schemas['OtherIncomeInput']
export type IncomeCategory = OtherIncomeInput['category']
export type WriteOff = Schemas['WriteOff']
export type Receipt = Schemas['Receipt']
export type FileStore = Schemas['FileStore']
export type FileStoreState = FileStore['state']
export type ExpenseInput = Schemas['ExpenseInput']
export type ExpenseLineInput = Schemas['ExpenseLineInput']
export type ExpenseCategory = ExpenseLineInput['category']
export type Asset = Schemas['Asset']
export type AssetDetail = Schemas['AssetDetail']
export type AssetInput = Schemas['AssetInput']
export type AssetDisposalInput = Schemas['AssetDisposalInput']
export type AssetPurchase = Schemas['AssetPurchase']
export type AssetGroup = Asset['asset_group']
export type DepreciationMethod = Asset['method']
export type DisposalKind = AssetDisposalInput['kind']
export type DepreciationYear = Schemas['DepreciationYear']
export type Bank = Schemas['Bank']
export type BankApplication = Schemas['BankApplication']
export type BankApplicationInput = Schemas['BankApplicationInput']
export type BankApplicationSetup = Schemas['BankApplicationSetup']
export type BankConnection = Schemas['BankConnection']
export type BankConnectionInput = Schemas['BankConnectionInput']
export type BankConnectionAccount = Schemas['BankConnectionAccount']
export type BankAccountAssignment = Schemas['BankAccountAssignment']
export type BankImport = Schemas['BankImport']
export type BankTransaction = Schemas['BankTransaction']
export type BankTransactionDetail = Schemas['BankTransactionDetail']
export type BankSuggestion = Schemas['BankSuggestion']
export type BankMark = BankTransaction['mark']
export type TaxCase = Invoice['tax_case']
export type EInvoiceFormats = NonNullable<Invoice['e_invoice']>
export type ReceivedEInvoice = Schemas['ReceivedEInvoice']
export type ExpenseProposal = Schemas['ExpenseProposal']
export type TaxYearRow = Schemas['TaxYearRow']
export type TaxYearFigures = Schemas['TaxYearFigures']
export type IncomeSurplusStatement = Schemas['IncomeSurplusStatement']
export type AssetSchedule = Schemas['AssetSchedule']
export type AssetScheduleFigures = Schemas['AssetScheduleFigures']
export type AssetScheduleRow = Schemas['AssetScheduleRow']
export type TaxYearEntry = Schemas['TaxYearEntry']
export type TurnOfYearEntry = Schemas['TurnOfYearEntry']
export type ManualAmount = Schemas['ManualAmount']
export type ManualAmountInput = Schemas['ManualAmountInput']
export type ManualAmountKey = ManualAmount['key']
export type ClosingCheck = Schemas['ClosingCheck']
export type ClosingBlocker = ClosingCheck['blockers'][number]
export type ClosingWarning = ClosingCheck['warnings'][number]
export type TaxYearClosing = Schemas['TaxYearClosing']
export type Unit = LineInput['unit']
export type Language = Customer['language']

// The values of the enums of the contract. `satisfies` fails the type check when one is wrong.
export const roles = ['owner', 'member', 'read_only'] as const satisfies readonly Role[]
export const vatRegimes = ['standard', 'kleinunternehmer'] as const satisfies readonly VatRegime[]
export const units = [
  'piece',
  'hour',
  'day',
  'month',
  'kilometer',
  'flat_rate',
] as const satisfies readonly Unit[]
export const languages = ['de-DE', 'en-US'] as const satisfies readonly Language[]
export const taxCases = [
  'domestic',
  'reverse_charge',
  'eu_service',
  'third_country_service',
  'exempt',
] as const satisfies readonly TaxCase[]
export const invoiceStates = ['draft', 'issued'] as const satisfies readonly InvoiceState[]
export const fieldErrorCodes = [
  'required',
  'invalid',
  'not_printable',
] as const satisfies readonly FieldErrorCode[]

export const settlementStatuses = [
  'open',
  'partly_paid',
  'paid',
  'overdue',
  'written_off',
  'refund_due',
] as const satisfies readonly SettlementStatus[]
export const moneyAccountTypes = ['bank', 'cash', 'other'] as const satisfies readonly MoneyAccountType[]
export const incomeCategories = [
  'small_business_income',
  'taxable_income',
  'tax_free_income',
  'vat_refund',
  'asset_sale',
] as const satisfies readonly IncomeCategory[]

export const expenseCategories = [
  'goods',
  'external_services',
  'staff',
  'rent',
  'double_household',
  'other_property_costs',
  'telecommunication',
  'travel',
  'training',
  'legal_and_tax_advice',
  'equipment_leasing',
  'maintenance',
  'fees_and_insurance',
  'it_costs',
  'work_equipment',
  'waste_disposal',
  'packaging_and_transport',
  'advertising',
  'interest_on_assets',
  'other_interest',
  'vat_payment',
  'other_expenses',
  'gifts_non_deductible',
  'gifts_deductible',
  'meals_non_deductible',
  'meals_deductible',
  'home_office_non_deductible',
  'home_office_deductible',
  'other_limited_non_deductible',
  'other_limited_deductible',
  'car_leasing',
  'car_taxes_and_insurance',
  'other_travel_costs',
  'asset_purchase',
] as const satisfies readonly ExpenseCategory[]
export const assetGroups = [
  'intangible',
  'vehicle',
  'office_equipment',
  'other_movable',
] as const satisfies readonly AssetGroup[]
export const depreciationMethods = [
  'linear',
  'degressive',
  'low_value',
  'pool',
  'one_year',
] as const satisfies readonly DepreciationMethod[]
export const disposalKinds = ['sale', 'loss', 'withdrawal'] as const satisfies readonly DisposalKind[]
export const fileStoreStates = [
  'ready',
  'not_configured',
  'unreachable',
  'no_versioning',
  'no_object_lock',
] as const satisfies readonly FileStoreState[]

export const manualAmountKeys = [
  'private_car_use',
  'other_withdrawals',
  'withdrawal_vat',
  'meal_allowances',
  'home_office_lump_sum',
  'home_office_day_rate',
  'private_vehicle_trips',
  'commute_costs',
  'commute_allowance',
] as const satisfies readonly ManualAmountKey[]

/** Error thrown for every answer that is not successful. Carries the status and, when the API sent one, the problem. */
export class ApiError extends Error {
  readonly status: number
  readonly problem: Problem | Schemas['AccountProblem'] | null
  /** The seconds after which the API takes the request again, or null when it named none. */
  readonly retryAfter: number | null

  /** The stable name of the error, or null when the API sent no problem. */
  get code(): ErrorCode | Schemas['AccountProblem']['code'] | null {
    return this.problem?.code ?? null
  }

  /** The fields the API named, empty when it named none. */
  get fields(): FieldError[] {
    return this.problem && 'errors' in this.problem ? (this.problem.errors ?? []) : []
  }

  constructor(
    status: number,
    message: string,
    problem: ApiError['problem'],
    retryAfter: number | null = null,
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.problem = problem
    this.retryAfter = retryAfter
  }
}

function isProblem(value: unknown): value is Problem {
  if (typeof value !== 'object' || value === null) return false
  const v = value as Record<string, unknown>
  return typeof v.title === 'string' && typeof v.status === 'number'
}

function isAccountProblem(value: unknown): value is Schemas['AccountProblem'] {
  if (typeof value !== 'object' || value === null) return false
  const v = value as Record<string, unknown>
  return typeof v.status === 'number' && typeof v.code === 'string' && typeof v.detail === 'string'
}

/** Maps a failed response body to a typed error. A body that is no problem keeps only the status. */
export function toApiError(status: number, body: unknown, retryAfter: string | null = null): ApiError {
  const seconds = retryAfter && /^\d+$/.test(retryAfter) ? Number(retryAfter) : null
  if (isProblem(body)) return new ApiError(status, body.title, body, seconds)
  if (isAccountProblem(body)) return new ApiError(status, body.detail, body, seconds)
  return new ApiError(status, `Request failed with status ${status}`, null, seconds)
}

export interface ClientOptions {
  /** The name of the cookie with the token that every write repeats. */
  csrfCookie: string
  /** Replaces the global `fetch`, for tests. */
  fetch?: typeof fetch
  /** Replaces the cookies of the page, for tests. */
  cookies?: () => string
  /** Called for an answer that says the session is missing. */
  onUnauthenticated?: () => void
}

/** The value of a cookie in the text of `document.cookie`. */
export function cookieValue(cookies: string, name: string): string | undefined {
  return cookies
    .split(';')
    .map((part) => part.trim())
    .find((part) => part.startsWith(`${name}=`))
    ?.slice(name.length + 1)
}

/**
 * Builds the client of the API, which answers below `/v1` on the origin of the page. A write carries
 * the CSRF token, read from the cookie each time because a new session brings a new one. The client
 * throws an `ApiError` for every answer that is not successful.
 */
export function createApiClient(options: ClientOptions) {
  const client = createClient<paths>({
    baseUrl: globalThis.location?.origin ?? '',
    credentials: 'same-origin',
    ...(options.fetch ? { fetch: options.fetch } : {}),
  })
  const guard: Middleware = {
    onRequest({ request }) {
      if (request.method === 'GET' || request.method === 'HEAD') return undefined
      const token = cookieValue((options.cookies ?? (() => document.cookie))(), options.csrfCookie)
      if (token) request.headers.set('X-CSRF-Token', token)
      return request
    },
    async onResponse({ response }) {
      if (response.ok) return undefined
      if (response.status === 401) options.onUnauthenticated?.()
      let body: unknown = null
      try {
        body = await response.clone().json()
      } catch {
        body = null
      }
      throw toApiError(response.status, body, response.headers.get('Retry-After'))
    },
  }
  client.use(guard)
  return client
}

export type ApiClient = ReturnType<typeof createApiClient>
