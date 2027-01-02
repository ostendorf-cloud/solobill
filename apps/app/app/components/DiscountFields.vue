<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The discount of a line or of a whole document: none, a percentage or an amount. The error is a
// message key.
defineProps<{
  label: string
  error?: string
  reasonLabel?: string
  reasonError?: string
  /** The JSON path of the discount, by which the form finds the field. */
  path?: string
}>()
const kind = defineModel<DiscountKind>('kind', { required: true })
const value = defineModel<string>('value', { required: true })
const reason = defineModel<string>('reason', { default: '' })
watch(kind, (next) => {
  if (next === 'none') reason.value = ''
})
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
      :data-field="kind === 'none' ? path : undefined"
      :model-value="kind"
      :label="label"
      :options="options"
      :error="kind === 'none' ? error : undefined"
      @update:model-value="kind = $event as DiscountKind"
    />
    <TextField
      v-if="kind !== 'none'"
      v-model="value"
      :data-field="path"
      inputmode="decimal"
      :label="kind === 'percent' ? t('discount.percentValue') : t('discount.amountValue')"
      :error="error"
    />
    <TextField
      v-if="reasonLabel && kind !== 'none'"
      v-model="reason"
      class="sm:col-span-2"
      :label="reasonLabel"
      :error="reasonError"
      :maxlength="1000"
    />
  </div>
</template>
