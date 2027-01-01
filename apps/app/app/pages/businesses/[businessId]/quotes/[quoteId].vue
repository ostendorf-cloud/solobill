<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Download, FileText } from '@lucide/vue'

const { t } = useI18n()
const localePath = useLocalePath()
const route = useRoute()
const businessId = useBusinessId().value
const quoteId = String((route.params as Record<string, unknown>).quoteId)

const business = useBusinessQuery(businessId)
const query = useQuoteQuery(businessId, quoteId)
const customers = useCustomersQuery(businessId)
const { status, error, retry } = useCombinedState(business, query, customers)
const quote = computed(() => query.data.value)
const writes = computed(() => canWrite(business.data.value?.role))
const editable = computed(() => writes.value && quote.value?.state === 'draft')
const invoicePath = (id: string) => localePath(`/businesses/${businessId}/invoices/${id}`)

const title = computed(() => {
  if (!quote.value) return t('quotes.title')
  return quote.value.state === 'issued'
    ? t('quotes.issuedTitle', { number: quote.value.number })
    : t('quotes.draftTitle')
})
useHead({ title })

const download = usePdfDownload('quotes')
const { convertQuote } = useMutations()
const { busy, failure, run } = useAction()
const pdf = () => run(() => download(businessId, quoteId, quote.value?.number || t('quotes.draftFileName')))
const convert = () =>
  run(async () => {
    const created = await convertQuote(businessId, quoteId)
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
    :editor="editable"
    :title="title"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/quotes`), label: t('nav.quotes') }"
    @retry="retry"
  >
    <template v-if="editable" #actions><div id="draft-actions" /></template>
    <template v-else-if="quote" #actions>
      <UiButton class="max-md:h-11" :disabled="busy" @click="pdf">
        <Download aria-hidden="true" />
        {{ quote.state === 'issued' ? t('invoices.download') : t('invoices.preview') }}
      </UiButton>
      <UiButton
        v-if="
          writes &&
          quote.state === 'issued' &&
          (!quote.imported || quote.imported_quote_status === 'accepted')
        "
        variant="outline"
        class="max-md:h-11"
        :disabled="busy"
        @click="convert"
      >
        <FileText aria-hidden="true" />
        {{ t('quotes.convert') }}
      </UiButton>
    </template>
    <template v-if="quote && business.data.value">
      <QuoteForm
        v-if="editable"
        :key="generation"
        :business="business.data.value"
        :customers="customers.data.value ?? []"
        :quote="quote"
        @reload="reload"
      />
      <template v-else>
        <ProblemAlert :error="failure" />
        <p v-if="quote.imported_quote_status">
          {{ t('badge.imported') }} · {{ t(`pdfImport.${quote.imported_quote_status}`) }}
        </p>
        <p v-if="quote.state === 'issued'" class="text-sm text-muted-foreground">{{ t('quotes.frozen') }}</p>
        <div v-if="quote.invoices.length > 0">
          <DocumentLink
            v-for="invoice in quote.invoices"
            :key="invoice.id"
            :to="invoicePath(invoice.id)"
            :text="
              invoice.number ? t('quotes.invoice', { number: invoice.number }) : t('quotes.invoiceDraft')
            "
          />
        </div>
        <QuoteView :quote="quote" />
      </template>
    </template>
    <template v-if="quote && business.data.value && !editable && writes && quote.state === 'issued'" #aside>
      <DocumentMail
        v-if="writes && quote.state === 'issued'"
        :key="quoteId"
        :business-id="businessId"
        :document-id="quoteId"
        kind="quote"
      />
    </template>
  </ViewFrame>
</template>
