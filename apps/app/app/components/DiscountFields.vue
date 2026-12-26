<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The discount of a line or of a whole document: none, a percentage or an amount. The error is a
// message key.
defineProps<{ label: string; error?: string }>()
const kind = defineModel<DiscountKind>('kind', { required: true })
const value = defineModel<string>('value', { required: true })
const { t } = useI18n()

const options = computed(() => [
  { value: 'none', label: t('discount.none') },
  { value: 'percent', label: t('discount.percent') },
  { value: 'amount', label: t('discount.amount') },
])
</script>

<template>
  <div class="grid gap-4 sm:grid-cols-2">
    <SelectField
      :model-value="kind"
      :label="label"
      :options="options"
      :error="kind === 'none' ? error : undefined"
      @update:model-value="kind = $event as DiscountKind"
    />
    <TextField
      v-if="kind !== 'none'"
      v-model="value"
      inputmode="decimal"
      :label="kind === 'percent' ? t('discount.percentValue') : t('discount.amountValue')"
      :error="error"
    />
  </div>
</template>
