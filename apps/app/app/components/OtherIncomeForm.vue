<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { BankTransaction, Business, IncomeCategory } from '@solobill/api-client'

// Records income without an invoice. The categories and rates follow the VAT regime of the end of
// the service period, or of the payment date without one.
const props = defineProps<{ business: Business; transaction?: BankTransaction }>()
const receiptId = defineModel<string>({ required: true })
const localePath = useLocalePath()
const saved = ref(false)
const edited = ref(false)
const { open: leaving, leave } = useUnsavedGuard(
  computed(() => !saved.value && (edited.value || !!receiptId.value)),
)
const { t, locale } = useI18n()
const notify = useNotify()
const { rate: percent } = useFormat()
const { recordOtherIncome } = useMutations()
const { busy, failure, run } = useAction()
const businessId = props.business.id!

const donePath = localePath(
  `/businesses/${businessId}/${props.transaction ? 'bank/' + props.transaction.id : 'other-income'}`,
)
const accounts = useMoneyAccountsQuery(businessId)
const periods = useVatPeriodsQuery(businessId)
const usable = computed(() => (accounts.data.value ?? []).filter((account) => !account.archived))
const accountOptions = computed(() =>
  usable.value.map((account) => ({ value: account.id, label: account.name })),
)

const description = ref('')
const category = ref('')
const vatRate = ref('')
const amount = ref('')
const date = ref('')
const account = ref('')
const from = ref('')
const to = ref('')
const errors = ref<Record<string, string>>({})

const regime = computed(() => regimeOn(periods.data.value ?? [], to.value || date.value))
const categoryOptions = computed(() =>
  (regime.value ? incomeCategoriesOf(regime.value) : []).map((value) => ({
    value,
    label: t(`incomeCategory.${value}`),
  })),
)
const rates = computed(() =>
  regime.value && category.value ? incomeRates(regime.value, category.value as IncomeCategory) : [],
)
const rateOptions = computed(() =>
  rates.value.map((value) => ({ value: String(value), label: percent(value) })),
)
// A choice that the day no longer allows gives way to the first one that it does.
watchEffect(() => {
  if (!categoryOptions.value.some((option) => option.value === category.value))
    category.value = categoryOptions.value[0]?.value ?? ''
  if (!rates.value.includes(Number(vatRate.value))) vatRate.value = String(rates.value[0] ?? '')
})

const booked = props.transaction
description.value = booked ? bookingText(booked) : ''
amount.value = booked ? moneyInput(booked.rest_cents, locale.value) : ''
date.value = booked?.booking_date ?? todayInBerlin()
account.value = booked?.money_account_id ?? usable.value[0]?.id ?? ''
from.value = ''
to.value = ''
errors.value = {}
failure.value = null

// The accounts may arrive after the form opened.
watch(usable, (items) => {
  if (!account.value) account.value = items[0]?.id ?? ''
})

async function submit() {
  if (!account.value) return
  const cents = parseDecimal(amount.value, locale.value, 2)
  const found: Record<string, string> = {}
  if (!description.value.trim()) found.description = messageKey('form.required')
  if (!cents) found.amount = messageKey('form.amount')
  if (!date.value) found.date = messageKey('form.required')
  if (!from.value !== !to.value) found[from.value ? 'to' : 'from'] = messageKey('form.period')
  errors.value = found
  if (Object.keys(found).length > 0 || !cents || !category.value) return
  const done = await run(() =>
    recordOtherIncome(businessId, {
      description: description.value.trim(),
      ...(receiptId.value ? { receipt_id: receiptId.value } : {}),
      category: category.value as IncomeCategory,
      vat_rate_permyriad: Number(vatRate.value),
      gross_cents: cents,
      payment_date: date.value,
      money_account_id: account.value,
      ...(props.transaction ? { bank_transaction_id: props.transaction.id } : {}),
      ...(from.value ? { service_date_from: from.value, service_date_to: to.value } : {}),
    }),
  )
  if (!done) return
  saved.value = true
  await navigateTo(donePath)
  notify.success(t('otherIncome.saved'))
}
</script>

<template>
  <form
    class="flex flex-col gap-4"
    novalidate
    @input="edited = true"
    @change="edited = true"
    @submit.prevent="submit"
  >
    <ProblemAlert :error="failure ?? accounts.error.value ?? periods.error.value" />
    <NoMoneyAccount
      v-if="!transaction && accounts.status.value === 'success' && usable.length === 0"
      :business-id="businessId"
      :manages="canManage(business.role)"
    />
    <template v-else>
      <TextField
        v-model="description"
        :label="t('fields.description')"
        :error="errors.description"
        :maxlength="500"
        required
      />
      <TextField
        v-model="amount"
        inputmode="decimal"
        :label="t('fields.amount')"
        :hint="t('otherIncome.amountHint')"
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
      <p v-if="periods.status.value === 'success' && !regime" class="text-sm">
        {{ t('errors.code.vatRegimeMissing') }}
      </p>
      <template v-else>
        <SelectField
          v-model="category"
          :label="t('fields.category')"
          :hint="t('otherIncome.categoryHint')"
          :options="categoryOptions"
        />
        <SelectField v-model="vatRate" :label="t('fields.vatRate')" :options="rateOptions" />
      </template>
      <FixedAccount
        v-if="transaction"
        :accounts="accounts.data.value ?? []"
        :account-id="transaction.money_account_id"
      />
      <SelectField v-else v-model="account" :label="t('fields.moneyAccount')" :options="accountOptions" />
      <TextField
        v-model="from"
        type="date"
        :label="t('fields.serviceFrom')"
        :hint="t('otherIncome.periodHint')"
        :error="errors.from"
      />
      <TextField v-model="to" type="date" :label="t('fields.serviceTo')" :error="errors.to" />
    </template>
    <UiButton :disabled="busy || !account || !regime" type="submit">{{ t('otherIncome.record') }}</UiButton>
    <NuxtLink class="underline" :to="donePath">{{ t('dialog.cancel') }}</NuxtLink>
  </form>
  <ConfirmDialog
    v-model:open="leaving"
    :title="t('unsaved.title')"
    :description="t('unsaved.text')"
    :confirm-label="t('unsaved.leave')"
    @confirm="leave"
  />
</template>
