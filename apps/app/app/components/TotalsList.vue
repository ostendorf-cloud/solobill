<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { TaxCase, Totals, VatRegime } from '@solobill/api-client'

// The amounts the API computed for a saved invoice.
withDefaults(defineProps<{ totals: Totals; regime: VatRegime; taxCase?: TaxCase }>(), {
  taxCase: 'domestic',
})
const { t } = useI18n()
const { money, rate } = useFormat()
</script>

<template>
  <dl class="grid grid-cols-[1fr_auto] gap-x-6 gap-y-1 text-sm tabular-nums">
    <dt>{{ t('totals.net') }}</dt>
    <dd class="text-right">{{ money(totals.net_cents) }}</dd>
    <template v-if="totals.discount_cents">
      <dt>{{ t('totals.discount') }}</dt>
      <dd class="text-right">{{ money(-totals.discount_cents) }}</dd>
      <dt>{{ t('totals.netAfterDiscount') }}</dt>
      <dd class="text-right">{{ money(totals.net_after_discount_cents) }}</dd>
    </template>
    <template v-if="regime === 'standard' && taxCase === 'domestic'">
      <template v-for="entry in totals.vat" :key="entry.rate_permyriad">
        <dt>{{ t('totals.vat', { rate: rate(entry.rate_permyriad), net: money(entry.net_cents) }) }}</dt>
        <dd class="text-right">{{ money(entry.vat_cents) }}</dd>
      </template>
    </template>
    <dt class="border-t pt-1 font-semibold">{{ t('totals.gross') }}</dt>
    <dd class="border-t pt-1 text-right font-semibold">{{ money(totals.gross_cents) }}</dd>
  </dl>
  <p v-if="taxCase !== 'domestic'" class="text-sm text-muted-foreground">
    {{ t(`taxCase.${taxCase}.note`) }}
  </p>
  <p v-else-if="regime === 'kleinunternehmer'" class="text-sm text-muted-foreground">
    {{ t('totals.noVat') }}
  </p>
</template>
