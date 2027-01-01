<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Landmark, Plus, Trash2 } from '@lucide/vue'
import {
  expenseCategories,
  type BankTransaction,
  type Business,
  type ExpenseCategory,
  type ExpenseProposal,
  type ReceivedEInvoice,
} from '@solobill/api-client'

// Books the money paid for a receipt. The rates follow the VAT regime of the end of the service
// period, or of the payment date without one. The tax is computed until the person types another.
// A received e-invoice proposes what it says. The person still chooses the category and the account.
const props = defineProps<{
  business: Business
  receiptId: string
  invoice?: ReceivedEInvoice['invoice']
  retainUntil?: string
  proposal?: ExpenseProposal
  /** The bank transaction that paid. Its rest, day, text and account fill the form. */
  transaction?: BankTransaction
}>()
const { t, locale } = useI18n()
const notify = useNotify()
const localePath = useLocalePath()
const { day, rate: percent, money } = useFormat()
const { recordExpense } = useMutations()
const { busy, failure, run } = useAction()
const businessId = props.business.id!

const accounts = useMoneyAccountsQuery(businessId)
const periods = useVatPeriodsQuery(businessId)
const usable = computed(() => (accounts.data.value ?? []).filter((account) => !account.archived))
const accountOptions = computed(() => [
  { value: '', label: t('expenses.chooseAccount') },
  ...usable.value.map((account) => ({ value: account.id, label: account.name })),
])

interface Line {
  description: string
  manualDescription?: boolean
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
const line = (): Line => ({ description: '', key: ++keys, category: '', rate: '', gross: '', tax: null })

const paid = props.transaction
const payee = ref('')
const date = ref(paid?.booking_date ?? '')
const account = ref(paid?.money_account_id ?? '')
const from = ref('')
const to = ref('')
const lines = ref<Line[]>([])
const edited = reactive(new Set<string>())

const sourceOf = (entry: Line) =>
  entry.proposalIndex === undefined ? undefined : props.proposal?.lines[entry.proposalIndex]
/** The tax on the invoice, which can differ from the computed one. It belongs to its gross and rate. */
function proposedTax(entry: Line): string | null {
  const source = sourceOf(entry)
  return source?.vat_rate_permyriad && !entry.manualGross && !entry.manualRate
    ? moneyInput(source.vat_cents, locale.value)
    : null
}

// A receipt can change while its invoice is being read. Keep typed fields and
// the line order chosen by the person across both loading and replacement.
watch(
  [() => props.proposal, () => props.invoice, () => props.receiptId],
  ([proposal, invoice]) => {
    if (!edited.has('payee'))
      payee.value = invoice?.seller.name.trim().slice(0, 500) || paid?.counterparty_name.slice(0, 500) || ''
    const item = invoice?.line_count === 1 && proposal?.lines.length === 1 ? invoice.lines[0] : undefined
    const text =
      item?.name.trim() ||
      item?.description.trim() ||
      proposal?.description ||
      (paid ? bookingText(paid) : '')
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
            (entry) =>
              entry.category ||
              entry.manualDescription ||
              entry.manualRate ||
              entry.manualGross ||
              entry.manualTax,
          ) + 1,
        )
    lines.value = Array.from({ length: count }, (_, index) => {
      const entry = lines.value[index] ?? line()
      if (!keepStructure) entry.proposalIndex = index
      if (entry.proposalIndex === undefined) return entry
      const source = proposed[entry.proposalIndex]
      if (!entry.manualDescription) entry.description = entry.proposalIndex === 0 ? text.slice(0, 500) : ''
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
      if (!entry.manualTax) entry.tax = proposedTax(entry)
      return entry
    })
  },
  { immediate: true },
)
const errors = ref<Record<string, string>>({})
const form = useTemplateRef<HTMLFormElement>('form')

const regime = computed(() => regimeOn(periods.data.value ?? [], to.value || date.value || todayInBerlin()))
const categoryOptions = computed(() => [
  { value: '', label: t('expenses.chooseCategory') },
  ...expenseCategories
    .map((value) => ({ value, label: t(`expenseCategory.${value}`) }))
    .sort((a, b) => a.label.localeCompare(b.label, locale.value)),
])
const ratesOf = (entry: Line) =>
  regime.value && entry.category ? expenseRates(regime.value, entry.category as ExpenseCategory) : []
const rateOptions = (entry: Line) =>
  (entry.category ? ratesOf(entry) : entry.rate ? [Number(entry.rate)] : []).map((value) => ({
    value: String(value),
    label:
      value && grossOf(entry)
        ? percent(value) +
          ' · ' +
          money(
            String(value) === entry.rate && entry.tax
              ? (parseDecimal(entry.tax, locale.value, 2) ?? 0)
              : taxInGross(grossOf(entry)!, value),
          )
        : percent(value),
  }))
function restoreRate(entry: Line) {
  entry.rate = entry.rateBeforeDefault!
  delete entry.rateBeforeDefault
  if (!entry.manualTax) entry.tax = proposedTax(entry)
}
// A rate that the day or the category no longer allows gives way to the first one that they do.
// It comes back with the tax of the invoice once they allow it again.
watchEffect(() => {
  for (const entry of lines.value) {
    const rates = ratesOf(entry)
    if (
      entry.rateBeforeDefault !== undefined &&
      (!entry.category || (entry.rateBeforeDefault && rates.includes(Number(entry.rateBeforeDefault))))
    ) {
      restoreRate(entry)
    } else if (rates.length && (entry.rate === '' || !rates.includes(Number(entry.rate)))) {
      entry.rateBeforeDefault ??= entry.rate
      entry.rate = String(rates[0])
      if (!entry.manualTax) entry.tax = null
    }
  }
})
const lineTitle = (index: number) =>
  lines.value.length > 1 ? t('invoices.line', { number: index + 1 }) : t('expenses.line')
function editGross(entry: Line) {
  entry.manualGross = true
  if (!entry.manualTax) entry.tax = null
}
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
  if (!entry.manualTax) entry.tax = null
  entry.manualRate = true
  entry.rate = rate
  delete entry.rateBeforeDefault
}
const marked = (filled: boolean) =>
  filled
    ? {
        class:
          '[&_input]:border-primary [&_[data-slot=input-group]]:border-primary [&_select]:border-primary [&_[data-slot=field-description]]:sr-only',
        hint: t('expenses.source'),
      }
    : {}
const markedPayee = computed(() => !!props.invoice?.seller.name.trim() && !edited.has('payee'))
const fills = computed(
  () =>
    markedPayee.value ||
    (!!from.value && !edited.has('from')) ||
    (!!to.value && !edited.has('to')) ||
    lines.value.some(
      (l) =>
        sourceOf(l) &&
        (!l.manualGross ||
          (!l.manualRate && l.rateBeforeDefault === undefined) ||
          (!l.manualDescription && !!l.description) ||
          (!l.manualTax && !!l.tax)),
    ),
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
const bank = useBankTransactionsQuery(businessId, 'open', () => !paid && !!date.value && total.value > 0)
const matches = computed(() =>
  paid || bank.error.value
    ? []
    : expenseMatches(bank.data.value ?? [], date.value, total.value, account.value),
)
// The account and the purpose appear only when a person needs them to tell payments apart.
const matchText = (item: BankTransaction) =>
  [
    day(item.booking_date),
    matches.value.length > 1 ? bookingText(item) : item.counterparty_name || bookingText(item),
    money(-item.rest_cents),
    account.value ? '' : usable.value.find((entry) => entry.id === item.money_account_id)?.name,
  ]
    .filter(Boolean)
    .join(' · ')
const assigned = ref('')
const stale = ref(false)
function assign(item?: BankTransaction) {
  assigned.value = item?.id ?? ''
  if (item) account.value = item.money_account_id
  stale.value = false
}
watch(matches, (items) => {
  if (assigned.value && !items.some((item) => item.id === assigned.value)) {
    assigned.value = ''
    stale.value = true
  }
})
const dirty = computed(
  () =>
    !saved.value &&
    (account.value !== (paid?.money_account_id ?? '') ||
      date.value !== (paid?.booking_date ?? '') ||
      !!assigned.value ||
      (edited.has('payee') && payee.value !== (props.invoice?.seller.name ?? '')) ||
      (edited.has('from') && from.value !== (props.proposal?.service_date_from ?? '')) ||
      (edited.has('to') && to.value !== (props.proposal?.service_date_to ?? '')) ||
      lines.value.length !== Math.max(1, props.proposal?.lines.length ?? 0) ||
      lines.value.some(
        (l) => !!l.category || l.manualRate || l.manualGross || l.manualTax || l.manualDescription,
      )),
)
const { open: leaving, leave } = useUnsavedGuard(dirty, { allowSamePath: true })
const canSubmit = computed(
  () =>
    !busy.value && (!!paid || usable.value.length > 0) && !!regime.value && !!props.receiptId && !saved.value,
)
defineExpose({ canSubmit, saved })

function check() {
  const found: Record<string, string> = {}
  if (!payee.value.trim()) found.payee = messageKey('form.required')
  if (!date.value) found.date = messageKey('form.required')
  if (!account.value) found.account = messageKey('form.required')
  if (!from.value !== !to.value) found[from.value ? 'to' : 'from'] = messageKey('form.period')
  lines.value.forEach((entry, index) => {
    const gross = grossOf(entry)
    if (!entry.description.trim()) found[`${index}.description`] = messageKey('form.required')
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
  if (!canSubmit.value || !check()) {
    await nextTick()
    form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
    return
  }
  const pending = assigned.value
  const receipt = props.receiptId
  let booked = false
  const done = await run(async () => {
    if (pending) {
      const result = await bank.refetch()
      if (
        result.error ||
        assigned.value !== pending ||
        receipt !== props.receiptId ||
        !expenseMatches(result.data ?? [], date.value, total.value, account.value).some(
          (item) => item.id === pending,
        )
      ) {
        stale.value = true
        return
      }
    }
    if (!check() || receipt !== props.receiptId) return
    const booking = await recordExpense(businessId, {
      payee: payee.value.trim(),
      description: lines.value[0]!.description.trim(),
      payment_date: date.value,
      money_account_id: account.value,
      receipt_id: props.receiptId,
      bank_transaction_id: paid?.id || pending || undefined,
      ...(from.value ? { service_date_from: from.value, service_date_to: to.value } : {}),
      lines: lines.value.map((entry) => ({
        description: entry.description.trim(),
        category: entry.category as ExpenseCategory,
        vat_rate_permyriad: Number(entry.rate),
        gross_cents: grossOf(entry)!,
        ...(entry.tax && Number(entry.rate) > 0
          ? { vat_cents: parseDecimal(entry.tax, locale.value, 2)! }
          : {}),
      })),
    })
    booked = true
    toRegister.value = booking.lines
      .filter((entry) => entry.category === 'asset_purchase')
      .map((entry) => ({ booking: booking.id, position: entry.position, gross: -entry.gross_cents }))
  })
  if (!done || !booked) return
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
  <form
    v-else
    id="expense"
    ref="form"
    novalidate
    class="flex min-w-0 flex-col gap-4 [&_[data-invalid=false]>label]:text-muted-foreground dark:[&_[data-slot=input-group]]:bg-transparent dark:[&_input]:bg-transparent dark:[&_select]:bg-transparent"
    @submit.prevent="submit"
  >
    <p v-if="fills" class="rounded-lg border border-primary/40 bg-primary/10 p-3 text-sm">
      {{ t('received.proposed') }}
    </p>
    <TextField
      v-model="payee"
      v-bind="marked(markedPayee)"
      :label="t('expenses.payee')"
      :error="errors.payee"
      :maxlength="500"
      required
      @update:model-value="edited.add('payee')"
    />
    <div class="grid min-w-0 grid-cols-2 items-start gap-3">
      <TextField v-model="date" type="date" :label="t('expenses.paidOn')" :error="errors.date" required />
      <FixedAccount
        v-if="transaction"
        :accounts="accounts.data.value ?? []"
        :account-id="transaction.money_account_id"
        :label="t('expenses.paidFrom')"
      />
      <SelectField
        v-else
        v-model="account"
        :label="t('expenses.paidFrom')"
        :options="accountOptions"
        :error="errors.account"
      />
    </div>
    <p v-if="date && periods.status.value === 'success' && !regime" class="text-sm">
      {{ t('errors.code.vatRegimeMissing') }}
    </p>
    <fieldset
      v-for="(entry, index) in lines"
      :key="entry.key"
      class="grid min-w-0 grid-cols-2 items-start gap-3 border-t pt-4"
    >
      <legend class="sr-only">{{ lineTitle(index) }}</legend>
      <h2 class="col-span-2 font-semibold">{{ lineTitle(index) }}</h2>
      <div class="col-span-2">
        <TextField
          v-model="entry.description"
          v-bind="marked(!!sourceOf(entry) && !!entry.description && !entry.manualDescription)"
          :label="t('expenses.purpose')"
          :maxlength="500"
          required
          :error="errors[`${index}.description`]"
          @update:model-value="entry.manualDescription = true"
        />
      </div>
      <SelectField
        v-model="entry.category"
        class="col-span-2"
        :label="t('fields.category')"
        :hint="entry.category === 'asset_purchase' ? t('expenses.assetHint') : undefined"
        :options="categoryOptions"
        :error="errors[`${index}.category`]"
      />
      <TextField
        v-model="entry.gross"
        v-bind="marked(!!sourceOf(entry) && !entry.manualGross)"
        inputmode="decimal"
        :label="t('expenses.amount')"
        suffix="€"
        :error="errors[`${index}.gross`]"
        required
        @update:model-value="editGross(entry)"
      />
      <SelectField
        :model-value="entry.rate"
        v-bind="marked(!!sourceOf(entry) && entry.rateBeforeDefault === undefined && !entry.manualRate)"
        :label="t('expenses.vat')"
        :options="rateOptions(entry)"
        @update:model-value="chooseRate(entry, $event)"
      />
      <details v-if="Number(entry.rate) > 0" class="col-span-2 text-sm" :open="!!errors[`${index}.tax`]">
        <summary class="cursor-pointer text-muted-foreground max-md:min-h-11">
          {{ t('fields.tax') }} · {{ entry.tax ?? computedTax(entry) }}
        </summary>
        <TextField
          :model-value="entry.tax ?? computedTax(entry)"
          v-bind="marked(!!sourceOf(entry) && !entry.manualTax && !!entry.tax)"
          inputmode="decimal"
          :label="t('fields.tax')"
          :error="errors[`${index}.tax`]"
          @update:model-value="editTax(entry, $event)"
          @focusout="entry.tax ||= null"
        />
        <p>{{ t('expenses.taxHint') }}</p>
      </details>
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
        :aria-label="t('invoices.addLine')"
        @click="editLines()"
      >
        <Plus aria-hidden="true" />
        {{ t('expenses.line') }}
      </UiButton>
    </div>
    <p class="flex flex-wrap justify-between border-t pt-4 font-semibold tabular-nums">
      {{ t('expenses.total') }} <span>{{ money(total) }}</span>
    </p>

    <div
      v-for="item in matches.filter((m) => !assigned || m.id === assigned)"
      :key="item.id"
      class="grid grid-cols-[2.25rem_minmax(0,1fr)] items-center gap-x-4 gap-y-3 rounded-xl border bg-card px-4 py-3 md:grid-cols-[2.25rem_minmax(0,1fr)_auto]"
    >
      <Landmark aria-hidden="true" class="size-9 rounded-lg bg-mark-green p-2 text-mark-foreground" />
      <div class="min-w-0 text-sm break-words">
        <strong>{{ assigned ? t('expenses.assigned') : t('expenses.match') }}</strong>
        <p class="text-muted-foreground">{{ matchText(item) }}</p>
      </div>
      <UiButton
        type="button"
        variant="outline"
        class="max-md:col-start-2 max-md:min-h-11 max-md:justify-self-start"
        @click="assign(assigned ? undefined : item)"
        >{{ assigned ? t('bank.removeMatch') : t('expenses.assign') }}</UiButton
      >
    </div>
    <p v-if="stale" role="alert">{{ t('expenses.stale') }}</p>
    <p v-if="retainUntil" class="text-sm text-muted-foreground">
      {{ t('expenses.kept', { date: day(lastKeptDay(retainUntil)) }) }}
    </p>
    <details class="text-sm" :open="!!errors.from || !!errors.to || !!proposal?.service_date_from">
      <summary class="cursor-pointer text-muted-foreground max-md:min-h-11">{{ t('expenses.more') }}</summary>
      <p>
        {{ t('expenses.descriptionHint') }} {{ t('expenses.amountHint') }} {{ t('expenses.categoryHint') }}
        {{ t('expenses.periodHint') }}
      </p>
      <TextField
        v-model="from"
        type="date"
        :label="t('fields.serviceFrom')"
        v-bind="marked(!!from && !edited.has('from'))"
        :error="errors.from"
        @update:model-value="edited.add('from')"
      />
      <TextField
        v-model="to"
        v-bind="marked(!!to && !edited.has('to'))"
        type="date"
        :label="t('fields.serviceTo')"
        :error="errors.to"
        @update:model-value="edited.add('to')"
      />
    </details>
    <ProblemAlert :error="failure ?? accounts.error.value ?? periods.error.value ?? bank.error.value" />
    <ConfirmDialog
      v-model:open="leaving"
      :title="t('unsaved.title')"
      :description="t('unsaved.text')"
      :confirm-label="t('unsaved.leave')"
      @confirm="leave"
    />
  </form>
</template>
