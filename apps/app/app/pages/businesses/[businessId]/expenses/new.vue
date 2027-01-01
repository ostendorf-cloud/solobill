<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The receipt is in the address, so that a reload keeps it.
const { t } = useI18n()
const localePath = useLocalePath()
const route = useRoute()
const businessId = useBusinessId().value
useHead({ title: () => t('expenses.book') })

const router = useRouter()
const receiptId = computed({
  get: () => String(route.query.receipt ?? ''),
  set: (receipt) => {
    void router.replace({ query: { ...route.query, receipt: receipt || undefined } })
  },
})
const metadata = useReceiptQuery(businessId, receiptId)
const form = useTemplateRef('form')
// A bank transaction that paid is in the address too.
const transactionId = computed(() => String(route.query.transaction ?? ''))
const bank = useBankTransactionQuery(businessId, transactionId)
const transaction = computed(() => bank.data.value?.transaction)
const bankReady = computed(() => !transactionId.value || bank.status.value !== 'pending')
const business = useBusinessQuery(businessId)

const { status, error, retry } = useCombinedState(business)
// A file that cannot be read still becomes an expense, so its failure does not fail the page.
const received = useReceivedEInvoiceQuery(businessId, receiptId)
const failed = computed(() => (transactionId.value ? bank.error.value : null))
const writes = computed(() => canWrite(business.data.value?.role))
</script>

<template>
  <ViewFrame
    equal-columns
    one-action
    :title="t('expenses.book')"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/expenses`), label: t('nav.expenses') }"
    @retry="retry"
  >
    <template v-if="writes && !form?.saved" #actions>
      <UiButton v-if="receiptId" as-child variant="outline" class="max-md:min-h-11"
        ><NuxtLink :to="localePath('/businesses/' + businessId + '/expenses')">{{
          t('expenses.defer')
        }}</NuxtLink></UiButton
      >
      <UiButton form="expense" type="submit" class="max-md:min-h-11" :disabled="!form?.canSubmit">{{
        t('expenses.book')
      }}</UiButton>
    </template>
    <template #document
      ><ReceiptPanel
        v-model="receiptId"
        expense
        :received="received.data.value"
        :business-id="businessId"
        :editable="writes"
    /></template>
    <ProblemAlert :error="failed" />
    <ReceivedNotice v-if="received.data.value && !form?.saved" :received="received.data.value" />

    <ExpenseForm
      v-if="writes && business.data.value && bankReady && !failed"
      :key="transactionId"
      ref="form"
      :invoice="received.data.value?.invoice"
      :retain-until="metadata.data.value?.retain_until"
      :transaction="transaction"
      :proposal="received.data.value?.proposal"
      :business="business.data.value"
      :receipt-id="receiptId"
    />
    <p v-else-if="!writes" class="text-muted-foreground">{{ t('states.readOnly') }}</p>
  </ViewFrame>
</template>
