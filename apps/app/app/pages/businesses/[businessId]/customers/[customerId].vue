<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Archive, ArchiveRestore } from '@lucide/vue'

const { t } = useI18n()
const localePath = useLocalePath()
const route = useRoute()
const notify = useNotify()
const businessId = useBusinessId().value
const customerId = String((route.params as Record<string, unknown>).customerId)

const business = useBusinessQuery(businessId)
const query = useCustomerQuery(businessId, customerId)
const { status, error, retry } = useCombinedState(business, query)
const customer = computed(() => query.data.value)
const writes = computed(() => canWrite(business.data.value?.role))
useHead({ title: () => customer.value?.name ?? t('customers.title') })

const { setArchived } = useMutations()
const { busy, run, failure } = useAction()
const asking = ref(false)

async function archive(archived: boolean) {
  if (await run(() => setArchived(businessId, customerId, archived))) {
    notify.success(archived ? t('customers.archive.done') : t('customers.restore.done'))
  }
}

const facts = computed(() => {
  const value = customer.value
  if (!value) return []
  return [
    { label: t('fields.name'), value: value.name },
    { label: t('fields.nameLine2'), value: value.name_line2 },
    { label: t('fields.street'), value: value.street },
    { label: t('fields.postalCode'), value: value.postal_code },
    { label: t('fields.city'), value: value.city },
    { label: t('fields.countryCode'), value: value.country_code },
    { label: t('fields.email'), value: value.email },
    { label: t('fields.vatId'), value: value.vat_id },
  ]
})
</script>

<template>
  <ViewFrame
    :title="customer?.name ?? t('customers.title')"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/customers`), label: t('nav.customers') }"
    @retry="retry"
  >
    <template v-if="writes && customer" #actions>
      <UiButton
        v-if="customer.archived"
        variant="outline"
        class="max-md:h-11"
        :disabled="busy"
        @click="archive(false)"
      >
        <ArchiveRestore aria-hidden="true" />
        {{ t('customers.restore.action') }}
      </UiButton>
      <UiButton v-else variant="outline" class="max-md:h-11" :disabled="busy" @click="asking = true">
        <Archive aria-hidden="true" />
        {{ t('customers.archive.action') }}
      </UiButton>
    </template>

    <template v-if="customer">
      <ProblemAlert :error="failure" />
      <div v-if="customer.archived">
        <UiBadge variant="secondary">{{ t('customers.archived') }}</UiBadge>
      </div>
      <CustomerForm v-if="writes" :key="customer.id" :business-id="businessId" :customer="customer" />
      <FactList v-else :items="facts" />
    </template>

    <template #dialogs>
      <ConfirmDialog
        v-model:open="asking"
        :title="t('customers.archive.title', { name: customer?.name ?? '' })"
        :description="t('customers.archive.text')"
        :confirm-label="t('customers.archive.action')"
        @confirm="archive(true)"
      />
    </template>
  </ViewFrame>
</template>
