// SPDX-License-Identifier: Elastic-2.0

/**
 * Downloads a receipt. Like a PDF it is read with the session cookie and saved from memory, so that
 * a failure shows in the app.
 */
export function useReceiptDownload() {
  const { $api } = useNuxtApp()

  return async function download(businessId: string, receiptId: string) {
    const { data, response } = await $api.GET('/v1/businesses/{business_id}/receipts/{receipt_id}/content', {
      params: { path: { business_id: businessId, receipt_id: receiptId } },
      parseAs: 'blob',
    })
    // Without a readable header the browser adds no extension; the type of the file names one.
    const content = data as unknown as Blob
    const extension = content.type.split('/')[1]?.replace('jpeg', 'jpg') ?? 'bin'
    const disposition = response.headers.get('Content-Disposition')
    saveFile(content, pdfFileName(disposition, 'receipt').replace(/^receipt\.pdf$/, `receipt.${extension}`))
  }
}
