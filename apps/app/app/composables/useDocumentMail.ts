// SPDX-License-Identifier: Elastic-2.0

import type { Schemas } from '@solobill/api-client'

export function useDocumentMail(business_id: string, kind: 'invoice' | 'quote', id: string) {
  const { $api } = useNuxtApp()
  const invoice = { business_id, invoice_id: id }
  const quote = { business_id, quote_id: id }
  return {
    async preview() {
      return kind === 'invoice'
        ? body(
            await $api.GET('/v1/businesses/{business_id}/invoices/{invoice_id}/mail-preview', {
              params: { path: invoice },
            }),
          )
        : body(
            await $api.GET('/v1/businesses/{business_id}/quotes/{quote_id}/mail-preview', {
              params: { path: quote },
            }),
          )
    },
    async history(cursor?: string) {
      const query = cursor ? { cursor } : {}
      return kind === 'invoice'
        ? body(
            await $api.GET('/v1/businesses/{business_id}/invoices/{invoice_id}/mail-attempts', {
              params: { path: invoice, query },
            }),
          )
        : body(
            await $api.GET('/v1/businesses/{business_id}/quotes/{quote_id}/mail-attempts', {
              params: { path: quote, query },
            }),
          )
    },
    async submit(input: Schemas['MailSubmission']) {
      return kind === 'invoice'
        ? body(
            await $api.POST('/v1/businesses/{business_id}/invoices/{invoice_id}/mail-attempts', {
              params: { path: invoice },
              body: input,
            }),
          )
        : body(
            await $api.POST('/v1/businesses/{business_id}/quotes/{quote_id}/mail-attempts', {
              params: { path: quote },
              body: input,
            }),
          )
    },
  }
}
