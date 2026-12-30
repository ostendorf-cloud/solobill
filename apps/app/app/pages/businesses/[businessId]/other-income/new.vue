<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const businessId = useBusinessId().value
const { t } = useI18n()
const localePath = useLocalePath()
const route = useRoute()
const receipt = ref(String(route.query.receipt ?? ''))
const transaction = String(route.query.transaction ?? '')
const business = useBusinessQuery(businessId)
const bank = useBankTransactionQuery(businessId, transaction)
const { status, error, retry } = useCombinedState(...(transaction ? [business, bank] : [business]))
const writes = computed(() => canWrite(business.data.value?.role))
useHead({ title: () => t('otherIncome.record') })
</script>
<template>
  <ViewFrame
    :title="t('otherIncome.record')"
    :description="t('otherIncome.recordText')"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/other-income`), label: t('otherIncome.title') }"
    @retry="retry"
  >
    <template #document
      ><ReceiptPanel v-model="receipt" :business-id="businessId" :editable="writes"
    /></template>
    <OtherIncomeForm
      v-if="writes && business.data.value"
      v-model="receipt"
      :transaction="bank.data.value?.transaction"
      :business="business.data.value"
    />
    <p v-else>{{ t('states.readOnly') }}</p>
  </ViewFrame>
</template>
