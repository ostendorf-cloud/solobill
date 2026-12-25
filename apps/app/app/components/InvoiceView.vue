<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Invoice } from '@solobill/api-client'

// An invoice without write controls: an issued one, or any one for a person who only reads.
const props = defineProps<{ invoice: Invoice }>()
const { t } = useI18n()
const { money, quantity, rate, day } = useFormat()
const { languages } = useAppearance()

const date = (value?: string) => (value ? day(value) : '')
const facts = computed(() => {
  const invoice = props.invoice
  return [
    { label: t('invoices.number'), value: invoice.number },
    { label: t('invoices.issueDate'), value: date(invoice.issue_date) },
    { label: t('fields.customer'), value: invoice.customer_name },
    {
      label: t('fields.invoiceLanguage'),
      value: languages.value.find((item) => item.code === invoice.language)?.name ?? '',
    },
    { label: t('vat.regime'), value: t(`vatRegime.${invoice.vat_regime}`) },
    { label: t('fields.serviceFrom'), value: date(invoice.service_date_from) },
    { label: t('fields.serviceTo'), value: date(invoice.service_date_to) },
    { label: t('fields.dueDate'), value: date(invoice.due_date) },
    { label: t('fields.customerReference'), value: invoice.customer_reference },
    { label: t('fields.paymentTerms'), value: invoice.payment_terms },
    { label: t('fields.notes'), value: invoice.notes },
  ]
})
</script>

<template>
  <div class="flex flex-col gap-6">
    <FactList :items="facts" />
    <section class="flex flex-col gap-3">
      <h2 class="font-semibold">{{ t('fields.lines') }}</h2>
      <ol class="divide-y rounded-lg border bg-card">
        <li
          v-for="line in invoice.lines"
          :key="line.position"
          class="flex flex-wrap justify-between gap-3 p-4"
        >
          <span class="flex min-w-0 flex-col">
            <span class="break-words">{{ line.description }}</span>
            <span class="text-sm text-muted-foreground">
              {{ quantity(line.quantity_thousandths) }} {{ t(`unit.${line.unit}`) }} ×
              {{ money(line.unit_price_cents) }}
              <template v-if="invoice.vat_regime === 'standard'">
                · {{ t('invoices.lineVat', { rate: rate(line.vat_rate_permyriad) }) }}
              </template>
            </span>
          </span>
          <span class="font-medium tabular-nums">{{ money(line.net_cents) }}</span>
        </li>
      </ol>
    </section>
    <TotalsList :totals="invoice.totals" :regime="invoice.vat_regime" />
  </div>
</template>
