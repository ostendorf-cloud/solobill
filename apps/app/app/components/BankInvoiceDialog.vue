<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// Chooses the invoice that a transaction pays when the suggestions do not name it.
const props = defineProps<{ businessId: string; restCents: number }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ chosen: [invoice: { id: string; openCents: number }] }>()
const { t } = useI18n()
const { money } = useFormat()

const query = useInvoicesQuery(props.businessId)
const usable = computed(() => invoicesFor(query.data.value ?? [], props.restCents))
const options = computed(() =>
  usable.value.map((invoice) => ({
    value: invoice.id,
    label: t('bank.invoiceOption', {
      number: invoice.number,
      customer: invoice.customer_name,
      amount: money(invoice.settlement!.open_cents),
    }),
  })),
)
const chosen = ref('')
// Immediate: the dialog mounts open, and the invoices may be in the cache already.
watch(
  [open, usable],
  () => {
    if (!usable.value.some((invoice) => invoice.id === chosen.value)) chosen.value = usable.value[0]?.id ?? ''
  },
  { immediate: true },
)

function submit() {
  const invoice = usable.value.find((item) => item.id === chosen.value)
  if (!invoice) return
  open.value = false
  emit('chosen', { id: invoice.id, openCents: invoice.settlement!.open_cents })
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('bank.chooseInvoice')"
    :description="t('bank.chooseInvoiceText')"
    :submit-label="t('bank.useInvoice')"
    :failure="query.error.value"
    :busy="usable.length === 0"
    @submit="submit"
  >
    <SelectField v-if="usable.length" v-model="chosen" :label="t('bank.invoice')" :options="options" />
    <p v-else-if="query.status.value === 'success'" class="text-sm">{{ t('bank.noInvoice') }}</p>
  </FormDialog>
</template>
