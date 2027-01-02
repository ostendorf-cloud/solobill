<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const localePath = useLocalePath()
const businessId = useBusinessId().value
useHead({ title: () => t('invoices.create') })

const business = useBusinessQuery(businessId)
const customers = useCustomersQuery(businessId)
const { status, error, retry } = useCombinedState(business, customers)
const hasCustomer = computed(() => (customers.data.value ?? []).some((item) => !item.archived))
const writes = computed(() => canWrite(business.data.value?.role))
</script>

<template>
  <ViewFrame
    :editor="writes"
    :title="t('invoices.create')"
    :status="status === 'content' && writes && !hasCustomer ? 'empty' : status"
    :error="error"
    :empty-title="t('invoices.noCustomer.title')"
    :empty-text="t('invoices.noCustomer.text')"
    :back="{ to: localePath(`/businesses/${businessId}/invoices`), label: t('nav.invoices') }"
    @retry="retry"
  >
    <template v-if="writes" #actions><div id="draft-actions" /></template>
    <template #empty-action>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="localePath(`/businesses/${businessId}/customers/new`)">{{
          t('customers.create')
        }}</NuxtLink>
      </UiButton>
    </template>
    <InvoiceForm
      v-if="writes && business.data.value"
      :business="business.data.value"
      :customers="customers.data.value ?? []"
    />
    <p v-else class="text-muted-foreground">{{ t('states.readOnly') }}</p>
  </ViewFrame>
</template>
