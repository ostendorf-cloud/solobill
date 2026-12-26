// SPDX-License-Identifier: Elastic-2.0

/** Downloads the XRechnung of an issued invoice, read and saved like its PDF. */
export function useXrechnungDownload() {
  const { $api } = useNuxtApp()

  return async function download(businessId: string, invoiceId: string, number: string) {
    const { data, response } = await $api.GET(
      '/v1/businesses/{business_id}/invoices/{invoice_id}/xrechnung',
      { params: { path: { business_id: businessId, invoice_id: invoiceId } }, parseAs: 'blob' },
    )
    const disposition = response.headers.get('Content-Disposition')
    saveFile(data as unknown as Blob, pdfFileName(disposition, number, 'xml'))
  }
}
