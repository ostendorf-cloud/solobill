// SPDX-License-Identifier: Elastic-2.0

/**
 * Downloads the PDF of an invoice or of a quote. It is read with the session cookie and saved from
 * memory, so that a failure shows in the app instead of as a page of the API.
 */
export function usePdfDownload(kind: 'invoices' | 'quotes' = 'invoices') {
  const { $api } = useNuxtApp()

  return async function download(businessId: string, documentId: string, fallbackName: string) {
    const { data, response } =
      kind === 'invoices'
        ? await $api.GET('/v1/businesses/{business_id}/invoices/{invoice_id}/pdf', {
            params: { path: { business_id: businessId, invoice_id: documentId } },
            parseAs: 'blob',
          })
        : await $api.GET('/v1/businesses/{business_id}/quotes/{quote_id}/pdf', {
            params: { path: { business_id: businessId, quote_id: documentId } },
            parseAs: 'blob',
          })
    const url = URL.createObjectURL(data as unknown as Blob)
    const link = document.createElement('a')
    link.href = url
    link.download = pdfFileName(response.headers.get('Content-Disposition'), fallbackName)
    document.body.append(link)
    link.click()
    link.remove()
    // The download starts after the click returns.
    setTimeout(() => URL.revokeObjectURL(url), 60_000)
  }
}
