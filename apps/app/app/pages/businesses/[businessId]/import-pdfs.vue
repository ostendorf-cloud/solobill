<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const businessId = useBusinessId().value
const business = useBusinessQuery(businessId)
const { t } = useI18n()
const localePath = useLocalePath()
const quotes = useRoute().query.from === 'quotes'
const back = localePath(`/businesses/${businessId}/${quotes ? 'quotes' : 'invoices'}`)
useHead({ title: () => t('pdfImport.title') })
watchEffect(() => {
  if (business.data.value && !canManage(business.data.value.role)) void navigateTo(back)
})
</script>
<template>
  <PdfReview
    v-if="canManage(business.data.value?.role)"
    :key="businessId"
    :business-id="businessId"
    :back="back"
    :quotes="quotes"
  />
  <ViewFrame
    v-else
    :title="t('pdfImport.title')"
    :status="business.error.value ? 'error' : 'loading'"
    :error="business.error.value"
    @retry="business.refetch()"
  />
</template>
