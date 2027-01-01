// SPDX-License-Identifier: Elastic-2.0

import type { Invoice } from '@solobill/api-client'

/** What a person can do with a document, for its page and for the panel of the list. */
export function useInvoiceActions(
  businessId: string,
  invoiceId: string,
  invoice: () => Invoice | undefined,
  writes: () => boolean,
) {
  const { t } = useI18n()
  const localePath = useLocalePath()
  const download = usePdfDownload()
  const downloadXrechnung = useXrechnungDownload()
  const { followInvoice } = useMutations()
  const { busy, failure, run } = useAction()

  const path = (id: string) => localePath(`/businesses/${businessId}/invoices/${id}`)
  const title = computed(() => {
    const document = invoice()
    if (!document) return t('invoices.title')
    const issued = document.state === 'issued'
    const number = document.number
    if (document.cancellation)
      return issued ? t('cancellations.issuedTitle', { number }) : t('cancellations.draftTitle')
    if (document.type === 'correction')
      return issued ? t('corrections.issuedTitle', { number }) : t('corrections.draftTitle')
    return issued ? t('invoices.issuedTitle', { number }) : t('invoices.draftTitle')
  })
  const editable = computed(() => writes() && invoice()?.state === 'draft')
  // A superseded document is corrected through the newest one, and a canceled invoice not at all.
  const followable = computed(() => {
    const document = invoice()
    return writes() && document?.state === 'issued' && !document.superseded_by && !document.cancellation
  })

  const pdf = () =>
    run(() => download(businessId, invoiceId, invoice()?.number || t('invoices.draftFileName')))
  const xrechnung = () => run(() => downloadXrechnung(businessId, invoiceId, invoice()!.number))
  const follow = (action: 'correct' | 'cancel') =>
    run(async () => {
      const created = await followInvoice(businessId, invoiceId, action)
      await navigateTo(path(created.id))
    })

  return { busy, failure, path, title, editable, followable, pdf, xrechnung, follow }
}
