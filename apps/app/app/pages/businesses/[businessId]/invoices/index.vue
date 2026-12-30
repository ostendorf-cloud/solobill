<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Plus } from '@lucide/vue'
import type { InvoiceSummary } from '@solobill/api-client'

const { t } = useI18n()
const localePath = useLocalePath()
const { money, day } = useFormat()
const businessId = useBusinessId().value
useHead({ title: () => t('invoices.title') })

const business = useBusinessQuery(businessId)
const query = useInvoicesQuery(businessId)
const items = computed(() => query.data.value ?? [])
const writes = computed(() => canWrite(business.data.value?.role))
const combined = useCombinedState(query, business)
const status = computed<ViewStatus>(() => {
  if (combined.status.value === 'loading') return 'loading'
  if (items.value.length) return 'content'
  return combined.status.value === 'error' ? 'error' : 'empty'
})
// The open amount says something only when it is neither nothing nor the whole invoice.
function openText(invoice: InvoiceSummary) {
  const open = invoice.settlement?.open_cents ?? 0
  if (open === 0 || open === invoice.gross_cents) return ''
  return open < 0
    ? t('invoices.toRefund', { amount: money(-open) })
    : t('invoices.open', { amount: money(open) })
}
const create = computed(() => localePath(`/businesses/${businessId}/invoices/new`))
</script>

<template>
  <ViewFrame
    :title="t('invoices.title')"
    :status="status"
    :error="combined.error.value"
    :empty-title="t('invoices.empty.title')"
    :empty-text="writes ? t('invoices.empty.text') : t('invoices.empty.readOnly')"
    @retry="combined.retry"
  >
    <template v-if="writes" #actions>
      <UiButton v-if="canManage(business.data.value?.role)" variant="outline" as-child class="max-md:h-11">
        <NuxtLink :to="localePath(`/businesses/${businessId}/import-pdfs?from=invoices`)">{{
          t('pdfImport.title')
        }}</NuxtLink>
      </UiButton>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="create">
          <Plus aria-hidden="true" />
          {{ t('invoices.create') }}
        </NuxtLink>
      </UiButton>
    </template>
    <template v-if="writes" #empty-action>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="create">{{ t('invoices.create') }}</NuxtLink>
      </UiButton>
    </template>

    <ul class="divide-y rounded-lg border bg-card">
      <li v-for="invoice in items" :key="invoice.id">
        <NuxtLink
          :to="localePath(`/businesses/${businessId}/invoices/${invoice.id}`)"
          class="flex flex-wrap items-center justify-between gap-3 p-4 hover:bg-accent"
        >
          <span class="flex min-w-0 flex-col">
            <span class="font-semibold break-words">{{ invoice.number || t('invoices.draftNoNumber') }}</span>
            <span class="text-sm break-words">{{ invoice.customer_name }}</span>
            <span v-if="invoice.issue_date" class="text-sm text-muted-foreground">
              {{ t('invoices.issuedOn', { date: day(invoice.issue_date) }) }}
            </span>
          </span>
          <span class="flex flex-wrap items-center gap-3">
            <UiBadge v-if="invoice.cancellation" variant="outline">{{ t('badge.cancellation') }}</UiBadge>
            <UiBadge v-else-if="invoice.type === 'correction'" variant="outline">{{
              t('badge.correction')
            }}</UiBadge>
            <UiBadge v-if="invoice.imported" variant="outline">{{ t('badge.imported') }}</UiBadge>
            <UiBadge v-if="invoice.superseded" variant="outline">{{ t('badge.superseded') }}</UiBadge>
            <UiBadge :variant="invoice.state === 'issued' ? 'default' : 'secondary'">
              {{ t(`invoiceState.${invoice.state}`) }}
            </UiBadge>
            <SettlementBadge v-if="invoice.settlement?.status" :status="invoice.settlement.status" />
            <span class="flex flex-col items-end">
              <span class="font-medium tabular-nums">{{ money(invoice.gross_cents) }}</span>
              <span v-if="openText(invoice)" class="text-sm tabular-nums">{{ openText(invoice) }}</span>
            </span>
          </span>
        </NuxtLink>
      </li>
    </ul>
  </ViewFrame>
</template>
