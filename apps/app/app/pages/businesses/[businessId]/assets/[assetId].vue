<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const localePath = useLocalePath()
const route = useRoute()
const notify = useNotify()
const { money, day } = useFormat()
const businessId = useBusinessId().value
const assetId = String((route.params as Record<string, unknown>).assetId)

const business = useBusinessQuery(businessId)
const query = useAssetQuery(businessId, assetId)
const { status, error, retry } = useCombinedState(business, query)
const asset = computed(() => query.data.value?.asset)
const schedule = computed(() => query.data.value?.schedule ?? [])
const pool = computed(() => query.data.value?.pool)
const writes = computed(() => canWrite(business.data.value?.role))
useHead({ title: () => asset.value?.name ?? t('assets.title') })

const facts = computed(() => {
  const value = asset.value
  if (!value) return []
  const disposal = value.disposal
  return [
    { label: t('fields.assetGroup'), value: t(`assetGroup.${value.asset_group}`) },
    { label: t('fields.method'), value: t(`depreciationMethod.${value.method}`) },
    { label: t('fields.acquiredOn'), value: day(value.acquired_on) },
    ...(value.useful_life_months
      ? [{ label: t('fields.usefulLife'), value: String(value.useful_life_months) }]
      : []),
    { label: t('fields.amount'), value: money(value.gross_cents) },
    { label: t('fields.cost'), value: money(value.cost_cents) },
    ...(value.opening_year
      ? [
          { label: t('fields.openingYear'), value: String(value.opening_year) },
          { label: t('fields.openingValue'), value: money(value.opening_value_cents ?? 0) },
        ]
      : []),
    ...(disposal
      ? [
          { label: t('fields.disposalKind'), value: t(`disposalKind.${disposal.kind}`) },
          { label: t('fields.disposedOn'), value: day(disposal.disposed_on) },
        ]
      : []),
    ...(disposal?.value_cents === undefined
      ? []
      : [{ label: t('fields.value'), value: money(disposal.value_cents) }]),
  ]
})

const { reverseAsset, reverseAssetDisposal } = useMutations()
const { busy, run, failure } = useAction()
const disposing = ref(false)
const reversing = ref(false)
const reversingDisposal = ref(false)
async function reverse() {
  if (await run(() => reverseAsset(businessId, assetId))) notify.success(t('payments.reversedDone'))
}
async function reverseDisposal() {
  if (await run(() => reverseAssetDisposal(businessId, assetId))) notify.success(t('payments.reversedDone'))
}
</script>

<template>
  <ViewFrame
    :title="asset?.name ?? t('assets.title')"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/assets`), label: t('nav.assets') }"
    @retry="retry"
  >
    <template v-if="writes && asset && !asset.reversed" #actions>
      <template v-if="asset.disposal">
        <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="reversingDisposal = true">
          {{ t('assets.reverseDisposal') }}
        </UiButton>
      </template>
      <template v-else>
        <UiButton class="max-md:h-11" :disabled="busy" @click="disposing = true">
          {{ t('assets.dispose') }}
        </UiButton>
        <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="reversing = true">
          {{ t('assets.reverse') }}
        </UiButton>
      </template>
    </template>

    <template v-if="asset">
      <ProblemAlert :error="failure" />
      <div v-if="asset.reversed">
        <UiBadge variant="secondary">{{ t('payments.reversed') }}</UiBadge>
      </div>
      <FactList :items="facts" />
    </template>

    <template #dialogs>
      <DisposalDialog v-if="asset" v-model:open="disposing" :business-id="businessId" :asset="asset" />
      <ConfirmDialog
        v-model:open="reversing"
        :title="t('assets.reverseTitle')"
        :description="t('assets.reverseText')"
        :confirm-label="t('assets.reverse')"
        @confirm="reverse"
      />
      <ConfirmDialog
        v-model:open="reversingDisposal"
        :title="t('assets.reverseDisposalTitle')"
        :description="t('assets.reverseDisposalText')"
        :confirm-label="t('assets.reverseDisposal')"
        @confirm="reverseDisposal"
      />
    </template>
    <template v-if="asset && schedule.length" #aside>
      <section class="flex flex-col gap-3" aria-labelledby="schedule">
        <h2 id="schedule" class="font-semibold">{{ t('assets.schedule') }}</h2>
        <p v-if="pool" class="text-sm">
          {{ t('assets.poolSchedule', { year: String(pool.acquired_year), sum: money(pool.sum_cents) }) }}
          {{ pool.assets.map((entry) => entry.name).join(', ') }}
        </p>
        <ul class="divide-y rounded-lg border bg-card">
          <li v-for="row in schedule" :key="row.year" class="flex flex-col gap-1 p-4">
            <div class="flex flex-wrap justify-between gap-3 font-medium">
              <span>{{ row.year }}</span>
              <span class="tabular-nums">{{ money(row.depreciation_cents) }}</span>
            </div>
            <span class="text-sm text-muted-foreground">
              {{
                t('assets.values', { opening: money(row.opening_cents), closing: money(row.closing_cents) })
              }}
            </span>
            <span v-if="row.remaining_value_cents" class="text-sm">
              {{ t('assets.remaining', { amount: money(row.remaining_value_cents) }) }}
            </span>
          </li>
        </ul>
      </section>
    </template>
  </ViewFrame>
</template>
