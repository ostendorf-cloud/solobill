<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { MoneyAccount } from '@solobill/api-client'

// The money account of a booking for a bank transaction, which is the account of its file.
const props = defineProps<{ accounts: MoneyAccount[]; accountId: string; label?: string }>()
const { t } = useI18n()
const name = computed(() => props.accounts.find((account) => account.id === props.accountId)?.name ?? '')
</script>

<template>
  <p class="text-sm">
    <span class="font-medium">{{ label ?? t('fields.moneyAccount') }}</span><br />{{ name }}
  </p>
</template>
