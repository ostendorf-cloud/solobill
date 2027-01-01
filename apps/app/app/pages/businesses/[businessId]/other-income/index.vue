<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Plus } from '@lucide/vue'
import type { Booking } from '@solobill/api-client'

const { t } = useI18n()
const notify = useNotify()
const { money, day, rate } = useFormat()
const businessId = useBusinessId().value
useHead({ title: () => t('otherIncome.title') })

const business = useBusinessQuery(businessId)
const query = useOtherIncomeQuery(businessId)
const accounts = useMoneyAccountsQuery(businessId)
const items = computed(() => query.data.value ?? [])
const writes = computed(() => canWrite(business.data.value?.role))
const combined = useCombinedState(query, business)
const status = computed<ViewStatus>(() => {
  if (combined.status.value === 'loading') return 'loading'
  if (items.value.length) return 'content'
  return combined.status.value === 'error' ? 'error' : 'empty'
})
const accountName = (id: string) => accounts.data.value?.find((account) => account.id === id)?.name ?? ''
const facts = (booking: Booking) =>
  [
    ...booking.lines.map((line) =>
      line.vat_rate_permyriad
        ? `${t(`incomeCategory.${line.category}`)}, ${t('invoices.lineVat', { rate: rate(line.vat_rate_permyriad) })}`
        : t(`incomeCategory.${line.category}`),
    ),
    accountName(booking.money_account_id),
  ]
    .filter(Boolean)
    .join(' · ')

const localePath = useLocalePath()
const record = () => navigateTo(localePath(`/businesses/${businessId}/other-income/new`))
const reversing = shallowRef<Booking | null>(null)
const reverseOpen = computed({
  get: () => reversing.value !== null,
  set: (value) => {
    if (!value) reversing.value = null
  },
})
const { reverseBooking } = useMutations()
const { busy, failure, run } = useAction()
async function reverse() {
  const booking = reversing.value
  if (booking && (await run(() => reverseBooking(businessId, booking.id))))
    notify.success(t('payments.reversedDone'))
}
</script>

<template>
  <ViewFrame
    :title="t('otherIncome.title')"
    :description="t('otherIncome.text')"
    :status="status"
    :error="combined.error.value"
    :empty-title="t('otherIncome.empty.title')"
    :empty-text="writes ? t('otherIncome.empty.text') : t('otherIncome.empty.readOnly')"
    @retry="combined.retry"
  >
    <template v-if="writes" #actions>
      <UiButton class="max-md:h-11" @click="record()">
        <Plus aria-hidden="true" />
        {{ t('otherIncome.record') }}
      </UiButton>
    </template>
    <template v-if="writes" #empty-action>
      <UiButton class="max-md:h-11" @click="record()">{{ t('otherIncome.record') }}</UiButton>
    </template>

    <ProblemAlert :error="failure" />
    <ul class="divide-y rounded-lg border bg-card">
      <li
        v-for="booking in items"
        :key="booking.id"
        class="flex flex-wrap items-center justify-between gap-3 p-4"
      >
        <div class="flex min-w-0 flex-col">
          <NuxtLink
            class="font-semibold break-words underline"
            :to="localePath(`/businesses/${businessId}/bookings/${booking.id}`)"
            >{{ booking.description }}</NuxtLink
          >
          <span class="text-sm break-words">{{ facts(booking) }}</span>
          <span class="text-sm text-muted-foreground">{{ day(booking.payment_date) }}</span>
        </div>
        <div class="flex flex-wrap items-center gap-3">
          <UiBadge v-if="booking.reverses_id" variant="outline">{{ t('payments.reversal') }}</UiBadge>
          <UiBadge v-if="booking.reversed" variant="secondary">{{ t('payments.reversed') }}</UiBadge>
          <span class="font-medium tabular-nums">{{ money(booking.gross_cents) }}</span>
          <UiButton
            v-if="writes && !booking.reversed && !booking.reverses_id"
            variant="outline"
            class="max-md:h-11"
            :disabled="busy"
            @click="reversing = booking"
          >
            {{ t('payments.reverse') }} <span class="sr-only">{{ booking.description }}</span>
          </UiButton>
        </div>
      </li>
    </ul>

    <template #dialogs>
      <ConfirmDialog
        v-model:open="reverseOpen"
        :title="t('payments.reverseTitle')"
        :description="t('payments.reverseText', { amount: money(reversing?.gross_cents ?? 0) })"
        :confirm-label="t('payments.reverse')"
        @confirm="reverse"
      />
    </template>
  </ViewFrame>
</template>
