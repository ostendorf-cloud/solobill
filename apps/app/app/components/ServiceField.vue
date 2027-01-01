<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// When the service of an invoice was done: a whole month, or any other days.
const props = defineProps<{ errorOf: (path: string) => string | undefined }>()
const from = defineModel<string>('from', { required: true })
const to = defineModel<string>('to', { required: true })
const { t, locale } = useI18n()

const month = computed(() => wholeMonth(from.value, to.value))
// Other days stay open while a person changes them, also when they cover a month for a moment.
const other = ref(!month.value && !!(from.value || to.value))
const current = todayInBerlin().slice(0, 7)
const options = computed(() => {
  const months = [1, 0, -1, -2, -3].map((count) => addMonths(current, count))
  if (month.value && !months.includes(month.value)) months.push(month.value)
  return [
    { value: '', label: t('draft.chooseService') },
    ...months.map((value) => ({ value, label: formatMonth(value, locale.value, true) })),
    { value: 'other', label: t('draft.otherService') },
  ]
})
const choice = computed({
  get: () => (other.value ? 'other' : (month.value ?? '')),
  set: (value: string) => {
    other.value = value === 'other'
    if (other.value) return
    from.value = value && `${value}-01`
    to.value = value && lastOfMonth(value)
  },
})
const error = computed(() => props.errorOf('service_date_from'))
</script>

<template>
  <div class="flex min-w-0 flex-col gap-3.5" :data-field="other ? undefined : 'service_date_from'">
    <SelectField
      v-model="choice"
      :label="t('draft.service')"
      :options="options"
      :error="other ? undefined : error"
    />
    <template v-if="other">
      <TextField
        v-model="from"
        data-field="service_date_from"
        type="date"
        :label="t('fields.serviceFrom')"
        :error="error"
      />
      <TextField
        v-model="to"
        data-field="service_date_to"
        type="date"
        :label="t('fields.serviceTo')"
        :hint="t('invoices.serviceToHint')"
        :error="errorOf('service_date_to')"
      />
    </template>
  </div>
</template>
