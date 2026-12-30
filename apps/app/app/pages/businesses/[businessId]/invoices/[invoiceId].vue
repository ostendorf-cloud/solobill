<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Ban, Download, FileCode, PencilLine } from '@lucide/vue'

const { t } = useI18n()
const localePath = useLocalePath()
const route = useRoute()
const businessId = useBusinessId().value
const invoiceId = String((route.params as Record<string, unknown>).invoiceId)

const business = useBusinessQuery(businessId)
const query = useInvoiceQuery(businessId, invoiceId)
const customers = useCustomersQuery(businessId)
const { status, error, retry } = useCombinedState(business, query, customers)
const invoice = computed(() => query.data.value)
const writes = computed(() => canWrite(business.data.value?.role))
const editable = computed(() => writes.value && invoice.value?.state === 'draft')
// A superseded document is corrected through the newest one, and a canceled invoice not at all.
const followable = computed(
  () =>
    writes.value &&
    invoice.value?.state === 'issued' &&
    !invoice.value.superseded_by &&
    !invoice.value.cancellation,
)
const invoicePath = (id: string) => localePath(`/businesses/${businessId}/invoices/${id}`)

const title = computed(() => {
  const document = invoice.value
  if (!document) return t('invoices.title')
  const issued = document.state === 'issued'
  const number = document.number
  if (document.cancellation)
    return issued ? t('cancellations.issuedTitle', { number }) : t('cancellations.draftTitle')
  if (document.type === 'correction')
    return issued ? t('corrections.issuedTitle', { number }) : t('corrections.draftTitle')
  return issued ? t('invoices.issuedTitle', { number }) : t('invoices.draftTitle')
})
useHead({ title })

const download = usePdfDownload()
const { followInvoice } = useMutations()
const { busy, failure, run } = useAction()
const pdf = () =>
  run(() => download(businessId, invoiceId, invoice.value?.number || t('invoices.draftFileName')))
const downloadXrechnung = useXrechnungDownload()
const xrechnung = () => run(() => downloadXrechnung(businessId, invoiceId, invoice.value!.number))
const follow = (action: 'correct' | 'cancel') =>
  run(async () => {
    const created = await followInvoice(businessId, invoiceId, action)
    await navigateTo(invoicePath(created.id))
  })

// A new form starts when the person loads the draft again.
const generation = ref(0)
async function reload() {
  await query.refetch()
  generation.value++
}
</script>

<template>
  <ViewFrame
    :framed-form="editable"
    :title="title"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/invoices`), label: t('nav.invoices') }"
    @retry="retry"
  >
    <template v-if="invoice && !editable" #actions>
      <UiButton class="h-auto max-w-full whitespace-normal max-md:min-h-11" :disabled="busy" @click="pdf">
        <Download aria-hidden="true" />
        {{ invoice.state === 'issued' ? t('invoices.download') : t('invoices.preview') }}
      </UiButton>
      <UiButton
        v-if="invoice.state === 'issued' && invoice.e_invoice?.xrechnung.available"
        variant="outline"
        class="h-auto max-w-full whitespace-normal max-md:min-h-11"
        :disabled="busy"
        @click="xrechnung"
      >
        <FileCode aria-hidden="true" />
        {{ t('eInvoice.download') }}
      </UiButton>
      <template v-if="followable">
        <UiButton
          variant="outline"
          class="h-auto max-w-full whitespace-normal max-md:min-h-11"
          :disabled="busy"
          @click="follow('correct')"
        >
          <PencilLine aria-hidden="true" />
          {{ t('corrections.start') }}
        </UiButton>
        <UiButton
          variant="outline"
          class="h-auto max-w-full whitespace-normal max-md:min-h-11"
          :disabled="busy"
          @click="follow('cancel')"
        >
          <Ban aria-hidden="true" />
          {{ t('cancellations.start') }}
        </UiButton>
      </template>
    </template>
    <template v-if="invoice?.state === 'issued'" #document
      ><DocumentViewer :business-id="businessId" :invoice-id="invoiceId"
    /></template>
    <template v-if="invoice && business.data.value">
      <UiBadge v-if="invoice.imported" variant="outline" class="self-start">{{
        t('badge.imported')
      }}</UiBadge>
      <div v-if="invoice.corrects || invoice.superseded_by || invoice.source_quote">
        <DocumentLink
          v-if="invoice.superseded_by"
          :to="invoicePath(invoice.superseded_by.id)"
          :text="t('invoices.supersededBy', { number: invoice.superseded_by.number })"
        />
        <DocumentLink
          v-if="invoice.corrects"
          :to="invoicePath(invoice.corrects.id)"
          :text="t('invoices.corrects', { number: invoice.corrects.number })"
        />
        <DocumentLink
          v-if="invoice.source_quote"
          :to="localePath(`/businesses/${businessId}/quotes/${invoice.source_quote.id}`)"
          :text="t('invoices.fromQuote', { number: invoice.source_quote.number })"
        />
      </div>
      <InvoiceForm
        v-if="editable"
        :key="generation"
        :business="business.data.value"
        :customers="customers.data.value ?? []"
        :invoice="invoice"
        @reload="reload"
      />
      <template v-else>
        <ProblemAlert :error="failure" />
        <p v-if="invoice.state === 'issued'" class="text-sm text-muted-foreground">
          {{ invoice.imported ? t('invoices.imported') : t('invoices.frozen') }}
        </p>
        <InvoiceView :invoice="invoice" />
      </template>
    </template>
    <template
      v-if="
        invoice &&
        business.data.value &&
        !editable &&
        ((writes && invoice.state === 'issued') || invoice.settlement)
      "
      #aside
    >
      <DocumentMail
        v-if="writes && invoice.state === 'issued'"
        :key="invoiceId"
        :business-id="businessId"
        :document-id="invoiceId"
        kind="invoice"
      />
      <InvoicePayments
        v-if="invoice.settlement"
        :key="invoice.id"
        :business="business.data.value"
        :invoice="invoice"
      />
    </template>
  </ViewFrame>
</template>
