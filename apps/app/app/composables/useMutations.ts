// SPDX-License-Identifier: Elastic-2.0

import { useQueryCache } from '@pinia/colada'
import type {
  BusinessCreate,
  BusinessInput,
  CustomerInput,
  Invoice,
  InvoiceInput,
  Role,
  VatRegimePeriodInput,
} from '@solobill/api-client'

// Every write of the app. A write puts its answer into the cache or invalidates the lists.
export function useMutations() {
  const { $api } = useNuxtApp()
  const cache = useQueryCache()
  const refresh = (...roots: string[]) =>
    Promise.all(roots.map((root) => cache.invalidateQueries({ key: [root] })))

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
    await refresh('businesses', 'series')
    return saved
  }

  async function addVatPeriod(businessId: string, input: VatRegimePeriodInput) {
    await $api.POST('/v1/businesses/{business_id}/vat-regime-periods', {
      params: { path: { business_id: businessId } },
      body: input,
    })
    await refresh('vat', 'business', 'businesses')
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
    await refresh('customers', 'invoices')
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
    await refresh('invoices')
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
    await refresh('invoices')
  }

  async function issueInvoice(businessId: string, invoiceId: string, revision: number) {
    const issued = body(
      await $api.POST('/v1/businesses/{business_id}/invoices/{invoice_id}/issue', {
        params: { path: { business_id: businessId, invoice_id: invoiceId } },
        body: { revision },
      }),
    )
    await refresh('series', 'business')
    return storeInvoice(businessId, issued)
  }

  return {
    createBusiness,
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
  }
}
