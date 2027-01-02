<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const businessId = useBusinessId().value
const id = String(useRoute().params.bookingId)
const { t } = useI18n()
const { money, day, rate } = useFormat()
const localePath = useLocalePath()
const business = useBusinessQuery(businessId)
const accounts = useMoneyAccountsQuery(businessId)
const query = useBookingQuery(businessId, id)
const booking = computed(() => query.data.value)
const { status, error, retry } = useCombinedState(business, query, accounts)
const expense = computed(() => booking.value?.kind === 'expense')
const paidYear = computed(() => Number(booking.value?.payment_date.slice(0, 4) ?? 0))
const assignments = useTurnOfYearQuery(businessId, paidYear)
const effectiveYear = computed(() => {
  if (assignments.status.value !== 'success' || assignments.asyncStatus.value !== 'idle') return 0
  return (
    assignments.data.value?.find((entry) => entry.booking_id === booking.value?.id)?.tax_year ??
    paidYear.value
  )
})
const statement = useStatementQuery(businessId, effectiveYear)
const editable = computed(
  () =>
    effectiveYear.value !== 0 &&
    statement.status.value === 'success' &&
    statement.asyncStatus.value === 'idle' &&
    statement.data.value?.closed === false &&
    canWrite(business.data.value?.role) &&
    booking.value?.kind !== 'payment' &&
    !booking.value?.reversed &&
    !booking.value?.reverses_id,
)
const title = computed(() => (expense.value ? t('nav.expenses') : t('otherIncome.title')))
const back = computed(() =>
  localePath(`/businesses/${businessId}/${expense.value ? 'expenses' : 'other-income'}`),
)
useHead({ title })
const selected = ref<string>()
const link = computed({
  get: () => selected.value ?? booking.value?.receipt_id ?? '',
  set: (v: string) => {
    selected.value = v
  },
})
const dirty = computed(() => link.value !== (booking.value?.receipt_id ?? ''))
const { open: leaving, leave } = useUnsavedGuard(dirty)
const { busy, failure, run } = useAction()
const { setBookingReceipt } = useMutations()
const confirming = ref(false)
const notify = useNotify()
async function save() {
  if (busy.value || !dirty.value || !editable.value || (!link.value && expense.value)) return
  if (await run(() => setBookingReceipt(businessId, id, link.value))) {
    selected.value = undefined
    notify.success(t('viewer.saved'))
  }
}
</script>
<template>
  <ViewFrame
    :title="booking?.description || title"
    :status="status"
    :error="error"
    :back="{ to: back, label: title }"
    @retry="retry"
  >
    <template #document
      ><ReceiptPanel v-model="link" :business-id="businessId" :editable="editable && !busy"
    /></template>
    <template v-if="booking">
      <ProblemAlert :error="assignments.error.value ?? statement.error.value" />
      <UiBadge v-if="statement.data.value?.closed"
        >{{ t('taxYear.closedBadge') }} · {{ effectiveYear }}</UiBadge
      >
      <UiBadge v-if="booking.reversed">{{ t('payments.reversed') }}</UiBadge>
      <UiBadge v-if="booking.reverses_id">{{ t('payments.reversal') }}</UiBadge>
      <p>
        {{ day(booking.payment_date) }} ·
        {{ accounts.data.value?.find((a) => a.id === booking?.money_account_id)?.name }}
      </p>
      <p v-if="booking.service_date_from && booking.service_date_to">
        {{ day(booking.service_date_from) }} – {{ day(booking.service_date_to) }}
      </p>
      <ul class="divide-y">
        <li v-if="expense && booking.payee">{{ t('expenses.payee') }} · {{ booking.payee }}</li>
        <li v-for="line in booking.lines" :key="line.position" class="py-2">
          <span v-if="expense && line.description">{{ line.description }} · </span
          >{{ expense ? t(`expenseCategory.${line.category}`) : t(`incomeCategory.${line.category}`) }} ·
          {{ t('viewer.vat') }} {{ rate(line.vat_rate_permyriad) }} · {{ money(line.vat_cents) }} ·
          {{ money(line.gross_cents) }}
        </li>
      </ul>
      <strong>{{ money(booking.gross_cents) }}</strong>
      <ProblemAlert :error="failure" />
      <UiButton
        v-if="editable"
        :disabled="busy || !dirty || (expense && !link)"
        @click="link ? save() : (confirming = true)"
        >{{ t('viewer.save') }}</UiButton
      >
      <NuxtLink class="underline" :to="back">{{ t('dialog.cancel') }}</NuxtLink>
      <ConfirmDialog
        v-model:open="confirming"
        :title="t('viewer.detach')"
        :description="t('viewer.keep')"
        :confirm-label="t('viewer.remove')"
        @confirm="save"
      />
      <ConfirmDialog
        v-model:open="leaving"
        :title="t('unsaved.title')"
        :description="t('unsaved.text')"
        :confirm-label="t('unsaved.leave')"
        @confirm="leave"
      />
    </template>
  </ViewFrame>
</template>
