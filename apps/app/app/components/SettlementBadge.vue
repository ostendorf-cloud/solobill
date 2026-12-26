<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { SettlementStatus } from '@solobill/api-client'

// What an invoice is, said in words. The color only helps.
defineProps<{ status: SettlementStatus }>()
const { t } = useI18n()
</script>

<template>
  <UiBadge :variant="status === 'paid' ? 'default' : status === 'overdue' ? 'destructive' : 'outline'">
    {{ t(`settlementStatus.${status}`) }}
  </UiBadge>
</template>
