<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { TaxCase, Totals, VatRegime } from '@solobill/api-client'

// The amounts the API computed for a document. Beside a form the list is plain: it needs no box and
// names the base of the VAT only when that is not the net amount above it.
const props = withDefaults(
  defineProps<{
    totals: Totals
    regime: VatRegime
    taxCase?: TaxCase
    plain?: boolean
    /** The form has changed since: the amounts are muted. */
    stale?: boolean
    /** No newer amounts are on their way: the total says so. */
    outdated?: boolean
  }>(),
  { taxCase: 'domestic' },
)
const { t } = useI18n()
const { money, rate } = useFormat()
const grossLabel = computed(() => {
  if (!props.plain) return t('totals.gross')
  return props.outdated ? t('draft.grossOutdated') : t('draft.gross')
})
const oneBase = computed(() => props.plain && props.totals.vat.length === 1)
</script>

<template>
  <dl
    class="grid grid-cols-[1fr_auto] gap-x-6 text-sm tabular-nums"
    :class="plain ? 'gap-y-2 text-muted-foreground' : 'gap-y-1'"
  >
    <dt>{{ plain ? t('draft.net') : t('totals.net') }}</dt>
    <dd class="text-right">{{ money(totals.net_cents) }}</dd>
    <template v-if="totals.discount_cents">
      <dt>{{ t('totals.discount') }}</dt>
      <dd class="text-right">{{ money(-totals.discount_cents) }}</dd>
      <dt>{{ t('totals.netAfterDiscount') }}</dt>
      <dd class="text-right">{{ money(totals.net_after_discount_cents) }}</dd>
    </template>
    <template v-if="regime === 'standard' && taxCase === 'domestic'">
      <template v-for="entry in totals.vat" :key="entry.rate_permyriad">
        <dt v-if="oneBase">{{ t('totals.vatOnly', { rate: rate(entry.rate_permyriad) }) }}</dt>
        <dt v-else>
          {{ t('totals.vat', { rate: rate(entry.rate_permyriad), net: money(entry.net_cents) }) }}
        </dt>
        <dd class="text-right">{{ money(entry.vat_cents) }}</dd>
      </template>
    </template>
    <dt class="font-semibold" :class="{ 'border-t pt-1': !plain, 'text-foreground': !stale }">
      {{ grossLabel }}
    </dt>
    <dd class="text-right font-semibold" :class="{ 'border-t pt-1': !plain, 'text-foreground': !stale }">
      {{ money(totals.gross_cents) }}
    </dd>
  </dl>
  <p v-if="taxCase !== 'domestic'" class="text-sm text-muted-foreground">
    {{ t(`taxCase.${taxCase}.note`) }}
  </p>
  <p v-else-if="regime === 'kleinunternehmer'" class="text-sm text-muted-foreground">
    {{ t('totals.noVat') }}
  </p>
</template>
