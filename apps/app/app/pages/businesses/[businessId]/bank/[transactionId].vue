<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { BankMark, BankSuggestion, Booking } from '@solobill/api-client'

const { t } = useI18n()
const route = useRoute()
const notify = useNotify()
const localePath = useLocalePath()
const { money, day } = useFormat()
const businessId = useBusinessId().value
const transactionId = String(route.params.transactionId)
useHead({ title: () => t('bank.transaction') })

const business = useBusinessQuery(businessId)
const query = useBankTransactionQuery(businessId, transactionId)
const accounts = useMoneyAccountsQuery(businessId)
const store = useFileStoreQuery()
const { status, error, retry } = useCombinedState(business, query, accounts)
const writes = computed(() => canWrite(business.data.value?.role))
const transaction = computed(() => query.data.value?.transaction)
const bookings = computed(() => query.data.value?.bookings ?? [])
const suggestions = computed(() => query.data.value?.suggestions ?? [])
const rest = computed(() => transaction.value?.rest_cents ?? 0)
const accountName = computed(
  () => accounts.data.value?.find((account) => account.id === transaction.value?.money_account_id)?.name,
)
const facts = computed(() => {
  const item = transaction.value
  if (!item) return []
  return [
    { label: t('bank.fields.amount'), value: money(item.amount_cents) },
    { label: t('bank.fields.rest'), value: money(item.rest_cents) },
    { label: t('bank.fields.bookingDate'), value: day(item.booking_date) },
    { label: t('bank.fields.valueDate'), value: item.value_date ? day(item.value_date) : '' },
    { label: t('bank.fields.name'), value: item.counterparty_name },
    { label: t('bank.fields.identifier'), value: item.counterparty_identifier },
    { label: t('bank.fields.purpose'), value: item.purpose },
    { label: t('bank.fields.reference'), value: item.bank_reference },
    { label: t('bank.fields.code'), value: item.bank_code },
    { label: t('fields.moneyAccount'), value: accountName.value ?? '' },
  ].filter((fact) => fact.value)
})

const { matchBooking, unmatchBooking, markBankTransaction, reverseBooking } = useMutations()
const { busy, failure, run } = useAction()
async function match(booking: Booking) {
  if (await run(() => matchBooking(businessId, booking.id, transactionId))) notify.success(t('bank.matched'))
}
async function unmatch(booking: Booking) {
  if (await run(() => unmatchBooking(businessId, booking.id))) notify.success(t('bank.unmatched'))
}
async function mark(value: BankMark) {
  if (await run(() => markBankTransaction(businessId, transactionId, value)))
    notify.success(value === 'none' ? t('bank.markRemoved') : t('bank.marked'))
}

const reversing = shallowRef<Booking | null>(null)
const reverseOpen = computed({
  get: () => reversing.value !== null,
  set: (value) => {
    if (!value) reversing.value = null
  },
})
async function reverse() {
  const booking = reversing.value
  if (booking && (await run(() => reverseBooking(businessId, booking.id))))
    notify.success(t('payments.reversedDone'))
}

const invoice = shallowRef<{ id: string; openCents: number } | null>(null)
const paying = ref(false)
function pay(id: string, openCents: number) {
  invoice.value = { id, openCents }
  paying.value = true
}
const payInvoice = (suggestion: BankSuggestion) => pay(suggestion.invoice!.id, suggestion.invoice!.open_cents)

const choosingInvoice = ref(false)
const income = () =>
  navigateTo({
    path: localePath(`/businesses/${businessId}/other-income/new`),
    query: { transaction: transactionId },
  })
const choosingReceipt = ref(false)
const uploading = ref(false)
const ready = computed(() => store.data.value?.state === 'ready')
const book = (receipt: string) =>
  navigateTo({
    path: localePath(`/businesses/${businessId}/expenses/new`),
    query: { receipt, transaction: transactionId },
  })

const reasons = (suggestion: BankSuggestion) =>
  suggestion.reasons.map((reason) => t(`bank.reason.${reason}`)).join(' · ')
</script>

<template>
  <ViewFrame
    :title="transaction?.counterparty_name || t('bank.transaction')"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/bank`), label: t('nav.bank') }"
    @retry="retry"
  >
    <template v-if="transaction" #actions>
      <BankStateBadge :transaction="transaction" />
    </template>

    <template v-if="transaction && business.data.value">
      <ProblemAlert :error="failure" />

      <section class="flex flex-col gap-3" aria-labelledby="bank-bookings">
        <h2 id="bank-bookings" class="font-semibold">{{ t('bank.bookings') }}</h2>
        <p v-if="!bookings.length" class="text-sm text-muted-foreground">{{ t('bank.noBookings') }}</p>
        <ul v-else class="divide-y rounded-lg border bg-card">
          <li v-for="booking in bookings" :key="booking.id" class="flex flex-col gap-3 p-4">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div class="flex min-w-0 flex-col">
                <NuxtLink
                  v-if="booking.kind !== 'payment'"
                  class="font-medium break-words underline"
                  :to="localePath(`/businesses/${businessId}/bookings/${booking.id}`)"
                  >{{ booking.description }}</NuxtLink><span v-else class="font-medium break-words">{{
                  booking.description
                }}</span>
                <span class="text-sm text-muted-foreground">
                  {{ t(`bank.kind.${booking.kind}`) }} · {{ day(booking.payment_date) }}
                </span>
              </div>
              <div class="flex flex-wrap items-center gap-3">
                <UiBadge v-if="booking.reversed" variant="secondary">{{ t('payments.reversed') }}</UiBadge>
                <span class="font-medium tabular-nums">{{ money(booking.gross_cents) }}</span>
              </div>
            </div>
            <div v-if="writes && !booking.reversed && !booking.reverses_id" class="flex flex-wrap gap-3">
              <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="unmatch(booking)">
                {{ t('bank.removeMatch') }} <span class="sr-only">{{ booking.description }}</span>
              </UiButton>
              <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="reversing = booking">
                {{ t('payments.reverse') }} <span class="sr-only">{{ booking.description }}</span>
              </UiButton>
            </div>
          </li>
        </ul>
      </section>

      <section v-if="suggestions.length" class="flex flex-col gap-3" aria-labelledby="bank-suggestions">
        <h2 id="bank-suggestions" class="font-semibold">{{ t('bank.suggestions') }}</h2>
        <ul class="divide-y rounded-lg border bg-card">
          <li
            v-for="suggestion in suggestions"
            :key="suggestion.invoice?.id ?? suggestion.booking?.id"
            class="flex flex-wrap items-center justify-between gap-3 p-4"
          >
            <div class="flex min-w-0 flex-col">
              <span class="font-medium break-words">
                <template v-if="suggestion.invoice">
                  {{
                    t('bank.invoiceTitle', {
                      number: suggestion.invoice.number,
                      customer: suggestion.invoice.customer_name,
                    })
                  }}
                </template>
                <template v-else>{{ suggestion.booking?.description }}</template>
              </span>
              <span class="text-sm">
                <template v-if="suggestion.invoice">
                  {{ t('bank.openAmount', { amount: money(suggestion.invoice.open_cents) }) }}
                </template>
                <template v-else-if="suggestion.booking">
                  {{ t(`bank.kind.${suggestion.booking.kind}`) }} ·
                  {{ day(suggestion.booking.payment_date) }} · {{ money(suggestion.amount_cents) }}
                </template>
              </span>
              <span class="text-sm text-muted-foreground">{{ reasons(suggestion) }}</span>
            </div>
            <template v-if="writes">
              <UiButton v-if="suggestion.invoice" class="max-md:h-11" @click="payInvoice(suggestion)">
                {{ rest < 0 ? t('payments.refund') : t('payments.record') }}
                <span class="sr-only">{{ suggestion.invoice.number }}</span>
              </UiButton>
              <UiButton
                v-else-if="suggestion.booking"
                class="max-md:h-11"
                :disabled="busy"
                @click="match(suggestion.booking)"
              >
                {{ t('bank.confirmMatch') }} <span class="sr-only">{{ suggestion.booking.description }}</span>
              </UiButton>
            </template>
          </li>
        </ul>
      </section>

      <section v-if="writes && rest !== 0" class="flex flex-col gap-3" aria-labelledby="bank-rest">
        <h2 id="bank-rest" class="font-semibold">{{ t('bank.restTitle', { amount: money(rest) }) }}</h2>
        <FileStoreNotice v-if="rest < 0" :state="store.data.value?.state" />
        <div class="flex flex-wrap gap-3">
          <UiButton variant="outline" class="max-md:h-11" @click="choosingInvoice = true">
            {{ rest < 0 ? t('bank.refundInvoice') : t('bank.payInvoice') }}
          </UiButton>
          <UiButton v-if="rest > 0" variant="outline" class="max-md:h-11" @click="income()">
            {{ t('otherIncome.record') }}
          </UiButton>
          <UiButton
            v-else
            variant="outline"
            class="max-md:h-11"
            :disabled="!ready"
            @click="choosingReceipt = true"
          >
            {{ t('expenses.book') }}
          </UiButton>
          <template v-if="transaction.mark === 'none'">
            <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="mark('transfer')">
              {{ t('bank.markTransfer') }}
            </UiButton>
            <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="mark('private')">
              {{ t('bank.markPrivate') }}
            </UiButton>
          </template>
          <UiButton v-else variant="outline" class="max-md:h-11" :disabled="busy" @click="mark('none')">
            {{ t('bank.removeMark') }}
          </UiButton>
        </div>
      </section>
    </template>

    <template #dialogs>
      <template v-if="writes && transaction && business.data.value">
        <BankInvoiceDialog
          v-if="choosingInvoice"
          v-model:open="choosingInvoice"
          :business-id="businessId"
          :rest-cents="rest"
          @chosen="pay($event.id, $event.openCents)"
        />
        <PaymentDialog
          v-if="paying && invoice"
          :key="invoice.id"
          v-model:open="paying"
          :business="business.data.value"
          :invoice-id="invoice.id"
          :accounts="accounts.data.value ?? []"
          :refund="rest < 0"
          :open-cents="invoice.openCents"
          :transaction="transaction"
        />

        <ReceiptChooseDialog
          v-model:open="choosingReceipt"
          :business-id="businessId"
          :ready="ready"
          @chosen="book"
          @upload="uploading = true"
        />
        <ReceiptUploadDialog
          v-if="store.data.value"
          v-model:open="uploading"
          :business-id="businessId"
          :store="store.data.value"
          @uploaded="book"
        />
      </template>
      <ConfirmDialog
        v-model:open="reverseOpen"
        :title="t('payments.reverseTitle')"
        :description="t('payments.reverseText', { amount: money(reversing?.gross_cents ?? 0) })"
        :confirm-label="t('payments.reverse')"
        @confirm="reverse"
      />
    </template>
    <template v-if="transaction && business.data.value" #aside>
      <dl class="grid gap-3 rounded-lg border bg-card p-4 sm:grid-cols-2">
        <div v-for="fact in facts" :key="fact.label" class="flex min-w-0 flex-col">
          <dt class="text-sm text-muted-foreground">{{ fact.label }}</dt>
          <dd class="break-words tabular-nums">{{ fact.value }}</dd>
        </div>
      </dl>
    </template>
  </ViewFrame>
</template>
