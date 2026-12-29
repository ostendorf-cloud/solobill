<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { VatRegime } from '@solobill/api-client'

// What the form of a draft says about the VAT regime: none applies, or it has changed.
const props = defineProps<{
  businessId: string
  regime: VatRegime | null
  changed: boolean
  /** The issue date of the corrected invoice: a correction takes the regime of that day, not of today. */
  originalDate?: string
}>()
const { t } = useI18n()
const { day } = useFormat()
const changedText = computed(() => {
  if (!props.regime) return ''
  const regime = t(`vatRegime.${props.regime}`)
  return props.originalDate
    ? t('corrections.regimeChanged', { regime, date: day(props.originalDate) })
    : t('invoices.regimeChanged', { regime })
})
const localePath = useLocalePath()
</script>

<template>
  <UiAlert v-if="!regime" role="alert">
    <UiAlertDescription>
      <p>{{ t('invoices.noRegime') }}</p>
      <NuxtLink
        :to="localePath(`/businesses/${businessId}/settings?tab=business#vat`)"
        class="inline-block py-1 underline"
      >
        {{ t('invoices.toVat') }}
      </NuxtLink>
    </UiAlertDescription>
  </UiAlert>
  <UiAlert v-else-if="changed" role="status">
    <UiAlertDescription>{{ changedText }}</UiAlertDescription>
  </UiAlert>
</template>
