<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { ReceivedEInvoice } from '@solobill/api-client'

// What the e-invoice of a receipt says. Every text of it is the sender's and is shown as text only.
const props = defineProps<{ received: ReceivedEInvoice }>()
const { t, locale } = useI18n()
const { day, rate } = useFormat()

const invoice = computed(() => props.received.invoice)
// The sender chooses the currency, so an amount is a plain number with its code.
const amount = (cents: number) =>
  `${new Intl.NumberFormat(locale.value, { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(cents / 100)} ${invoice.value?.currency ?? ''}`
const party = (entry: NonNullable<ReceivedEInvoice['invoice']>['seller']) =>
  [entry.name, entry.street, `${entry.postal_code} ${entry.city}`.trim(), entry.country_code, entry.vat_id]
    .filter(Boolean)
    .join(', ')
const facts = computed(() => {
  const own = invoice.value
  if (!own) return []
  return [
    { label: t('received.seller'), value: party(own.seller) },
    { label: t('received.buyer'), value: party(own.buyer) },
    { label: t('invoices.number'), value: own.number },
    { label: t('invoices.issueDate'), value: own.issue_date ? day(own.issue_date) : '' },
    { label: t('fields.dueDate'), value: own.due_date ? day(own.due_date) : '' },
    { label: t('totals.net'), value: amount(own.net_cents) },
    { label: t('fields.tax'), value: amount(own.tax_cents) },
    { label: t('totals.gross'), value: amount(own.gross_cents) },
    { label: t('fields.paymentTerms'), value: own.payment_terms },
    { label: t('fields.iban'), value: own.iban },
    { label: t('fields.notes'), value: own.notes.join(' ') },
  ].filter((fact) => fact.value)
})
</script>

<template>
  <p v-if="received.state === 'unreadable'" class="max-w-2xl text-sm">{{ t('received.unreadable') }}</p>
  <section v-else-if="invoice" class="flex max-w-2xl flex-col gap-4">
    <h2 class="font-semibold">{{ t('received.title') }}</h2>
    <p v-if="received.proposal" class="text-sm">{{ t('received.proposed') }}</p>
    <p v-else-if="received.no_proposal_reason" class="text-sm">
      {{ t(`received.reason.${received.no_proposal_reason}`) }}
    </p>
    <p v-if="received.violated_rules.length" class="text-sm text-destructive">
      {{ t('received.violated', { rules: received.violated_rules.join(', ') }) }}
    </p>
    <p v-else-if="!received.rules_checked" class="text-sm text-muted-foreground">
      {{ t('received.unchecked') }}
    </p>
    <FactList :items="facts" />
    <ul class="divide-y rounded-lg border bg-card text-sm">
      <li
        v-for="(line, index) in invoice.lines"
        :key="index"
        class="flex flex-wrap justify-between gap-3 p-3"
      >
        <span class="min-w-0 break-words">{{ line.name || line.description }}</span>
        <span class="tabular-nums">{{ amount(line.net_cents) }}</span>
      </li>
    </ul>
    <p v-if="invoice.line_count > invoice.lines.length" class="text-sm text-muted-foreground">
      {{ t('received.moreLines', { count: invoice.line_count - invoice.lines.length }) }}
    </p>
    <ul class="text-sm">
      <li v-for="(entry, index) in invoice.taxes" :key="index" class="break-words">
        {{
          t('received.tax', {
            rate: rate(entry.vat_rate_permyriad),
            basis: amount(entry.basis_cents),
            tax: amount(entry.tax_cents),
          })
        }}
        {{ entry.reason }}
      </li>
    </ul>
  </section>
</template>
