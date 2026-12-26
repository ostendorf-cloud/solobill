<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { BankTransaction, Business, MoneyAccount } from '@solobill/api-client'

// Records a payment or a refund of one invoice. A failed save keeps the input.
const props = defineProps<{
  business: Business
  invoiceId: string
  accounts: MoneyAccount[]
  refund: boolean
  openCents: number
  /** The bank transaction that paid. Its rest, day and account fill the form, the amount at most what is due. */
  transaction?: BankTransaction
}>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const notify = useNotify()
const { recordPayment } = useMutations()
const { busy, failure, run } = useAction()
const businessId = props.business.id!

const usable = computed(() => props.accounts.filter((account) => !account.archived))
const options = computed(() => usable.value.map((account) => ({ value: account.id, label: account.name })))
const amount = ref('')
const date = ref('')
const account = ref('')
const note = ref('')
const errors = ref<Record<string, string>>({})

watch(
  open,
  (value) => {
    if (!value) return
    const from = props.transaction
    const open = !props.refund && props.openCents > 0 ? moneyInput(props.openCents, locale.value) : ''
    amount.value = from
      ? moneyInput(proposedCents(props.openCents, from.rest_cents, props.refund), locale.value)
      : open
    date.value = from?.booking_date ?? todayInBerlin()
    account.value = from?.money_account_id ?? usable.value[0]?.id ?? ''
    note.value = from ? bookingText(from) : ''
    errors.value = {}
    failure.value = null
  },
  { immediate: true },
)

async function submit() {
  if (!account.value) return
  const cents = parseDecimal(amount.value, locale.value, 2)
  errors.value = {}
  if (!cents) errors.value.amount = messageKey('form.amount')
  if (!date.value) errors.value.date = messageKey('form.required')
  if (!cents || !date.value) return
  const done = await run(() =>
    recordPayment(businessId, props.invoiceId, {
      refund: props.refund,
      amount_cents: cents,
      payment_date: date.value,
      money_account_id: account.value,
      note: note.value.trim(),
      ...(props.transaction ? { bank_transaction_id: props.transaction.id } : {}),
    }),
  )
  if (!done) return
  open.value = false
  notify.success(props.refund ? t('payments.refundSaved') : t('payments.saved'))
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="refund ? t('payments.refund') : t('payments.record')"
    :description="refund ? t('payments.refundText') : t('payments.recordText')"
    :submit-label="refund ? t('payments.refund') : t('payments.record')"
    :failure="failure"
    :busy="busy || !account"
    @submit="submit"
  >
    <NoMoneyAccount
      v-if="usable.length === 0 && !transaction"
      :business-id="businessId"
      :manages="canManage(business.role)"
    />
    <template v-else>
      <TextField
        v-model="amount"
        inputmode="decimal"
        :label="t('fields.amount')"
        :error="errors.amount"
        required
      />
      <TextField
        v-model="date"
        type="date"
        :label="t('fields.paymentDate')"
        :hint="t('payments.dateHint')"
        :error="errors.date"
        required
      />
      <FixedAccount v-if="transaction" :accounts="accounts" :account-id="transaction.money_account_id" />
      <SelectField v-else v-model="account" :label="t('fields.moneyAccount')" :options="options" />
      <TextField v-model="note" :label="t('fields.note')" :hint="t('payments.noteHint')" :maxlength="500" />
    </template>
  </FormDialog>
</template>
