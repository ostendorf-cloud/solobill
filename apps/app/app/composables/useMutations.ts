// SPDX-License-Identifier: Elastic-2.0

import { useIdentityConfirmation, type ProviderResume } from '#ui/accounts'
import { createApiClient } from '@solobill/api-client'
import { useQueryCache } from '@pinia/colada'
import type {
  AssetDetail,
  AssetDisposalInput,
  AssetInput,
  BankAccountAssignment,
  BankApplicationInput,
  BankConnectionInput,
  BankMark,
  Schemas,
  BusinessCreate,
  BusinessInput,
  CustomerInput,
  ExpenseInput,
  FiledFiguresInput,
  Invoice,
  InvoiceInput,
  ManualAmountInput,
  MoneyAccountInput,
  OtherIncomeInput,
  PaymentInput,
  Quote,
  QuoteInput,
  Role,
  VatRegimePeriodInput,
} from '@solobill/api-client'

/** An upload is a multipart body with one part "file". The types of the contract know it as text. */
const upload = (file: File) => ({
  body: { file: file as unknown as string },
  bodySerializer: () => {
    const form = new FormData()
    form.append('file', file)
    return form
  },
})

// Every write of the app. A write puts its answer into the cache or invalidates the lists.
export function useMutations() {
  const { $api } = useNuxtApp()
  const cache = useQueryCache()
  const refresh = (...roots: string[]) =>
    Promise.all(roots.map((root) => cache.invalidateQueries({ key: [root] })))

  async function saveTerms(businessId: string, change: Schemas['PaymentTermsInput']) {
    const saved = body(
      await $api.PUT('/v1/businesses/{business_id}/payment-terms', {
        params: { path: { business_id: businessId } },
        body: change,
      }),
    )
    cache.setQueryData(['terms', businessId], saved)
    await refresh('customers', 'customer')
    return saved
  }
  async function createBusiness(input: BusinessCreate) {
    const created = body(await $api.POST('/v1/businesses', { body: input }))
    await refresh('businesses')
    return created
  }

  async function updateBusiness(businessId: string, input: BusinessInput) {
    const saved = body(
      await $api.PUT('/v1/businesses/{business_id}', {
        params: { path: { business_id: businessId } },
        body: input,
      }),
    )
    cache.setQueryData(['business', businessId], saved)
    await refresh('businesses', 'series', 'overview')
    return saved
  }

  async function addVatPeriod(businessId: string, input: VatRegimePeriodInput) {
    await $api.POST('/v1/businesses/{business_id}/vat-regime-periods', {
      params: { path: { business_id: businessId } },
      body: input,
    })
    // Saved drafts say which regime their next save applies.
    await refresh('vat', 'business', 'businesses', 'invoice', 'quote')
  }

  async function setNumberSeries(businessId: string, year: number, lastNumber: number) {
    await $api.PUT('/v1/businesses/{business_id}/number-series/{year}', {
      params: { path: { business_id: businessId, year } },
      body: { last_number: lastNumber },
    })
    await refresh('series')
  }

  async function changeRole(businessId: string, userId: string, role: Role) {
    await $api.PUT('/v1/businesses/{business_id}/members/{user_id}', {
      params: { path: { business_id: businessId, user_id: userId } },
      body: { role },
    })
    await refresh('members', 'business', 'businesses')
  }

  async function removeMember(businessId: string, userId: string) {
    await $api.DELETE('/v1/businesses/{business_id}/members/{user_id}', {
      params: { path: { business_id: businessId, user_id: userId } },
    })
  }

  async function invite(businessId: string, email: string, role: Role) {
    await $api.POST('/v1/businesses/{business_id}/invitations', {
      params: { path: { business_id: businessId } },
      body: { email, role },
    })
    await refresh('invitations')
  }

  async function revokeInvitation(businessId: string, invitationId: string) {
    await $api.POST('/v1/businesses/{business_id}/invitations/{invitation_id}/revoke', {
      params: { path: { business_id: businessId, invitation_id: invitationId } },
    })
    await refresh('invitations')
  }

  async function saveCustomer(businessId: string, customerId: string | null, input: CustomerInput) {
    const saved = body(
      customerId === null
        ? await $api.POST('/v1/businesses/{business_id}/customers', {
            params: { path: { business_id: businessId } },
            body: input,
          })
        : await $api.PUT('/v1/businesses/{business_id}/customers/{customer_id}', {
            params: { path: { business_id: businessId, customer_id: customerId } },
            body: input,
          }),
    )
    cache.setQueryData(['customer', businessId, saved.id], saved)
    await refresh('customers', 'invoices', 'quotes', 'overview')
    return saved
  }

  async function setArchived(businessId: string, customerId: string, archived: boolean) {
    const params = { params: { path: { business_id: businessId, customer_id: customerId } } }
    const saved = body(
      archived
        ? await $api.POST('/v1/businesses/{business_id}/customers/{customer_id}/archive', params)
        : await $api.POST('/v1/businesses/{business_id}/customers/{customer_id}/unarchive', params),
    )
    cache.setQueryData(['customer', businessId, customerId], saved)
    await refresh('customers')
    return saved
  }

  async function storeInvoice(businessId: string, invoice: Invoice) {
    cache.setQueryData(['invoice', businessId, invoice.id], invoice)
    // A quote lists its invoices.
    await refresh('invoices', 'quote', 'overview')
    return invoice
  }

  async function createInvoice(businessId: string, input: InvoiceInput) {
    const created = body(
      await $api.POST('/v1/businesses/{business_id}/invoices', {
        params: { path: { business_id: businessId } },
        body: input,
      }),
    )
    return storeInvoice(businessId, created)
  }

  async function updateInvoice(businessId: string, invoiceId: string, input: InvoiceInput, revision: number) {
    const saved = body(
      await $api.PUT('/v1/businesses/{business_id}/invoices/{invoice_id}', {
        params: { path: { business_id: businessId, invoice_id: invoiceId } },
        body: { ...input, revision },
      }),
    )
    return storeInvoice(businessId, saved)
  }

  async function deleteInvoice(businessId: string, invoiceId: string) {
    await $api.DELETE('/v1/businesses/{business_id}/invoices/{invoice_id}', {
      params: { path: { business_id: businessId, invoice_id: invoiceId } },
    })
    await refresh('invoices', 'quote', 'overview')
  }

  async function issueInvoice(businessId: string, invoiceId: string, revision: number) {
    const issued = body(
      await $api.POST('/v1/businesses/{business_id}/invoices/{invoice_id}/issue', {
        params: { path: { business_id: businessId, invoice_id: invoiceId } },
        body: { revision },
      }),
    )
    // A correction also changes what the documents before it say.
    await refresh('series', 'business', 'invoice')
    return storeInvoice(businessId, issued)
  }

  /** Starts the draft of a correction or of a cancellation of an issued document. */
  async function followInvoice(businessId: string, invoiceId: string, action: 'correct' | 'cancel') {
    const params = { params: { path: { business_id: businessId, invoice_id: invoiceId } } }
    const created = body(
      action === 'correct'
        ? await $api.POST('/v1/businesses/{business_id}/invoices/{invoice_id}/correct', params)
        : await $api.POST('/v1/businesses/{business_id}/invoices/{invoice_id}/cancel', params),
    )
    return storeInvoice(businessId, created)
  }

  async function storeQuote(businessId: string, quote: Quote) {
    cache.setQueryData(['quote', businessId, quote.id], quote)
    await refresh('quotes')
    return quote
  }

  async function createQuote(businessId: string, input: QuoteInput) {
    const created = body(
      await $api.POST('/v1/businesses/{business_id}/quotes', {
        params: { path: { business_id: businessId } },
        body: input,
      }),
    )
    if (!('id' in created)) throw new Error('Expected a quote for a session')
    return storeQuote(businessId, created)
  }

  async function updateQuote(businessId: string, quoteId: string, input: QuoteInput, revision: number) {
    const saved = body(
      await $api.PUT('/v1/businesses/{business_id}/quotes/{quote_id}', {
        params: { path: { business_id: businessId, quote_id: quoteId } },
        body: { ...input, revision },
      }),
    )
    return storeQuote(businessId, saved)
  }

  async function deleteQuote(businessId: string, quoteId: string) {
    await $api.DELETE('/v1/businesses/{business_id}/quotes/{quote_id}', {
      params: { path: { business_id: businessId, quote_id: quoteId } },
    })
    await refresh('quotes')
  }

  async function issueQuote(businessId: string, quoteId: string, revision: number) {
    const issued = body(
      await $api.POST('/v1/businesses/{business_id}/quotes/{quote_id}/issue', {
        params: { path: { business_id: businessId, quote_id: quoteId } },
        body: { revision },
      }),
    )
    await refresh('business')
    return storeQuote(businessId, issued)
  }

  async function convertQuote(businessId: string, quoteId: string) {
    const created = body(
      await $api.POST('/v1/businesses/{business_id}/quotes/{quote_id}/convert', {
        params: { path: { business_id: businessId, quote_id: quoteId } },
      }),
    )
    return storeInvoice(businessId, created)
  }

  async function saveMoneyAccount(businessId: string, accountId: string | null, input: MoneyAccountInput) {
    if (accountId === null)
      await $api.POST('/v1/businesses/{business_id}/money-accounts', {
        params: { path: { business_id: businessId } },
        body: input,
      })
    else
      await $api.PUT('/v1/businesses/{business_id}/money-accounts/{money_account_id}', {
        params: { path: { business_id: businessId, money_account_id: accountId } },
        body: input,
      })
    await refresh('moneyAccounts')
  }

  async function setMoneyAccountArchived(businessId: string, accountId: string, archived: boolean) {
    const params = { params: { path: { business_id: businessId, money_account_id: accountId } } }
    if (archived)
      await $api.POST('/v1/businesses/{business_id}/money-accounts/{money_account_id}/archive', params)
    else await $api.POST('/v1/businesses/{business_id}/money-accounts/{money_account_id}/unarchive', params)
    await refresh('moneyAccounts')
  }

  // What is paid and open changes with every booking and write-off.
  // So do unbooked receipts and the year-end checks.
  const booked = () =>
    refresh(
      'invoice',
      'invoices',
      'payments',
      'writeOffs',
      'booking',
      'tax-year',
      'otherIncome',
      'expenses',
      'receipts',
      'assetPurchases',
      'bank',
      'overview',
    )

  async function uploadReceipt(businessId: string, file: File) {
    const created = body(
      await $api.POST('/v1/businesses/{business_id}/receipts', {
        params: { path: { business_id: businessId } },
        ...upload(file),
      }),
    )
    await refresh('receipts')
    return created
  }

  async function recordExpense(businessId: string, input: ExpenseInput) {
    const created = body(
      await $api.POST('/v1/businesses/{business_id}/expenses', {
        params: { path: { business_id: businessId } },
        body: input,
      }),
    )
    await booked()
    return created
  }

  // An entry of the register changes the purchases without one and the figures of every year.
  async function storeAsset(businessId: string, detail: AssetDetail) {
    cache.setQueryData(['asset', businessId, detail.asset.id], detail)
    await refresh('assets', 'assetPurchases', 'depreciation')
    // The schedule of a pool changes with its other entries.
    await cache.invalidateQueries({ key: ['asset', businessId] })
    return detail
  }

  async function createAsset(businessId: string, input: AssetInput) {
    const created = body(
      await $api.POST('/v1/businesses/{business_id}/assets', {
        params: { path: { business_id: businessId } },
        body: input,
      }),
    )
    return storeAsset(businessId, created)
  }

  async function reverseAsset(businessId: string, assetId: string) {
    const params = { params: { path: { business_id: businessId, asset_id: assetId } } }
    const saved = body(await $api.POST('/v1/businesses/{business_id}/assets/{asset_id}/reverse', params))
    return storeAsset(businessId, saved)
  }

  async function disposeAsset(businessId: string, assetId: string, input: AssetDisposalInput) {
    const saved = body(
      await $api.POST('/v1/businesses/{business_id}/assets/{asset_id}/dispose', {
        params: { path: { business_id: businessId, asset_id: assetId } },
        body: input,
      }),
    )
    return storeAsset(businessId, saved)
  }

  async function reverseAssetDisposal(businessId: string, assetId: string) {
    const params = { params: { path: { business_id: businessId, asset_id: assetId } } }
    const saved = body(
      await $api.POST('/v1/businesses/{business_id}/assets/{asset_id}/reverse-disposal', params),
    )
    return storeAsset(businessId, saved)
  }

  async function setLogo(businessId: string, file: File) {
    const saved = body(
      await $api.PUT('/v1/businesses/{business_id}/logo', {
        params: { path: { business_id: businessId } },
        ...upload(file),
      }),
    )
    cache.setQueryData(['business', businessId], saved)
  }

  async function removeLogo(businessId: string) {
    await $api.DELETE('/v1/businesses/{business_id}/logo', {
      params: { path: { business_id: businessId } },
    })
    await refresh('business')
  }

  async function recordPayment(businessId: string, invoiceId: string, input: PaymentInput) {
    await $api.POST('/v1/businesses/{business_id}/invoices/{invoice_id}/payments', {
      params: { path: { business_id: businessId, invoice_id: invoiceId } },
      body: input,
    })
    await booked()
  }

  async function setBookingReceipt(businessId: string, id: string, receipt: string) {
    await $api.PUT('/v1/businesses/{business_id}/bookings/{booking_id}/receipt', {
      params: { path: { business_id: businessId, booking_id: id } },
      body: { receipt_id: receipt || null },
    })
    await booked()
  }
  async function recordOtherIncome(businessId: string, input: OtherIncomeInput) {
    await $api.POST('/v1/businesses/{business_id}/other-income', {
      params: { path: { business_id: businessId } },
      body: input,
    })
    await booked()
  }

  async function reverseBooking(businessId: string, bookingId: string) {
    await $api.POST('/v1/businesses/{business_id}/bookings/{booking_id}/reverse', {
      params: { path: { business_id: businessId, booking_id: bookingId } },
    })
    await booked()
  }

  async function writeOffInvoice(businessId: string, invoiceId: string, amount: number, reason: string) {
    try {
      await $api.POST('/v1/businesses/{business_id}/invoices/{invoice_id}/write-offs', {
        params: { path: { business_id: businessId, invoice_id: invoiceId } },
        body: { amount_cents: amount, reason },
      })
    } finally {
      // Also after a refusal: the open amount may be another one by now.
      await booked()
    }
  }

  async function reverseWriteOff(businessId: string, writeOffId: string) {
    await $api.POST('/v1/businesses/{business_id}/write-offs/{write_off_id}/reverse', {
      params: { path: { business_id: businessId, write_off_id: writeOffId } },
    })
    await booked()
  }

  /** A write of a year changes its statement, its check and its history. A failed one too. */
  async function changeTaxYear(write: () => Promise<unknown>) {
    try {
      await write()
    } finally {
      await refresh('tax-year', 'overview')
    }
  }

  function recordManualAmount(businessId: string, year: number, input: ManualAmountInput) {
    return changeTaxYear(() =>
      $api.POST('/v1/businesses/{business_id}/tax-years/{year}/manual-amounts', {
        params: { path: { business_id: businessId, year } },
        body: input,
      }),
    )
  }

  function assignTaxYear(businessId: string, bookingId: string, year: number) {
    return changeTaxYear(() =>
      $api.POST('/v1/businesses/{business_id}/bookings/{booking_id}/assign-tax-year', {
        params: { path: { business_id: businessId, booking_id: bookingId } },
        body: { tax_year: year },
      }),
    )
  }

  function closeTaxYear(businessId: string, year: number, figuresSha256: string, note: string) {
    return changeTaxYear(() =>
      $api.POST('/v1/businesses/{business_id}/tax-years/{year}/close', {
        params: { path: { business_id: businessId, year } },
        body: { figures_sha256: figuresSha256, note },
      }),
    )
  }

  function reopenTaxYear(businessId: string, year: number, reason: string) {
    return changeTaxYear(() =>
      $api.POST('/v1/businesses/{business_id}/tax-years/{year}/reopen', {
        params: { path: { business_id: businessId, year } },
        body: { reason },
      }),
    )
  }

  function recordFiledFigures(businessId: string, year: number, input: FiledFiguresInput) {
    return changeTaxYear(() =>
      $api.POST('/v1/businesses/{business_id}/tax-years/{year}/filed-figures', {
        params: { path: { business_id: businessId, year } },
        body: input,
      }),
    )
  }

  function pdfRequest(
    businessId: string,
    source: 'lexoffice' | 'papierkram',
    files: File[],
    lists: File[],
    documents?: Schemas['PdfReview'][],
  ) {
    const review = JSON.stringify(documents ?? [])
    return {
      params: { path: { business_id: businessId } },
      body: { source, files: files.map((f) => f.name), review },
      bodySerializer: () => {
        const form = new FormData()
        form.append('source', source)
        for (const file of files) form.append('files', file)
        for (const file of lists) form.append('lists', file)
        if (documents) form.append('review', review)
        return form
      },
    }
  }
  async function previewPdfs(...args: Parameters<typeof pdfRequest>) {
    return body(
      await $api.POST('/v1/businesses/{business_id}/data-imports/pdfs/preview', pdfRequest(...args)),
    )
  }
  async function checkPdfs(...args: Parameters<typeof pdfRequest>) {
    return body(await $api.POST('/v1/businesses/{business_id}/data-imports/pdfs/check', pdfRequest(...args)))
  }
  async function commitPdfs(...args: Parameters<typeof pdfRequest>) {
    try {
      return body(
        await $api.POST('/v1/businesses/{business_id}/data-imports/pdfs/commit', pdfRequest(...args)),
      )
    } finally {
      await cache.invalidateQueries()
    }
  }

  async function checkDataImport(businessId: string, file: File) {
    return body(
      await $api.POST('/v1/businesses/{business_id}/data-imports/check', {
        params: { path: { business_id: businessId } },
        ...upload(file),
      }),
    )
  }

  // An import writes into nearly everything. The lists are read again also after a failure: a lost
  // connection does not say whether the import is there.
  async function importData(businessId: string, file: File) {
    try {
      return body(
        await $api.POST('/v1/businesses/{business_id}/data-imports', {
          params: { path: { business_id: businessId } },
          ...upload(file),
        }),
      )
    } finally {
      await cache.invalidateQueries()
    }
  }

  async function importBankFile(businessId: string, accountId: string, file: File) {
    const created = body(
      await $api.POST('/v1/businesses/{business_id}/money-accounts/{money_account_id}/bank-imports', {
        params: { path: { business_id: businessId, money_account_id: accountId } },
        ...upload(file),
      }),
    )
    await refresh('bank', 'invoices', 'overview')
    return created
  }

  /** A write of the bank connection. Also after a refusal: it may look different by now. */
  async function changeConnection<T>(write: () => Promise<T>) {
    try {
      return await write()
    } finally {
      await refresh('bankConnection')
    }
  }

  const ofBusiness = (businessId: string) => ({ params: { path: { business_id: businessId } } })
  const ofConnection = (businessId: string, id: string) => ({
    params: { path: { business_id: businessId, bank_connection_id: id } },
  })

  function addBankApplication(businessId: string, input: BankApplicationInput) {
    return changeConnection(() =>
      $api.POST('/v1/businesses/{business_id}/bank-application', {
        ...ofBusiness(businessId),
        body: input,
      }),
    )
  }

  function removeBankApplication(businessId: string) {
    return changeConnection(() =>
      $api.DELETE('/v1/businesses/{business_id}/bank-application', ofBusiness(businessId)),
    )
  }

  function addBankConnection(businessId: string, input: BankConnectionInput) {
    return changeConnection(async () =>
      body(
        await $api.POST('/v1/businesses/{business_id}/bank-connections', {
          ...ofBusiness(businessId),
          body: input,
        }),
      ),
    )
  }

  async function authorizeBankConnection(businessId: string, id: string, locale: 'en-US' | 'de-DE') {
    return body(
      await $api.POST('/v1/businesses/{business_id}/bank-connections/{bank_connection_id}/authorize', {
        ...ofConnection(businessId, id),
        body: { locale },
      }),
    ).url
  }

  function removeBankConnection(businessId: string, id: string) {
    return changeConnection(() =>
      $api.DELETE(
        '/v1/businesses/{business_id}/bank-connections/{bank_connection_id}',
        ofConnection(businessId, id),
      ),
    )
  }

  function assignBankAccounts(businessId: string, id: string, accounts: BankAccountAssignment[]) {
    return changeConnection(() =>
      $api.PUT('/v1/businesses/{business_id}/bank-connections/{bank_connection_id}/accounts', {
        ...ofConnection(businessId, id),
        body: { accounts },
      }),
    )
  }

  function syncBankConnection(businessId: string, id: string) {
    return changeConnection(() =>
      $api.POST(
        '/v1/businesses/{business_id}/bank-connections/{bank_connection_id}/sync',
        ofConnection(businessId, id),
      ),
    )
  }

  /** A write of a transaction. Also after a refusal: the transaction may be another one by now. */
  async function changeBank(write: () => Promise<unknown>) {
    try {
      await write()
    } finally {
      await refresh('bank', 'invoices', 'overview')
    }
  }

  function markBankTransaction(businessId: string, transactionId: string, mark: BankMark) {
    return changeBank(() =>
      $api.POST('/v1/businesses/{business_id}/bank-transactions/{bank_transaction_id}/mark', {
        params: { path: { business_id: businessId, bank_transaction_id: transactionId } },
        body: { mark },
      }),
    )
  }

  function matchBooking(businessId: string, bookingId: string, transactionId: string) {
    return changeBank(() =>
      $api.POST('/v1/businesses/{business_id}/bookings/{booking_id}/match', {
        params: { path: { business_id: businessId, booking_id: bookingId } },
        body: { bank_transaction_id: transactionId },
      }),
    )
  }

  function unmatchBooking(businessId: string, bookingId: string) {
    return changeBank(() =>
      $api.POST('/v1/businesses/{business_id}/bookings/{booking_id}/unmatch', {
        params: { path: { business_id: businessId, booking_id: bookingId } },
      }),
    )
  }

  return {
    addBankApplication,
    removeBankApplication,
    addBankConnection,
    authorizeBankConnection,
    removeBankConnection,
    assignBankAccounts,
    syncBankConnection,
    importBankFile,
    markBankTransaction,
    matchBooking,
    unmatchBooking,
    recordManualAmount,
    assignTaxYear,
    closeTaxYear,
    reopenTaxYear,
    recordFiledFigures,
    previewPdfs,
    checkPdfs,
    commitPdfs,
    checkDataImport,
    importData,
    uploadReceipt,
    recordExpense,
    createAsset,
    reverseAsset,
    disposeAsset,
    reverseAssetDisposal,
    setLogo,
    removeLogo,
    saveMoneyAccount,
    setMoneyAccountArchived,
    recordPayment,
    recordOtherIncome,
    setBookingReceipt,
    reverseBooking,
    writeOffInvoice,
    reverseWriteOff,
    createBusiness,
    saveTerms,
    updateBusiness,
    addVatPeriod,
    setNumberSeries,
    changeRole,
    removeMember,
    invite,
    revokeInvitation,
    saveCustomer,
    setArchived,
    createInvoice,
    updateInvoice,
    deleteInvoice,
    issueInvoice,
    followInvoice,
    createQuote,
    updateQuote,
    deleteQuote,
    issueQuote,
    convertQuote,
  }
}

/** Keep the grant in the open dialog only. Refresh metadata independently of the one-time response. */
export function useKeyMutations(businessId: string, resume?: ProviderResume) {
  const { $api, $accounts } = useNuxtApp()
  const cache = useQueryCache()
  const controller = new AbortController()
  onScopeDispose(() => controller.abort())
  const header = { Origin: location.origin }
  const refresh = () => cache.invalidateQueries({ key: ['tokens', businessId] })
  const { state, run } = useIdentityConfirmation($accounts, { operation: 'create_api_key', resume })
  // The server can request an authenticator code with a 401 while the session is still valid.
  const client = createApiClient({ csrfCookie: $accounts.csrfCookie })
  async function grant(name: string, right: string, expiry: string) {
    try {
      const result = await run(
        async (proof) =>
          body(
            await client.POST('/v1/accounts/current/api-keys', {
              params: { header },
              signal: controller.signal,
              body: {
                name,
                scope: 'business-' + right + ':' + businessId,
                ...(expiry ? { expires_at: expiry } : {}),
                ...proof,
              },
            }),
          ),
        { input: { business: businessId, name, right, expiry } },
      )
      void refresh()
      return result.secret
    } catch (error) {
      if (error instanceof Error && 'code' in error && error.code === 'canceled') return ''
      if (error instanceof Error && 'status' in error && error.status === 401) await $api.GET('/v1/me')
      throw error
    }
  }
  async function revoke(id: string) {
    await $api.DELETE('/v1/accounts/current/api-keys/{id}', { params: { path: { id }, header } })
    await refresh()
  }
  return { state, grant, revoke }
}
