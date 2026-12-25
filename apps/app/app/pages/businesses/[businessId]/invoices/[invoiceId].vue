<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Download } from '@lucide/vue'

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

const title = computed(() => {
  if (!invoice.value) return t('invoices.title')
  return invoice.value.state === 'issued'
    ? t('invoices.issuedTitle', { number: invoice.value.number })
    : t('invoices.draftTitle')
})
useHead({ title })

const download = usePdfDownload()
const { busy, failure, run } = useAction()
const pdf = () =>
  run(() => download(businessId, invoiceId, invoice.value?.number || t('invoices.draftFileName')))

// A new form starts when the person loads the draft again.
const generation = ref(0)
async function reload() {
  await query.refetch()
  generation.value++
}
</script>

<template>
  <ViewFrame
    :title="title"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/invoices`), label: t('nav.invoices') }"
    @retry="retry"
  >
    <template v-if="invoice && !editable" #actions>
      <UiButton class="max-md:h-11" :disabled="busy" @click="pdf">
        <Download aria-hidden="true" />
        {{ invoice.state === 'issued' ? t('invoices.download') : t('invoices.preview') }}
      </UiButton>
    </template>
    <template v-if="invoice && business.data.value">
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
          {{ t('invoices.frozen') }}
        </p>
        <InvoiceView :invoice="invoice" />
      </template>
    </template>
  </ViewFrame>
</template>
