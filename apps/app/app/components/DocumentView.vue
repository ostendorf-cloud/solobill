<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Discount, TaxCase, Totals, VatRegime, Quote } from '@solobill/api-client'

// The lines and totals of a document without write controls, below its facts.
defineProps<{
  quote?: boolean
  facts: { label: string; value: string }[]
  lines: Quote['lines']
  totals: Totals
  regime: VatRegime
  taxCase: TaxCase
}>()
const { t } = useI18n()
const { money, quantity, rate } = useFormat()

const discountText = (discount: Discount) =>
  t('discount.shown', {
    value: discount.percent_permyriad ? rate(discount.percent_permyriad) : money(discount.amount_cents ?? 0),
  })
</script>

<template>
  <div
    class="grid min-w-0 gap-6"
    :class="{ 'grid-cols-[repeat(auto-fit,minmax(min(100%,28rem),1fr))]': quote }"
  >
    <FactList :items="facts" />
    <div class="flex min-w-0 flex-col gap-6">
      <section v-if="lines.length > 0" class="flex flex-col gap-3">
        <h2 class="font-semibold">{{ t('fields.lines') }}</h2>
        <ol class="divide-y rounded-lg border bg-card">
          <li v-for="line in lines" :key="line.position" class="flex flex-wrap justify-between gap-3 p-4">
            <span class="flex min-w-0 flex-col">
              <span class="break-words">{{ line.description }}</span>
              <span class="text-sm text-muted-foreground">
                {{ quantity(line.quantity_thousandths) }} {{ t(`unit.${line.unit}`) }} ×
                {{ money(line.unit_price_cents) }}
                <template v-if="regime === 'standard' && taxCase === 'domestic'">
                  · {{ t('invoices.lineVat', { rate: rate(line.vat_rate_permyriad) }) }}
                </template>
                <template v-if="line.discount"> · {{ discountText(line.discount) }}</template>
              </span>
              <span v-if="line.discount?.reason" class="break-words text-sm"
                >{{ t('discount.lineReason') }} · {{ line.discount.reason }}</span
              >
            </span>
            <span class="font-medium tabular-nums">{{ money(line.net_cents) }}</span>
          </li>
        </ol>
      </section>
      <TotalsList :totals="totals" :regime="regime" :tax-case="taxCase" />
    </div>
  </div>
</template>
