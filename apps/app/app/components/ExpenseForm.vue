<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Plus, Trash2 } from '@lucide/vue'
import {
  expenseCategories,
  type BankTransaction,
  type Business,
  type ExpenseCategory,
  type ExpenseProposal,
} from '@solobill/api-client'

// Books the money paid for a receipt. The rates follow the VAT regime of the end of the service
// period, or of the payment date without one. The tax is computed until the person types another.
// A received e-invoice proposes what it says. The person still chooses the category and the account.
const props = defineProps<{
  business: Business
  receiptId: string
  initialReceipt: string
  proposal?: ExpenseProposal
  /** The bank transaction that paid. Its rest, day, text and account fill the form. */
  transaction?: BankTransaction
}>()
const { t, locale } = useI18n()
const notify = useNotify()
const localePath = useLocalePath()
const { rate: percent, money } = useFormat()
const { recordExpense } = useMutations()
const { busy, failure, run } = useAction()
const businessId = props.business.id!

const accounts = useMoneyAccountsQuery(businessId)
const periods = useVatPeriodsQuery(businessId)
const usable = computed(() => (accounts.data.value ?? []).filter((account) => !account.archived))
const accountOptions = computed(() =>
  usable.value.map((account) => ({ value: account.id, label: account.name })),
)

interface Line {
  key: number
  proposalIndex?: number
  manualRate?: boolean
  manualGross?: boolean
  manualTax?: boolean
  category: string
  rate: string
  rateBeforeDefault?: string
  gross: string
  /** Null while the person has not typed one. Without a value the computed tax applies. */
  tax: string | null
}
let keys = 0
const line = (): Line => ({ key: ++keys, category: '', rate: '', gross: '', tax: null })

const paid = props.transaction
const description = ref('')
const date = ref(paid?.booking_date ?? todayInBerlin())
const account = ref(paid?.money_account_id ?? '')
const from = ref('')
const to = ref('')
const lines = ref<Line[]>([])
const edited = new Set<string>()

// A receipt can change while its invoice is being read. Keep typed fields and
// the line order chosen by the person across both loading and replacement.
watch(
  () => props.proposal,
  (proposal) => {
    if (!edited.has('description'))
      description.value = proposal?.description.slice(0, 500) ?? (paid ? bookingText(paid) : '')
    if (!edited.has('from')) from.value = proposal?.service_date_from ?? ''
    if (!edited.has('to')) to.value = proposal?.service_date_to ?? ''
    const keepStructure = edited.has('structure')
    const proposed = proposal?.lines ?? []
    const count = keepStructure
      ? lines.value.length
      : Math.max(
          1,
          proposed.length,
          lines.value.findLastIndex(
            (entry) => entry.category || entry.manualRate || entry.manualGross || entry.manualTax,
          ) + 1,
        )
    lines.value = Array.from({ length: count }, (_, index) => {
      const entry = lines.value[index] ?? line()
      if (!keepStructure) entry.proposalIndex = index
      if (entry.proposalIndex === undefined) return entry
      const source = proposed[entry.proposalIndex]
      if (!entry.manualRate) {
        entry.rate = source ? String(source.vat_rate_permyriad) : ''
        delete entry.rateBeforeDefault
      }
      if (!entry.manualGross)
        entry.gross = source
          ? moneyInput(source.gross_cents, locale.value)
          : paid && !entry.proposalIndex
            ? moneyInput(Math.abs(paid.rest_cents), locale.value)
            : ''
      if (!entry.manualTax)
        entry.tax =
          source?.vat_rate_permyriad && !entry.manualGross && !entry.manualRate
            ? moneyInput(source.vat_cents, locale.value)
            : null
      return entry
    })
  },
  { immediate: true },
)
const errors = ref<Record<string, string>>({})
const form = useTemplateRef<HTMLFormElement>('form')

const regime = computed(() => regimeOn(periods.data.value ?? [], to.value || date.value))
const categoryOptions = computed(() => [
  { value: '', label: t('expenses.chooseCategory') },
  ...expenseCategories
    .map((value) => ({ value, label: t(`expenseCategory.${value}`) }))
    .sort((a, b) => a.label.localeCompare(b.label, locale.value)),
])
const ratesOf = (entry: Line) =>
  regime.value && entry.category ? expenseRates(regime.value, entry.category as ExpenseCategory) : []
const rateOptions = (entry: Line) =>
  ratesOf(entry).map((value) => ({ value: String(value), label: percent(value) }))
// A rate that the day or the category no longer allows gives way to the first one that they do.
watchEffect(() => {
  for (const entry of lines.value) {
    const rates = ratesOf(entry)
    if (!entry.category && entry.rateBeforeDefault !== undefined) {
      entry.rate = entry.rateBeforeDefault
      delete entry.rateBeforeDefault
    } else if (rates.length && (entry.rate === '' || !rates.includes(Number(entry.rate)))) {
      entry.rateBeforeDefault ??= entry.rate
      entry.rate = String(rates[0])
    }
  }
})
function editTax(entry: Line, value: string) {
  entry.manualTax = true
  entry.tax = value
}
function editLines(index?: number) {
  edited.add('structure')
  if (index === undefined) lines.value.push(line())
  else lines.value.splice(index, 1)
}
function chooseRate(entry: Line, rate: string) {
  entry.manualRate = true
  entry.rate = rate
  delete entry.rateBeforeDefault
}
// The accounts may arrive after the form opened.
const initialAccount = ref(account.value)
watch(
  usable,
  (items) => {
    if (!account.value && items[0]) {
      account.value = items[0].id
      initialAccount.value = account.value
    }
  },
  { immediate: true },
)

const grossOf = (entry: Line) => parseDecimal(entry.gross, locale.value, 2)
function computedTax(entry: Line): string {
  const gross = grossOf(entry)
  return gross ? moneyInput(taxInGross(gross, Number(entry.rate)), locale.value) : ''
}
const total = computed(() => lines.value.reduce((sum, entry) => sum + (grossOf(entry) ?? 0), 0))

// Where the person came from: the transaction of the bank, or the list of expenses.
const donePath = localePath(`/businesses/${businessId}/${paid ? `bank/${paid.id}` : 'expenses'}`)
const saved = ref(false)
// The lines of the booking that wait for an entry of the register.
const toRegister = shallowRef<{ booking: string; position: number; gross: number }[]>([])
const registerPath = (entry: { booking: string; position: number }) => ({
  path: localePath(`/businesses/${businessId}/assets/new`),
  query: { booking: entry.booking, position: String(entry.position) },
})
// Leaving asks only about what the person typed, not about what a proposal filled in.
const typed = () =>
  JSON.stringify([
    description.value,
    date.value,
    from.value,
    to.value,
    lines.value.map(({ category, rate, gross, tax }) => [category, rate, gross, tax]),
  ])
const untouched = typed()
const dirty = computed(
  () =>
    !saved.value &&
    (props.receiptId !== props.initialReceipt ||
      account.value !== initialAccount.value ||
      typed() !== untouched),
)
const { open: leaving, leave } = useUnsavedGuard(dirty)

function check() {
  const found: Record<string, string> = {}
  if (!description.value.trim()) found.description = messageKey('form.required')
  if (!date.value) found.date = messageKey('form.required')
  if (!from.value !== !to.value) found[from.value ? 'to' : 'from'] = messageKey('form.period')
  lines.value.forEach((entry, index) => {
    const gross = grossOf(entry)
    if (!entry.category) found[`${index}.category`] = messageKey('form.required')
    else if (
      lines.value.findIndex((other) => other.category === entry.category && other.rate === entry.rate) < index
    )
      found[`${index}.category`] = messageKey('expenses.twice')
    if (!gross) found[`${index}.gross`] = messageKey('form.amount')
    if (gross && entry.tax && Number(entry.rate) > 0) {
      const tax = parseDecimal(entry.tax, locale.value, 2)
      if (tax === null || !taxFits(gross, Number(entry.rate), tax))
        found[`${index}.tax`] = messageKey('expenses.taxOff')
    }
  })
  errors.value = found
  return Object.keys(found).length === 0
}

async function submit() {
  if (!props.receiptId || !check()) {
    await nextTick()
    form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
    return
  }
  const done = await run(async () => {
    const booking = await recordExpense(businessId, {
      description: description.value.trim(),
      payment_date: date.value,
      money_account_id: account.value,
      receipt_id: props.receiptId,
      ...(paid ? { bank_transaction_id: paid.id } : {}),
      ...(from.value ? { service_date_from: from.value, service_date_to: to.value } : {}),
      lines: lines.value.map((entry) => ({
        category: entry.category as ExpenseCategory,
        vat_rate_permyriad: Number(entry.rate),
        gross_cents: grossOf(entry)!,
        ...(entry.tax && Number(entry.rate) > 0
          ? { vat_cents: parseDecimal(entry.tax, locale.value, 2)! }
          : {}),
      })),
    })
    toRegister.value = booking.lines
      .filter((entry) => entry.category === 'asset_purchase')
      .map((entry) => ({ booking: booking.id, position: entry.position, gross: -entry.gross_cents }))
  })
  if (!done) return
  saved.value = true
  notify.success(t('expenses.saved'))
  if (!toRegister.value.length) await navigateTo(donePath)
}
</script>

<template>
  <NoMoneyAccount
    v-if="!transaction && accounts.status.value === 'success' && usable.length === 0"
    :business-id="businessId"
    :manages="canManage(business.role)"
  />
  <div v-else-if="toRegister.length" class="flex flex-col items-start gap-4">
    <p>{{ t('expenses.assetNext') }}</p>
    <UiButton
      v-for="entry in toRegister"
      :key="entry.position"
      as-child
      class="h-auto max-w-full whitespace-normal max-md:min-h-11"
    >
      <NuxtLink :to="registerPath(entry)">
        {{ t('expenses.register', { amount: money(entry.gross) }) }}
      </NuxtLink>
    </UiButton>
    <NuxtLink :to="donePath" class="inline-flex min-h-11 items-center underline underline-offset-4">
      {{ transaction ? t('bank.later') : t('expenses.later') }}
    </NuxtLink>
  </div>
  <form v-else ref="form" novalidate class="flex flex-col gap-6" @submit.prevent="submit">
    <TextField
      v-model="description"
      :label="t('fields.description')"
      :hint="t('expenses.descriptionHint')"
      :error="errors.description"
      :maxlength="500"
      required
      @update:model-value="edited.add('description')"
    />
    <TextField
      v-model="date"
      type="date"
      :label="t('fields.paymentDate')"
      :hint="t('payments.dateHint')"
      :error="errors.date"
      required
    />
    <FixedAccount
      v-if="transaction"
      :accounts="accounts.data.value ?? []"
      :account-id="transaction.money_account_id"
    />
    <SelectField v-else v-model="account" :label="t('fields.moneyAccount')" :options="accountOptions" />
    <p v-if="periods.status.value === 'success' && !regime" class="text-sm">
      {{ t('errors.code.vatRegimeMissing') }}
    </p>

    <fieldset
      v-for="(entry, index) in lines"
      :key="entry.key"
      class="grid min-w-0 items-start gap-4 rounded-lg border p-4 lg:grid-cols-2"
    >
      <legend class="px-1 text-sm font-semibold">{{ t('invoices.line', { number: index + 1 }) }}</legend>
      <SelectField
        v-model="entry.category"
        :label="t('fields.category')"
        :hint="entry.category === 'asset_purchase' ? t('expenses.assetHint') : t('expenses.categoryHint')"
        :options="categoryOptions"
        :error="errors[`${index}.category`]"
      />
      <SelectField
        v-if="ratesOf(entry).length"
        :model-value="entry.rate"
        :label="t('fields.vatRate')"
        :options="rateOptions(entry)"
        @update:model-value="chooseRate(entry, $event)"
      />
      <TextField
        v-model="entry.gross"
        inputmode="decimal"
        :label="t('fields.amount')"
        :hint="t('expenses.amountHint')"
        :error="errors[`${index}.gross`]"
        required
        @update:model-value="entry.manualGross = true"
      />
      <TextField
        v-if="Number(entry.rate) > 0"
        :model-value="entry.tax ?? computedTax(entry)"
        inputmode="decimal"
        :label="t('fields.tax')"
        :hint="t('expenses.taxHint')"
        :error="errors[`${index}.tax`]"
        @update:model-value="editTax(entry, $event)"
        @focusout="entry.tax ||= null"
      />
      <UiButton
        v-if="lines.length > 1"
        type="button"
        variant="outline"
        class="self-start h-auto max-w-full whitespace-normal max-md:min-h-11"
        @click="editLines(index)"
      >
        <Trash2 aria-hidden="true" />
        {{ t('invoices.removeLine') }} <span class="sr-only">{{ index + 1 }}</span>
      </UiButton>
    </fieldset>
    <div class="flex flex-wrap items-center justify-between gap-3">
      <UiButton
        v-if="lines.length < 50"
        type="button"
        variant="outline"
        class="h-auto max-w-full whitespace-normal max-md:min-h-11"
        @click="editLines()"
      >
        <Plus aria-hidden="true" />
        {{ t('invoices.addLine') }}
      </UiButton>
      <p class="font-medium tabular-nums">{{ t('expenses.total', { amount: money(total) }) }}</p>
    </div>

    <TextField
      v-model="from"
      type="date"
      :label="t('fields.serviceFrom')"
      :hint="t('expenses.periodHint')"
      :error="errors.from"
      @update:model-value="edited.add('from')"
    />
    <TextField
      v-model="to"
      type="date"
      :label="t('fields.serviceTo')"
      :error="errors.to"
      @update:model-value="edited.add('to')"
    />

    <ProblemAlert :error="failure ?? accounts.error.value ?? periods.error.value" />
    <div>
      <UiButton
        type="submit"
        class="h-auto max-w-full whitespace-normal max-md:min-h-11"
        :disabled="busy || !account || !regime || !receiptId"
      >
        {{ t('expenses.book') }}
      </UiButton>
    </div>
    <NuxtLink class="underline" :to="donePath">{{ t('dialog.cancel') }}</NuxtLink>
    <ConfirmDialog
      v-model:open="leaving"
      :title="t('unsaved.title')"
      :description="t('unsaved.text')"
      :confirm-label="t('unsaved.leave')"
      @confirm="leave"
    />
  </form>
</template>
