<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Upload } from '@lucide/vue'
import type { Booking } from '@solobill/api-client'

const { t } = useI18n()
const notify = useNotify()
const localePath = useLocalePath()
const { money, day, rate } = useFormat()
const businessId = useBusinessId().value
useHead({ title: () => t('expenses.title') })

const business = useBusinessQuery(businessId)
const query = useExpensesQuery(businessId)
const accounts = useMoneyAccountsQuery(businessId)
const store = useFileStoreQuery()
const ready = computed(() => store.data.value?.state === 'ready')
const receipts = useOpenReceiptsQuery(businessId, ready)

const items = computed(() => query.data.value ?? [])
const open = computed(() => (ready.value ? (receipts.data.value ?? []) : []))
const writes = computed(() => canWrite(business.data.value?.role))
const error = computed(
  () => query.error.value ?? business.error.value ?? store.error.value ?? receipts.error.value,
)
const status = computed<ViewStatus>(() => {
  const waiting =
    query.status.value === 'pending' ||
    business.status.value === 'pending' ||
    store.status.value === 'pending' ||
    (ready.value && receipts.status.value === 'pending')
  if (waiting) return 'loading'
  if (items.value.length || open.value.length || (store.data.value && !ready.value)) return 'content'
  return error.value ? 'error' : 'empty'
})
function retry() {
  void query.refetch()
  void business.refetch()
  void store.refetch()
  if (ready.value) void receipts.refetch()
}

const newExpense = (receipt: string) => ({
  path: localePath(`/businesses/${businessId}/expenses/new`),
  query: { receipt },
})
const accountName = (id: string) => accounts.data.value?.find((account) => account.id === id)?.name ?? ''
const facts = (booking: Booking) =>
  [
    booking.payee,
    ...booking.lines.map((line) =>
      line.vat_rate_permyriad
        ? `${t(`expenseCategory.${line.category}`)}, ${t('invoices.lineVat', { rate: rate(line.vat_rate_permyriad) })}`
        : t(`expenseCategory.${line.category}`),
    ),
    accountName(booking.money_account_id),
  ]
    .filter(Boolean)
    .join(' · ')

const uploading = ref(false)
const dropped = shallowRef<File>()
function drop(event: DragEvent) {
  if (!writes.value || !ready.value || uploading.value) return
  const file = event.dataTransfer?.files[0]
  if (file) {
    dropped.value = file
    uploading.value = true
  }
}
watch(uploading, (open) => {
  if (!open) dropped.value = undefined
})
const uploaded = (receiptId: string) => navigateTo(newExpense(receiptId))

const download = useReceiptDownload()
const downloading = useAction()
const save = (receiptId: string) => downloading.run(() => download(businessId, receiptId))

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
    :title="t('expenses.title')"
    :description="t('expenses.text')"
    :status="status"
    :error="error"
    :empty-title="t('expenses.empty.title')"
    :empty-text="writes ? t('expenses.empty.text') : t('expenses.empty.readOnly')"
    @dragover.prevent
    @drop.prevent="drop"
    @retry="retry"
  >
    <template v-if="writes" #actions>
      <UiButton as-child variant="outline"
        ><NuxtLink :to="localePath(`/businesses/${businessId}/expenses/new`)">{{
          t('viewer.choose')
        }}</NuxtLink></UiButton
      >
      <UiButton class="max-md:h-11" :disabled="!ready" @click="uploading = true">
        <Upload aria-hidden="true" />
        {{ t('receipts.upload') }}
      </UiButton>
    </template>
    <template v-if="writes" #empty-action>
      <UiButton class="max-md:h-11" @click="uploading = true">{{ t('receipts.upload') }}</UiButton>
    </template>

    <FileStoreNotice :state="store.data.value?.state" />
    <ProblemAlert :error="failure ?? downloading.failure.value" />

    <section v-if="open.length" class="flex flex-col gap-3" aria-labelledby="open-receipts">
      <h2 id="open-receipts" class="font-semibold">{{ t('receipts.open') }}</h2>
      <ul class="divide-y rounded-lg border bg-card">
        <li
          v-for="receipt in open"
          :key="receipt.id"
          class="flex flex-wrap items-center justify-between gap-3 p-4"
        >
          <div class="flex min-w-0 flex-col">
            <span class="font-medium break-all">{{ receipt.name || t('receipts.unnamed') }}</span>
            <span class="text-sm text-muted-foreground">
              {{ t('receipts.uploadedOn', { date: day(todayInBerlin(new Date(receipt.created_at))) }) }}
            </span>
          </div>
          <div class="flex flex-wrap items-center gap-3">
            <UiButton
              variant="outline"
              class="max-md:h-11"
              :disabled="downloading.busy.value"
              @click="save(receipt.id)"
            >
              {{ t('receipts.download') }} <span class="sr-only">{{ receipt.name }}</span>
            </UiButton>
            <UiButton v-if="writes" as-child class="max-md:h-11">
              <NuxtLink :to="newExpense(receipt.id)">
                {{ t('expenses.book') }} <span class="sr-only">{{ receipt.name }}</span>
              </NuxtLink>
            </UiButton>
          </div>
        </li>
      </ul>
    </section>

    <ul v-if="items.length" class="divide-y rounded-lg border bg-card">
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
            v-if="booking.receipt_id"
            variant="outline"
            class="max-md:h-11"
            :disabled="!ready || downloading.busy.value"
            @click="save(booking.receipt_id)"
          >
            {{ t('receipts.receipt') }} <span class="sr-only">{{ booking.description }}</span>
          </UiButton>
          <UiButton
            v-if="writes && ready && booking.receipt_id && booking.reversed"
            as-child
            variant="outline"
            class="max-md:h-11"
          >
            <NuxtLink :to="newExpense(booking.receipt_id)">
              {{ t('expenses.again') }} <span class="sr-only">{{ booking.description }}</span>
            </NuxtLink>
          </UiButton>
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
      <ReceiptUploadDialog
        v-if="store.data.value"
        v-model:open="uploading"
        :initial="dropped"
        :business-id="businessId"
        :store="store.data.value"
        @uploaded="uploaded"
      />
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
