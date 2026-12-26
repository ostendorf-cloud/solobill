<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// Chooses the receipt of an expense: a stored one, or a new one through the upload.
const props = defineProps<{ businessId: string; ready: boolean }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ chosen: [receiptId: string]; upload: [] }>()
const { t } = useI18n()
const { day } = useFormat()

const query = useAllReceiptsQuery(props.businessId, () => open.value && props.ready)
const items = computed(() => receiptsToChoose(query.data.value ?? []))
const options = computed(() =>
  items.value.map((receipt) => ({
    value: receipt.id,
    label: t(receipt.booked ? 'bank.receipt.booked' : 'bank.receipt.open', {
      name: receipt.name || t('receipts.unnamed'),
      date: day(todayInBerlin(new Date(receipt.created_at))),
    }),
  })),
)
const chosen = ref('')
watch([open, items], () => {
  if (!items.value.some((receipt) => receipt.id === chosen.value)) chosen.value = items.value[0]?.id ?? ''
})

function submit() {
  if (!chosen.value) return
  open.value = false
  emit('chosen', chosen.value)
}
function upload() {
  open.value = false
  emit('upload')
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('bank.receipt.title')"
    :description="t('bank.receipt.text')"
    :submit-label="t('bank.receipt.use')"
    :failure="query.error.value"
    :busy="!chosen"
    @submit="submit"
  >
    <SelectField v-if="items.length" v-model="chosen" :label="t('receipts.receipt')" :options="options" />
    <p v-else-if="query.status.value === 'success'" class="text-sm">{{ t('bank.receipt.none') }}</p>
    <UiButton type="button" variant="outline" class="self-start max-md:h-11" @click="upload">
      {{ t('receipts.upload') }}
    </UiButton>
  </FormDialog>
</template>
