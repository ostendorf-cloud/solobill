<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { BankTransaction } from '@solobill/api-client'

// What a transaction is, said in words. The color only helps.
defineProps<{ transaction: BankTransaction }>()
const { t } = useI18n()
</script>

<template>
  <UiBadge v-if="transaction.mark !== 'none'" variant="secondary">
    {{ t(`bank.mark.${transaction.mark}`) }}
  </UiBadge>
  <UiBadge v-else :variant="transaction.state === 'open' ? 'outline' : 'default'">
    {{ t(`bank.state.${transaction.state}`) }}
  </UiBadge>
</template>
