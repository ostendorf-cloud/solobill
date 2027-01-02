// SPDX-License-Identifier: Elastic-2.0

import { useInfiniteQuery, useQuery } from '@pinia/colada'
import type { Overview } from '@solobill/api-client'
import type { MaybeRefOrGetter } from 'vue'

// Every server read of the app. The first part of each key is a root that the mutations invalidate.

/** The body of a successful answer. The client throws for every failure. */
export function body<T>(result: { data?: T }): T {
  if (result.data === undefined) throw new Error('The API answered without a body')
  return result.data
}

/** Reads every page of a list. A sole trader has few enough rows to show them at once. */
async function all<T>(page: (cursor: string | undefined) => Promise<{ items: T[]; next_cursor: string }>) {
  const items: T[] = []
  let cursor: string | undefined
  do {
    const result = await page(cursor)
    items.push(...result.items)
    cursor = result.next_cursor || undefined
  } while (cursor)
  return items
}

const query = (cursor: string | undefined) => ({ limit: 200, ...(cursor ? { cursor } : {}) })

export function useBusinessesQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['businesses'],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(await $api.GET('/v1/businesses', { params: { query: query(cursor) }, signal })),
      ),
  })
}

/**
 * How the business stands, with the first tasks. The menu and the overview read it, so both show the
 * same counts. The server compares the whole business for each page, so more tasks load on request.
 */
export function useOverviewQuery(businessId: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useInfiniteQuery<Overview, Error, string>({
    key: () => ['overview', toValue(businessId)],
    enabled: () => toValue(businessId) !== '',
    initialPageParam: '',
    getNextPageParam: (last) => last.next_cursor || null,
    query: async ({ pageParam, signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/overview', {
          params: { path: { business_id: toValue(businessId) }, query: query(pageParam) },
          signal,
        }),
      ),
  })
}

export function useTermsQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['terms', businessId],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/payment-terms', {
          params: { path: { business_id: businessId } },
          signal,
        }),
      ),
  })
}

export function useBusinessQuery(businessId: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['business', toValue(businessId)],
    enabled: () => toValue(businessId) !== '',
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}', {
          params: { path: { business_id: toValue(businessId) } },
          signal,
        }),
      ),
  })
}

export function useMembersQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['members', businessId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/members', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useInvitationsQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['invitations', businessId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/invitations', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useVatPeriodsQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['vat', businessId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/vat-regime-periods', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useNumberSeriesQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['series', businessId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/number-series', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useCustomersQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['customers', businessId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/customers', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useCustomerQuery(businessId: string, customerId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['customer', businessId, customerId],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/customers/{customer_id}', {
          params: { path: { business_id: businessId, customer_id: customerId } },
          signal,
        }),
      ),
  })
}

export function useInvoicesQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['invoices', businessId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/invoices', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useInvoiceQuery(businessId: string, invoiceId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['invoice', businessId, invoiceId],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/invoices/{invoice_id}', {
          params: { path: { business_id: businessId, invoice_id: invoiceId } },
          signal,
        }),
      ),
  })
}

export function useQuotesQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['quotes', businessId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/quotes', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useQuoteQuery(businessId: string, quoteId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['quote', businessId, quoteId],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/quotes/{quote_id}', {
          params: { path: { business_id: businessId, quote_id: quoteId } },
          signal,
        }),
      ),
  })
}

export function useMoneyAccountsQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['moneyAccounts', businessId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/money-accounts', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function usePaymentsQuery(businessId: string, invoiceId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['payments', businessId, invoiceId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/invoices/{invoice_id}/payments', {
            params: { path: { business_id: businessId, invoice_id: invoiceId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useWriteOffsQuery(businessId: string, invoiceId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['writeOffs', businessId, invoiceId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/invoices/{invoice_id}/write-offs', {
            params: { path: { business_id: businessId, invoice_id: invoiceId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useOtherIncomeQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['otherIncome', businessId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/other-income', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useExpensesQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['expenses', businessId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/expenses', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useFileStoreQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['fileStore'],
    query: async ({ signal }) => body(await $api.GET('/v1/file-store', { signal })),
  })
}

/** The unbooked receipts. They are read only while the file store is ready. */
export function useOpenReceiptsQuery(businessId: string, ready: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['receipts', businessId, 'open'],
    enabled: () => toValue(ready),
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/receipts', {
            params: { path: { business_id: businessId }, query: { ...query(cursor), booked: false } },
            signal,
          }),
        ),
      ),
  })
}

export function useReceiptQuery(businessId: string, receiptId: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['receipts', businessId, toValue(receiptId)],
    enabled: () => !!toValue(receiptId),
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/receipts/{receipt_id}', {
          params: { path: { business_id: businessId, receipt_id: toValue(receiptId) } },
          signal,
        }),
      ),
  })
}

/** What the e-invoice in the file of a receipt says, and the expense it proposes. */
export function useReceivedEInvoiceQuery(businessId: string, receiptId: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['receipts', businessId, toValue(receiptId), 'e-invoice'],
    enabled: () => !!toValue(receiptId),
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/receipts/{receipt_id}/e-invoice', {
          params: { path: { business_id: businessId, receipt_id: toValue(receiptId) } },
          signal,
        }),
      ),
  })
}

/**
 * The logo as a data URL, which the Content-Security-Policy lets an image show. It is read while
 * the business has one and the file store is ready.
 */
export function useLogoQuery(
  businessId: string,
  hash: MaybeRefOrGetter<string>,
  ready: MaybeRefOrGetter<boolean>,
) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['logo', businessId, toValue(hash)],
    enabled: () => toValue(ready) && toValue(hash) !== '',
    query: async ({ signal }) => {
      const { data } = await $api.GET('/v1/businesses/{business_id}/logo', {
        params: { path: { business_id: businessId } },
        parseAs: 'blob',
        signal,
      })
      const content = data as unknown as Blob
      return new Promise<string>((resolve, reject) => {
        const reader = new FileReader()
        reader.onload = () => resolve(String(reader.result))
        reader.onerror = () => reject(reader.error)
        reader.readAsDataURL(content)
      })
    },
  })
}

export function useAssetsQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['assets', businessId],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/assets', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useAssetQuery(businessId: string, assetId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['asset', businessId, assetId],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/assets/{asset_id}', {
          params: { path: { business_id: businessId, asset_id: assetId } },
          signal,
        }),
      ),
  })
}

/** The purchases without an entry, or the ones of one expense. */
export function useAssetPurchasesQuery(businessId: string, bookingId: MaybeRefOrGetter<string> = '') {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['assetPurchases', businessId, toValue(bookingId)],
    query: ({ signal }) =>
      all(async (cursor) => {
        const booking = toValue(bookingId)
        return body(
          await $api.GET('/v1/businesses/{business_id}/asset-purchases', {
            params: {
              path: { business_id: businessId },
              query: { ...query(cursor), ...(booking ? { booking_id: booking } : {}) },
            },
            signal,
          }),
        )
      }),
  })
}

export function useDepreciationQuery(businessId: string, year: MaybeRefOrGetter<number>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['depreciation', businessId, toValue(year)],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/depreciation/{year}', {
          params: { path: { business_id: businessId, year: toValue(year) } },
          signal,
        }),
      ),
  })
}

/** A year of a business. Bookings of other views change it, so each mount reads it again. */
const taxYear = (businessId: string, year: MaybeRefOrGetter<number>) => ({
  path: { business_id: businessId, year: toValue(year) },
})

export function useAssetScheduleQuery(businessId: string, year: MaybeRefOrGetter<number>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax-year', businessId, toValue(year), 'assets'],
    refetchOnMount: 'always',
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/tax-years/{year}/asset-schedule', {
          params: taxYear(businessId, year),
          signal,
        }),
      ),
  })
}

export function useStatementQuery(businessId: string, year: MaybeRefOrGetter<number>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax-year', businessId, toValue(year), 'statement'],
    enabled: () => !!toValue(year),
    refetchOnMount: 'always',
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/tax-years/{year}/income-surplus-statement', {
          params: taxYear(businessId, year),
          signal,
        }),
      ),
  })
}

export function useTaxYearEntriesQuery(
  businessId: string,
  year: MaybeRefOrGetter<number>,
  category: MaybeRefOrGetter<string>,
) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax-year', businessId, toValue(year), 'entries', toValue(category)],
    refetchOnMount: 'always',
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/tax-years/{year}/entries', {
            params: {
              ...taxYear(businessId, year),
              query: { category: toValue(category), ...query(cursor) },
            },
            signal,
          }),
        ),
      ),
  })
}

export function useTurnOfYearQuery(businessId: string, year: MaybeRefOrGetter<number>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax-year', businessId, toValue(year), 'turn'],
    enabled: () => !!toValue(year),
    refetchOnMount: 'always',
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/tax-years/{year}/turn-of-year-entries', {
            params: { ...taxYear(businessId, year), query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useManualAmountsQuery(businessId: string, year: MaybeRefOrGetter<number>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax-year', businessId, toValue(year), 'manual'],
    refetchOnMount: 'always',
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/tax-years/{year}/manual-amounts', {
            params: { ...taxYear(businessId, year), query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useClosingCheckQuery(businessId: string, year: MaybeRefOrGetter<number>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax-year', businessId, toValue(year), 'check'],
    refetchOnMount: 'always',
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/tax-years/{year}/closing-check', {
          params: taxYear(businessId, year),
          signal,
        }),
      ),
  })
}

export function useClosingsQuery(businessId: string, year: MaybeRefOrGetter<number>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax-year', businessId, toValue(year), 'closings'],
    refetchOnMount: 'always',
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/tax-years/{year}/closings', {
            params: { ...taxYear(businessId, year), query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

/** The imports of bank files, the newest first. */
export function useBankImportsQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['bank', businessId, 'imports'],
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/bank-imports', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useBankTransactionsQuery(
  businessId: string,
  state?: 'open',
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: state ? ['bank', businessId, 'transactions', state] : ['bank', businessId, 'transactions'],
    enabled: () => toValue(enabled),
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/bank-transactions', {
            params: { path: { business_id: businessId }, query: { ...query(cursor), state } },
            signal,
          }),
        ),
      ),
  })
}

/** A transaction with its bookings and suggestions. An empty id reads nothing. */
export function useBankTransactionQuery(businessId: string, transactionId: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['bank', businessId, 'transaction', toValue(transactionId)],
    enabled: () => toValue(transactionId) !== '',
    // Other views change invoices and bookings, which the suggestions are made from.
    refetchOnMount: 'always',
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/bank-transactions/{bank_transaction_id}', {
          params: { path: { business_id: businessId, bank_transaction_id: toValue(transactionId) } },
          signal,
        }),
      ),
  })
}

/** Every receipt, to choose the one of an expense. It is read only while the person chooses. */
export function useAllReceiptsQuery(businessId: string, choosing: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['receipts', businessId, 'all'],
    enabled: () => toValue(choosing),
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/receipts', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

/** Whether the bank connection is on, and the application of the business. */
export function useBankSetupQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['bankConnection', businessId, 'setup'],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/bank-application', {
          params: { path: { business_id: businessId } },
          signal,
        }),
      ),
  })
}

/** The connections to banks. They are read only while the connection is on. */
export function useBankConnectionsQuery(businessId: string, enabled: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['bankConnection', businessId, 'connections'],
    enabled: () => toValue(enabled),
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/bank-connections', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

/** The banks of a country, for an owner. */
export function useBanksQuery(businessId: string, country: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['banks', businessId, toValue(country)],
    enabled: () => toValue(country) !== '',
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/banks', {
            params: {
              path: { business_id: businessId },
              query: { ...query(cursor), country: toValue(country) },
            },
            signal,
          }),
        ),
      ),
  })
}

/** Whether this installation sends notifications: its key, or null. */
export function usePushConfigQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['push', 'config'],
    query: async ({ signal }) => body(await $api.GET('/v1/push/config', { signal })),
  })
}

export function useDataImportsQuery(businessId: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['data-imports', businessId],
    refetchOnMount: 'always',
    query: ({ signal }) =>
      all(async (cursor) =>
        body(
          await $api.GET('/v1/businesses/{business_id}/data-imports', {
            params: { path: { business_id: businessId }, query: query(cursor) },
            signal,
          }),
        ),
      ),
  })
}

export function useFiledFiguresQuery(businessId: string, year: MaybeRefOrGetter<number>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax-year', businessId, toValue(year), 'filed'],
    refetchOnMount: 'always',
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/tax-years/{year}/filed-figures', {
          params: taxYear(businessId, year),
          signal,
        }),
      ),
  })
}

/** Only this account's metadata for the selected business enters the query cache. */
export function useBusinessTokens(businessId: string) {
  const { $api } = useNuxtApp()
  const session = useSessionStore()
  return useQuery({
    key: () => ['tokens', businessId, session.me?.id ?? null],
    query: async ({ signal }) => {
      const keys = await all(async (cursor) =>
        body(
          await $api.GET('/v1/accounts/current/api-keys', {
            params: { query: { limit: 64, ...(cursor ? { cursor } : {}) } },
            signal,
          }),
        ),
      )
      return keys.filter((key) => tokenRight(key.scope, businessId) !== undefined)
    },
  })
}

export function useBookingQuery(businessId: string, id: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['booking', businessId, id],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/businesses/{business_id}/bookings/{booking_id}', {
          params: { path: { business_id: businessId, booking_id: id } },
          signal,
        }),
      ),
  })
}
