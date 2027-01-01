<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Banknote, CircleSlash, Undo2 } from '@lucide/vue'
import type { Booking, Business, Invoice, WriteOff } from '@solobill/api-client'

// What of an issued invoice is paid and open, its payments and its write-offs.
const props = defineProps<{
  business: Business
  invoice: Invoice
  /** The panel has the button for a payment at its top. */
  hideRecord?: boolean
}>()
const { t } = useI18n()
const notify = useNotify()
const { money, day } = useFormat()
const businessId = props.business.id!
const invoiceId = props.invoice.id

const accounts = useMoneyAccountsQuery(businessId)
const payments = usePaymentsQuery(businessId, invoiceId)
const writeOffs = useWriteOffsQuery(businessId, invoiceId)
const { status, error, retry } = useCombinedState(accounts, payments, writeOffs)
const paymentItems = computed(() => payments.data.value ?? [])
const writeOffItems = computed(() => writeOffs.data.value ?? [])
const view = computed(() =>
  status.value === 'content' && paymentItems.value.length + writeOffItems.value.length === 0
    ? 'empty'
    : status.value,
)
const writes = computed(() => canWrite(props.business.role))
const settlement = computed(() => props.invoice.settlement!)
// A free invoice has nothing that could be paid. A cancellation can still get a late payment.
const payable = computed(() => props.invoice.cancellation || props.invoice.totals.gross_cents > 0)

const accountName = (id: string) => accounts.data.value?.find((account) => account.id === id)?.name ?? ''
const kind = (booking: Booking) => {
  if (booking.reverses_id) return t('payments.reversal')
  return booking.gross_cents < 0 ? t('payments.refundKind') : t('payments.payment')
}
const written = (writeOff: WriteOff) => day(todayInBerlin(new Date(writeOff.created_at)))

const facts = computed(() => [
  { label: t('totals.gross'), value: money(props.invoice.totals.gross_cents) },
  { label: t('payments.paid'), value: money(settlement.value.paid_cents) },
  { label: t('payments.writtenOff'), value: money(settlement.value.written_off_cents) },
  settlement.value.open_cents < 0
    ? { label: t('payments.toRefund'), value: money(-settlement.value.open_cents) }
    : { label: t('payments.open'), value: money(settlement.value.open_cents) },
])

const paying = ref(false)
const refunding = ref(false)
function pay(refund: boolean) {
  refunding.value = refund
  paying.value = true
}

const writingOff = ref(false)
const reason = ref('')
const reasonError = ref<string>()
const form = useAction()
const { writeOffInvoice, reverseBooking, reverseWriteOff } = useMutations()
function startWriteOff() {
  reason.value = ''
  reasonError.value = undefined
  form.failure.value = null
  writingOff.value = true
}
async function writeOff() {
  reasonError.value = reason.value.trim() ? undefined : messageKey('form.required')
  if (reasonError.value) return
  const amount = settlement.value.open_cents
  if (await form.run(() => writeOffInvoice(businessId, invoiceId, amount, reason.value.trim()))) {
    writingOff.value = false
    notify.success(t('payments.writeOffSaved'))
  }
}

const reversing = shallowRef<{ booking: Booking } | { writeOff: WriteOff } | null>(null)
const reverseOpen = computed({
  get: () => reversing.value !== null,
  set: (value) => {
    if (!value) reversing.value = null
  },
})
const reverseText = computed(() => {
  const target = reversing.value
  if (!target) return ''
  return 'booking' in target
    ? t('payments.reverseText', { amount: money(target.booking.gross_cents) })
    : t('payments.reverseWriteOffText', { amount: money(target.writeOff.amount_cents) })
})
const { busy, failure, run } = useAction()
async function reverse() {
  const target = reversing.value
  if (!target) return
  const done = await run(() =>
    'booking' in target
      ? reverseBooking(businessId, target.booking.id)
      : reverseWriteOff(businessId, target.writeOff.id),
  )
  if (done) notify.success(t('payments.reversedDone'))
}
</script>

<template>
  <section class="flex flex-col gap-4" aria-labelledby="payments-title">
    <div class="flex flex-wrap items-center gap-3">
      <h2 id="payments-title" class="font-semibold">{{ t('payments.title') }}</h2>
      <SettlementBadge v-if="settlement.status" :status="settlement.status" />
    </div>
    <FactList :items="facts" />
    <p v-for="(entry, index) in invoice.historical_payments" :key="index">
      {{ t('pdfImport.historical') }} · {{ day(entry.date) }} · {{ money(entry.amount_cents) }}
    </p>
    <div v-if="writes" class="flex flex-wrap gap-3">
      <UiButton
        v-if="payable && !hideRecord"
        class="h-auto max-w-full whitespace-normal max-md:min-h-11"
        :disabled="busy || status !== 'content'"
        @click="pay(false)"
      >
        <Banknote aria-hidden="true" />
        {{ t('payments.record') }}
      </UiButton>
      <UiButton
        v-if="settlement.paid_cents > 0"
        variant="outline"
        class="h-auto max-w-full whitespace-normal max-md:min-h-11"
        :disabled="busy || status !== 'content'"
        @click="pay(true)"
      >
        <Undo2 aria-hidden="true" />
        {{ t('payments.refund') }}
      </UiButton>
      <UiButton
        v-if="settlement.open_cents > 0"
        variant="outline"
        class="h-auto max-w-full whitespace-normal max-md:min-h-11"
        :disabled="busy || status !== 'content'"
        @click="startWriteOff"
      >
        <CircleSlash aria-hidden="true" />
        {{ t('payments.writeOff') }}
      </UiButton>
    </div>
    <ProblemAlert :error="failure" />

    <SectionState
      :status="view"
      :error="error"
      :empty-title="t('payments.empty.title')"
      :empty-text="writes ? t('payments.empty.text') : t('payments.empty.readOnly')"
      @retry="retry"
    >
      <ul v-if="paymentItems.length > 0" class="divide-y rounded-lg border bg-card">
        <li
          v-for="booking in paymentItems"
          :key="booking.id"
          class="flex flex-wrap items-center justify-between gap-3 p-4"
        >
          <div class="flex min-w-0 flex-col">
            <span class="font-medium">{{ kind(booking) }} · {{ day(booking.payment_date) }}</span>
            <span class="text-sm break-words text-muted-foreground">{{
              accountName(booking.money_account_id)
            }}</span>
            <span v-if="booking.description" class="text-sm break-words">{{ booking.description }}</span>
          </div>
          <div class="flex flex-wrap items-center gap-3">
            <UiBadge v-if="booking.reversed" variant="secondary">{{ t('payments.reversed') }}</UiBadge>
            <span class="font-medium tabular-nums">{{ money(booking.gross_cents) }}</span>
            <UiButton
              v-if="writes && !booking.reversed && !booking.reverses_id"
              variant="outline"
              class="h-auto max-w-full whitespace-normal max-md:min-h-11"
              :disabled="busy"
              @click="reversing = { booking }"
            >
              {{ t('payments.reverse') }}
              <span class="sr-only">{{ kind(booking) }} {{ money(booking.gross_cents) }}</span>
            </UiButton>
          </div>
        </li>
      </ul>
      <template v-if="writeOffItems.length > 0">
        <h3 class="text-sm font-semibold">{{ t('payments.writeOffs') }}</h3>
        <ul class="divide-y rounded-lg border bg-card">
          <li
            v-for="entry in writeOffItems"
            :key="entry.id"
            class="flex flex-wrap items-center justify-between gap-3 p-4"
          >
            <div class="flex min-w-0 flex-col">
              <span class="font-medium">
                {{ entry.reverses_id ? t('payments.reversal') : t('payments.writeOffKind') }} ·
                {{ written(entry) }}
              </span>
              <span v-if="entry.reason" class="text-sm break-words">{{ entry.reason }}</span>
            </div>
            <div class="flex flex-wrap items-center gap-3">
              <UiBadge v-if="entry.reversed" variant="secondary">{{ t('payments.reversed') }}</UiBadge>
              <span class="font-medium tabular-nums">{{ money(entry.amount_cents) }}</span>
              <UiButton
                v-if="writes && !entry.reversed && !entry.reverses_id"
                variant="outline"
                class="h-auto max-w-full whitespace-normal max-md:min-h-11"
                :disabled="busy"
                @click="reversing = { writeOff: entry }"
              >
                {{ t('payments.reverse') }}
                <span class="sr-only">{{ t('payments.writeOffKind') }} {{ money(entry.amount_cents) }}</span>
              </UiButton>
            </div>
          </li>
        </ul>
      </template>
    </SectionState>

    <PaymentDialog
      v-model:open="paying"
      :business="business"
      :invoice-id="invoiceId"
      :accounts="accounts.data.value ?? []"
      :refund="refunding"
      :open-cents="settlement.open_cents"
    />
    <FormDialog
      v-model:open="writingOff"
      :title="t('payments.writeOff')"
      :description="t('payments.writeOffText', { amount: money(settlement.open_cents) })"
      :submit-label="t('payments.writeOff')"
      :failure="form.failure.value"
      :busy="form.busy.value"
      @submit="writeOff"
    >
      <TextField
        v-model="reason"
        :label="t('fields.reason')"
        :hint="t('payments.reasonHint')"
        :error="reasonError"
        :maxlength="500"
        required
      />
    </FormDialog>
    <ConfirmDialog
      v-model:open="reverseOpen"
      :title="t('payments.reverseTitle')"
      :description="reverseText"
      :confirm-label="t('payments.reverse')"
      @confirm="reverse"
    />
  </section>
</template>
