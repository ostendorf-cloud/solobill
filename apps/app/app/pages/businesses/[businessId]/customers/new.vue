<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const localePath = useLocalePath()
const businessId = useBusinessId().value
useHead({ title: () => t('customers.create') })

const business = useBusinessQuery(businessId)
const { status, error, retry } = useCombinedState(business)
</script>

<template>
  <ViewFrame
    :title="t('customers.create')"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/customers`), label: t('nav.customers') }"
    @retry="retry"
  >
    <CustomerForm
      v-if="canWrite(business.data.value?.role)"
      :business-id="businessId"
      :language="business.data.value?.default_language"
    />
    <p v-else class="text-muted-foreground">{{ t('states.readOnly') }}</p>
  </ViewFrame>
</template>
