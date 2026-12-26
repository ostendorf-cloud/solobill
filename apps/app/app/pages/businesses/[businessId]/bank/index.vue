<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Landmark, Upload } from '@lucide/vue'
import type { BankImport } from '@solobill/api-client'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const { money, day } = useFormat()
const businessId = useBusinessId().value
useHead({ title: () => t('bank.title') })

const business = useBusinessQuery(businessId)
const transactions = useBankTransactionsQuery(businessId)
const imports = useBankImportsQuery(businessId)
const accounts = useMoneyAccountsQuery(businessId)
const writes = computed(() => canWrite(business.data.value?.role))

const combined = useCombinedState(business, transactions, imports)
const status = computed<ViewStatus>(() => {
  if (combined.status.value === 'loading') return 'loading'
  const count = (transactions.data.value?.length ?? 0) + (imports.data.value?.length ?? 0)
  if (count > 0) return 'content'
  return combined.status.value === 'error' ? 'error' : 'empty'
})

// The filter is in the address, so that a reload keeps it.
const filter = computed({
  get: (): string => parseBankFilter(route.query.show),
  set: (value) =>
    void router.replace({ query: { ...route.query, show: value === 'open' ? undefined : value } }),
})
const filterOptions = computed(() =>
  bankFilters.map((value) => ({ value, label: t(`bank.filter.${value}`) })),
)
const items = computed(() =>
  shownTransactions(transactions.data.value ?? [], parseBankFilter(route.query.show)),
)
const accountName = (id: string) => accounts.data.value?.find((account) => account.id === id)?.name ?? ''
const detail = (id: string) => localePath(`/businesses/${businessId}/bank/${id}`)

const balance = (item: BankImport) => {
  const state = balanceState(item)
  if (state === 'none') return t('bank.balance.none')
  if (state === 'unchecked') return t('bank.balance.unchecked')
  const values = {
    balance: money(item.closing_balance_cents!),
    date: day(item.closing_date!),
    difference: money(Math.abs(item.difference_cents!)),
  }
  return state === 'agrees' ? t('bank.balance.agrees', values) : t('bank.balance.differs', values)
}

const importing = ref(false)
</script>

<template>
  <ViewFrame
    :title="t('bank.title')"
    :description="t('bank.text')"
    :status="status"
    :error="combined.error.value"
    :empty-title="t('bank.empty.title')"
    :empty-text="writes ? t('bank.empty.text') : t('bank.empty.readOnly')"
    @retry="combined.retry"
  >
    <template #actions>
      <UiButton as-child variant="outline" class="max-md:h-11">
        <NuxtLink :to="localePath(`/businesses/${businessId}/bank/connection`)">
          <Landmark aria-hidden="true" />
          {{ t('bankConnection.title') }}
        </NuxtLink>
      </UiButton>
      <UiButton v-if="writes" class="max-md:h-11" @click="importing = true">
        <Upload aria-hidden="true" />
        {{ t('bank.import.title') }}
      </UiButton>
    </template>
    <template v-if="writes" #empty-action>
      <UiButton class="max-md:h-11" @click="importing = true">{{ t('bank.import.title') }}</UiButton>
    </template>

    <div class="w-full sm:w-64">
      <SelectField v-model="filter" :label="t('bank.filter.label')" :options="filterOptions" />
    </div>
    <ul v-if="items.length" class="divide-y rounded-lg border bg-card" :aria-label="t('bank.transactions')">
      <li v-for="item in items" :key="item.id">
        <NuxtLink :to="detail(item.id)" class="flex flex-wrap items-center justify-between gap-3 p-4">
          <span class="flex min-w-0 flex-col">
            <span class="font-semibold break-words">{{ item.counterparty_name || t('bank.noName') }}</span>
            <span class="text-sm break-words">{{ item.purpose }}</span>
            <span class="text-sm text-muted-foreground">
              {{ day(item.booking_date) }} · {{ accountName(item.money_account_id) }}
            </span>
          </span>
          <span class="flex flex-wrap items-center gap-3">
            <BankStateBadge :transaction="item" />
            <span class="font-medium tabular-nums">{{ money(item.amount_cents) }}</span>
          </span>
        </NuxtLink>
      </li>
    </ul>
    <p v-else class="text-sm text-muted-foreground">{{ t(`bank.none.${parseBankFilter(filter)}`) }}</p>

    <section v-if="imports.data.value?.length" class="flex flex-col gap-3" aria-labelledby="bank-imports">
      <h2 id="bank-imports" class="font-semibold">{{ t('bank.imports') }}</h2>
      <ul class="divide-y rounded-lg border bg-card">
        <li v-for="item in imports.data.value" :key="item.id" class="flex min-w-0 flex-col gap-1 p-4">
          <span class="font-medium break-all">
            {{
              item.source === 'enable_banking'
                ? t('bank.fetched', { bank: item.file_name })
                : item.file_name || t('receipts.unnamed')
            }}
          </span>
          <span class="text-sm text-muted-foreground">
            {{ day(todayInBerlin(new Date(item.created_at))) }} · {{ accountName(item.money_account_id) }}
          </span>
          <span class="text-sm">
            {{ t('bank.counts.added', { count: item.added_count }) }} ·
            {{ t('bank.counts.known', { count: item.known_count }) }} ·
            {{ t('bank.counts.skipped', { count: item.skipped_count }) }}
          </span>
          <span
            v-if="item.source !== 'enable_banking'"
            class="text-sm"
            :class="balanceState(item) === 'differs' ? 'text-destructive' : ''"
          >
            {{ balance(item) }}
          </span>
        </li>
      </ul>
    </section>

    <template #dialogs>
      <BankImportDialog v-if="business.data.value" v-model:open="importing" :business="business.data.value" />
    </template>
  </ViewFrame>
</template>
