<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The receipt is in the address, so that a reload keeps it.
const { t } = useI18n()
const localePath = useLocalePath()
const route = useRoute()
const businessId = useBusinessId().value
useHead({ title: () => t('expenses.book') })

const receiptId = computed(() => String(route.query.receipt ?? ''))
const business = useBusinessQuery(businessId)
const receipt = useReceiptQuery(businessId, receiptId)
const { status, error, retry } = useCombinedState(business, receipt)
// A file that cannot be read still becomes an expense, so its failure does not fail the page.
const received = useReceivedEInvoiceQuery(businessId, receiptId)
const writes = computed(() => canWrite(business.data.value?.role))

const download = useReceiptDownload()
const { busy, failure, run } = useAction()
const save = () => run(() => download(businessId, receiptId.value))
</script>

<template>
  <ViewFrame
    :title="t('expenses.book')"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/expenses`), label: t('nav.expenses') }"
    @retry="retry"
  >
    <template v-if="receipt.data.value">
      <div class="flex max-w-2xl flex-wrap items-center justify-between gap-3 rounded-lg border bg-card p-4">
        <span class="min-w-0 font-medium break-all">{{
          receipt.data.value.name || t('receipts.unnamed')
        }}</span>
        <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="save">
          {{ t('receipts.download') }}
        </UiButton>
      </div>
      <ProblemAlert :error="failure" />
    </template>
    <ReceivedInvoice v-if="received.data.value" :received="received.data.value" />
    <ExpenseForm
      v-if="writes && business.data.value && receipt.data.value && received.status.value !== 'pending'"
      :key="receiptId"
      :proposal="received.data.value?.proposal"
      :business="business.data.value"
      :receipt="receipt.data.value"
    />
    <p v-else-if="!writes" class="text-muted-foreground">{{ t('states.readOnly') }}</p>
  </ViewFrame>
</template>
