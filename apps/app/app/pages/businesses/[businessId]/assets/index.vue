<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Plus } from '@lucide/vue'
import type { Asset, AssetPurchase } from '@solobill/api-client'

// The purchases without an entry, the register and the figures of the year in the address.
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const { money, day } = useFormat()
const businessId = useBusinessId().value
useHead({ title: () => t('assets.title') })

const thisYear = Number(todayInBerlin().slice(0, 4))
const year = computed(() => {
  const asked = Number(route.query.year)
  return Number.isInteger(asked) && asked >= 2000 && asked <= 2999 ? asked : thisYear
})
const yearText = computed({
  get: () => String(year.value),
  set: (value) => void router.replace({ query: { ...route.query, year: value } }),
})
const yearOptions = computed(() => {
  const years = Array.from({ length: thisYear - 2019 }, (_, index) => thisYear - index)
  if (!years.includes(year.value)) years.push(year.value)
  return years.sort((a, b) => b - a).map((value) => ({ value: String(value), label: String(value) }))
})

const business = useBusinessQuery(businessId)
const assets = useAssetsQuery(businessId)
const purchases = useAssetPurchasesQuery(businessId)
const figures = useDepreciationQuery(businessId, year)
const items = computed(() => assets.data.value ?? [])
const waiting = computed(() => purchases.data.value ?? [])
const writes = computed(() => canWrite(business.data.value?.role))
const listStatus = useViewState(assets, () => items.value.length + waiting.value.length)
const status = computed(() =>
  business.status.value === 'pending' || purchases.status.value === 'pending' ? 'loading' : listStatus.value,
)
const error = computed(() => assets.error.value ?? business.error.value ?? purchases.error.value)
function retry() {
  void assets.refetch()
  void purchases.refetch()
  void figures.refetch()
}
const sums = computed(() => figures.data.value?.categories ?? [])
const figuresStatus = useViewState(figures, () => sums.value.length)

const olderPath = localePath(`/businesses/${businessId}/assets/new`)
const registerPath = (purchase: AssetPurchase) => ({
  path: olderPath,
  query: { booking: purchase.booking_id, position: String(purchase.position) },
})
const assetPath = (id: string) => localePath(`/businesses/${businessId}/assets/${id}`)
const facts = (asset: Asset) =>
  [
    t(`assetGroup.${asset.asset_group}`),
    t(`depreciationMethod.${asset.method}`),
    day(asset.acquired_on),
  ].join(' · ')
</script>

<template>
  <ViewFrame
    :title="t('assets.title')"
    :description="t('assets.text')"
    :status="status"
    :error="error"
    :empty-title="t('assets.empty.title')"
    :empty-text="writes ? t('assets.empty.text') : t('assets.empty.readOnly')"
    @retry="retry"
  >
    <template v-if="writes" #actions>
      <UiButton as-child variant="outline" class="max-md:h-11">
        <NuxtLink :to="olderPath">
          <Plus aria-hidden="true" />
          {{ t('assets.addOlder') }}
        </NuxtLink>
      </UiButton>
    </template>

    <section v-if="waiting.length" class="flex flex-col gap-3" aria-labelledby="open-purchases">
      <h2 id="open-purchases" class="font-semibold">{{ t('assets.purchases') }}</h2>
      <ul class="divide-y rounded-lg border bg-card">
        <li
          v-for="purchase in waiting"
          :key="`${purchase.booking_id}-${purchase.position}`"
          class="flex flex-wrap items-center justify-between gap-3 p-4"
        >
          <div class="flex min-w-0 flex-col">
            <span class="font-medium break-words">{{ purchase.description }}</span>
            <span class="text-sm text-muted-foreground">{{ day(purchase.payment_date) }}</span>
          </div>
          <div class="flex flex-wrap items-center gap-3">
            <span class="font-medium tabular-nums">{{ money(purchase.remaining_cents) }}</span>
            <UiButton v-if="writes" as-child class="max-md:h-11">
              <NuxtLink :to="registerPath(purchase)">
                {{ t('assets.register') }} <span class="sr-only">{{ purchase.description }}</span>
              </NuxtLink>
            </UiButton>
          </div>
        </li>
      </ul>
    </section>

    <section v-if="items.length" class="flex flex-col gap-3" aria-labelledby="register">
      <h2 id="register" class="font-semibold">{{ t('assets.entries') }}</h2>
      <ul class="divide-y rounded-lg border bg-card">
        <li
          v-for="asset in items"
          :key="asset.id"
          class="flex flex-wrap items-center justify-between gap-3 p-4"
        >
          <div class="flex min-w-0 flex-col">
            <NuxtLink
              :to="assetPath(asset.id)"
              class="inline-flex min-h-11 items-center self-start font-semibold break-all underline underline-offset-4 md:min-h-6"
            >
              {{ asset.name }}
            </NuxtLink>
            <span class="text-sm break-words">{{ facts(asset) }}</span>
          </div>
          <div class="flex flex-wrap items-center gap-3">
            <UiBadge v-if="asset.reversed" variant="secondary">{{ t('payments.reversed') }}</UiBadge>
            <UiBadge v-if="asset.disposal" variant="outline">
              {{ t(`disposalKind.${asset.disposal.kind}`) }}
            </UiBadge>
            <span class="font-medium tabular-nums">{{ money(asset.cost_cents) }}</span>
          </div>
        </li>
      </ul>
    </section>

    <section class="flex flex-col gap-3" aria-labelledby="figures">
      <div class="flex flex-wrap items-end justify-between gap-3">
        <h2 id="figures" class="font-semibold">{{ t('assets.figures', { year: yearText }) }}</h2>
        <div class="w-32">
          <SelectField v-model="yearText" :label="t('assets.year')" :options="yearOptions" />
        </div>
      </div>
      <SectionState
        :status="figuresStatus"
        :error="figures.error.value"
        :empty-title="t('assets.noFigures.title')"
        :empty-text="t('assets.noFigures.text')"
        @retry="figures.refetch()"
      >
        <ul class="divide-y rounded-lg border bg-card">
          <li v-for="sum in sums" :key="sum.category" class="flex flex-col gap-2 p-4">
            <div class="flex flex-wrap justify-between gap-3 font-medium">
              <span>{{ t(`depreciationCategory.${sum.category}`) }}</span>
              <span class="tabular-nums">{{ money(sum.amount_cents) }}</span>
            </div>
            <div
              v-for="(item, index) in sum.items"
              :key="index"
              class="flex flex-wrap justify-between gap-3 text-sm text-muted-foreground"
            >
              <span class="min-w-0 break-all">{{ item.assets.map((asset) => asset.name).join(', ') }}</span>
              <span class="tabular-nums">{{ money(item.amount_cents) }}</span>
            </div>
          </li>
        </ul>
      </SectionState>
    </section>
  </ViewFrame>
</template>
