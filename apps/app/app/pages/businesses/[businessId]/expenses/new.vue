<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The receipt is in the address, so that a reload keeps it.
const { t } = useI18n()
const localePath = useLocalePath()
const route = useRoute()
const businessId = useBusinessId().value
useHead({ title: () => t('expenses.book') })

const receiptId = ref(String(route.query.receipt ?? ''))
// A bank transaction that paid is in the address too.
const transactionId = computed(() => String(route.query.transaction ?? ''))
const bank = useBankTransactionQuery(businessId, transactionId)
const transaction = computed(() => bank.data.value?.transaction)
const bankReady = computed(() => !transactionId.value || bank.status.value !== 'pending')
const business = useBusinessQuery(businessId)

const { status, error, retry } = useCombinedState(business)
// A file that cannot be read still becomes an expense, so its failure does not fail the page.
const received = useReceivedEInvoiceQuery(businessId, receiptId)
const initialized = ref(false)
watchEffect(() => {
  if (!route.query.receipt || received.status.value !== 'pending') initialized.value = true
})
const failed = computed(() => (transactionId.value ? bank.error.value : null))
const writes = computed(() => canWrite(business.data.value?.role))
</script>

<template>
  <ViewFrame
    :title="t('expenses.book')"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/expenses`), label: t('nav.expenses') }"
    @retry="retry"
  >
    <template #document
      ><ReceiptPanel v-model="receiptId" :business-id="businessId" :editable="writes"
    /></template>
    <ProblemAlert :error="failed" />
    <ReceivedInvoice v-if="received.data.value" :received="received.data.value" />
    <ExpenseForm
      v-if="
        writes &&
        business.data.value &&
        (!route.query.receipt || initialized || received.status.value !== 'pending') &&
        bankReady &&
        !failed
      "
      :key="transactionId"
      :transaction="transaction"
      :proposal="received.data.value?.proposal"
      :business="business.data.value"
      :receipt-id="receiptId"
      :initial-receipt="String(route.query.receipt ?? '')"
    />
    <p v-else-if="!writes" class="text-muted-foreground">{{ t('states.readOnly') }}</p>
  </ViewFrame>
</template>
