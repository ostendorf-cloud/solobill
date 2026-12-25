<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { VatRegime } from '@solobill/api-client'

// What the form of a draft says about the VAT regime: none applies, or it has changed.
defineProps<{ businessId: string; regime: VatRegime | null; changed: boolean }>()
const { t } = useI18n()
const localePath = useLocalePath()
</script>

<template>
  <UiAlert v-if="!regime" role="alert">
    <UiAlertDescription>
      <p>{{ t('invoices.noRegime') }}</p>
      <NuxtLink
        :to="localePath(`/businesses/${businessId}/settings?tab=vat`)"
        class="inline-block py-1 underline"
      >
        {{ t('invoices.toVat') }}
      </NuxtLink>
    </UiAlertDescription>
  </UiAlert>
  <UiAlert v-else-if="changed" role="status">
    <UiAlertDescription>{{
      t('invoices.regimeChanged', { regime: t(`vatRegime.${regime}`) })
    }}</UiAlertDescription>
  </UiAlert>
</template>
