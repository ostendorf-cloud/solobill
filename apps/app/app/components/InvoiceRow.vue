<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronRight } from '@lucide/vue'
import type { InvoiceSummary } from '@solobill/api-client'
import type { RouteLocationRaw } from 'vue-router'

const props = defineProps<{ invoice: InvoiceSummary; to: RouteLocationRaw; selected: boolean }>()
const { t, locale } = useI18n()
const { money, day } = useFormat()
const { describe } = useInvoiceState()

const state = computed(() => describe(props.invoice))
const edited = computed(() => {
  const on = todayInBerlin(new Date(props.invoice.updated_at))
  const days = daysBetween(on, todayInBerlin())
  return days < 7
    ? t('invoiceList.edited', { when: formatDaysAgo(days, locale.value) })
    : t('invoiceList.editedOn', { date: day(on) })
})
const facts = computed(() => {
  const { number, subject, issue_date: issued } = props.invoice
  const date = issued
    ? new Intl.DateTimeFormat(locale.value, {
        day: '2-digit',
        month: '2-digit',
        year: 'numeric',
        timeZone: 'UTC',
      }).format(new Date(`${issued}T00:00:00Z`))
    : edited.value
  return [number, subject, date].filter(Boolean).join(' · ')
})
</script>

<template>
  <NuxtLink
    :to="to"
    :data-invoice="invoice.id"
    class="grid grid-cols-[2.25rem_minmax(0,1fr)_auto] items-center gap-x-3 px-4 py-3 outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset @3xl/page-frame:grid-cols-[2.25rem_minmax(0,1fr)_9.375rem_8.125rem_0.875rem] @3xl/page-frame:gap-x-4"
    :class="{ 'bg-primary/10': selected }"
  >
    <CustomerMark :customer-id="invoice.customer_id" :name="invoice.customer_name" />
    <span class="min-w-0 wrap-anywhere">
      <span class="block text-[0.9375rem] font-semibold">{{ invoice.customer_name }}</span>
      <span class="mt-0.5 block text-[0.84375rem] text-muted-foreground">{{ facts }}</span>
      <span class="mt-0.5 block text-[0.8125rem] @3xl/page-frame:hidden" :class="state.tone">{{
        state.text
      }}</span>
    </span>
    <span class="hidden text-[0.8125rem] wrap-anywhere @3xl/page-frame:block" :class="state.tone">{{
      state.text
    }}</span>
    <span class="text-right text-sm font-semibold tabular-nums">{{ money(invoice.gross_cents) }}</span>
    <ChevronRight class="hidden size-3.5 text-muted-foreground @3xl/page-frame:block" aria-hidden="true" />
  </NuxtLink>
</template>
