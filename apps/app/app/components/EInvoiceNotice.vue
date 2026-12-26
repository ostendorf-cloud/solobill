<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { EInvoiceFormats } from '@solobill/api-client'

// What an invoice is issued as, and what is missing for it. It cannot be added later.
const props = defineProps<{ formats: EInvoiceFormats; businessId: string; customerId: string }>()
const { t } = useI18n()

// Only what XRechnung needs beyond ZUGFeRD.
const onlyXrechnung = computed(() =>
  props.formats.xrechnung.missing.filter((path) => !props.formats.zugferd.missing.includes(path)),
)
</script>

<template>
  <div class="flex flex-col gap-2 text-sm">
    <p v-if="formats.zugferd.available">{{ t('eInvoice.asZugferd') }}</p>
    <template v-else>
      <p class="font-medium">{{ t('eInvoice.plain') }}</p>
      <MissingList :missing="formats.zugferd.missing" :business-id="businessId" :customer-id="customerId" />
    </template>
    <p v-if="formats.xrechnung.available" class="text-muted-foreground">{{ t('eInvoice.alsoXrechnung') }}</p>
    <div v-else-if="formats.zugferd.available" class="text-muted-foreground">
      <p>{{ t('eInvoice.noXrechnung') }}</p>
      <MissingList :missing="onlyXrechnung" :business-id="businessId" :customer-id="customerId" />
    </div>
    <p v-if="!formats.zugferd.available || !formats.xrechnung.available">{{ t('eInvoice.notLater') }}</p>
  </div>
</template>
