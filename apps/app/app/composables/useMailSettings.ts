// SPDX-License-Identifier: Elastic-2.0

import { useQueryCache } from '@pinia/colada'
import type { Schemas } from '@solobill/api-client'

// Explicit reads always fetch the latest data. Forms edit copies outside the query cache.
export function useMailRead() {
  const cache = useQueryCache()
  return async <T>(key: string[], query: () => Promise<T>) => {
    const state = await cache.fetch(cache.ensure({ key, query }))
    if (state.status !== 'success') throw state.error
    return structuredClone(state.data)
  }
}

export function useMailSettings(business_id: string) {
  const { $api } = useNuxtApp()
  const read = useMailRead()
  const params = { path: { business_id } }
  const url = '/v1/businesses/{business_id}/mail-settings'
  const templates = '/v1/businesses/{business_id}/mail-templates/{kind}/{locale}'
  function template(kind: 'invoice' | 'quote', locale: 'de-DE' | 'en-US') {
    const params = { path: { business_id, kind, locale } }
    return {
      get: () =>
        read(['mail-template', business_id, kind, locale], async () =>
          body(await $api.GET(templates, { params })),
        ),
      save: async (input: Schemas['MailTemplate']) =>
        body(await $api.PUT(templates, { params, body: input })),
      preview: async (input: Schemas['MailTemplate']) =>
        body(
          await $api.POST('/v1/businesses/{business_id}/mail-templates/{kind}/{locale}/preview', {
            params,
            body: input,
          }),
        ),
    }
  }
  return {
    template,
    get: () => read(['mail-settings', business_id], async () => body(await $api.GET(url, { params }))),
    save: async (input: Schemas['MailSetup']) => body(await $api.PUT(url, { params, body: input })),
    test: async () => body(await $api.POST('/v1/businesses/{business_id}/mail-settings/test', { params })),
  }
}
