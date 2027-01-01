<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronRight, Plus } from '@lucide/vue'

// How the business stands, and what waits for the person. Nothing is booked from here.
const { t } = useI18n()
const localePath = useLocalePath()
const { money, day } = useFormat()
const businessId = useBusinessId().value
useHead({ title: () => t('overview.title') })

const business = useBusinessQuery(businessId)
const query = useOverviewQuery(businessId)
const { status, error, retry } = useCombinedState(query, business)
const overview = computed(() => query.data.value?.pages[0])
const view = computed(() => (overview.value && business.data.value ? 'content' : status.value))
const writes = computed(() => canWrite(business.data.value?.role))

const figures = computed(() => {
  const data = overview.value
  if (!data) return []
  const count = (number: number) => t('overview.invoices', { count: number }, number)
  const late = data.oldest_overdue_days
  return [
    { label: t('overview.open'), value: money(data.open.open_cents), detail: count(data.open.count) },
    {
      label: t('overview.overdue'),
      value: money(data.overdue.open_cents),
      detail: data.overdue.count
        ? t('overview.overdueSince', { invoices: count(data.overdue.count), count: late }, late)
        : count(0),
      bad: data.overdue.count > 0,
    },
    {
      label: t('overview.income', { year: data.year }),
      value: money(data.income_cents),
      detail: t('overview.paid'),
    },
    {
      label: t('overview.expenses', { year: data.year }),
      value: money(data.expense_cents),
      detail: t('overview.paid'),
    },
  ]
})

const describe = useOverviewTasks(businessId, () => writes.value)
const rows = computed(() =>
  (query.data.value?.pages ?? [])
    .flatMap((page) => page.items.map(describe))
    .filter((row): row is TaskRow => row !== null),
)
// A business with a long list at the bank still shows the first ones only.
const firstRows = 10
const expanded = ref(false)
const shown = computed(() => (expanded.value ? rows.value : rows.value.slice(0, firstRows)))
const count = computed(() => overview.value?.task_count ?? 0)
// What the next press adds: the rest of what is loaded, then a page of the same size.
const hidden = computed(() => {
  const loaded = rows.value.length - shown.value.length
  if (loaded > 0 || !query.hasNextPage.value) return loaded
  return Math.min(count.value - rows.value.length, overview.value?.items.length ?? 0)
})
// The top of a long list is out of sight, so a page that fails to load says so at the button.
const moreFailed = ref(false)
const moreError = computed(() => (moreFailed.value ? query.error.value : null))
async function showMore() {
  if (!expanded.value) {
    expanded.value = true
    return
  }
  await query.loadNextPage()
  moreFailed.value = query.error.value !== null
}
</script>

<template>
  <ViewFrame
    one-action
    :title="t('overview.title')"
    :description="overview && t('overview.tasks', { count }, count)"
    :status="view"
    :error="moreError ? business.error.value : error"
    @retry="retry"
  >
    <template v-if="writes" #actions>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="localePath(`/businesses/${businessId}/invoices/new`)">
          <Plus aria-hidden="true" />
          {{ t('invoices.create') }}
        </NuxtLink>
      </UiButton>
    </template>

    <template v-if="overview">
      <FigureStrip :figures="figures" />
      <div class="grid grid-cols-1 items-start gap-7 @3xl/page-frame:grid-cols-[minmax(0,1fr)_21.25rem]">
        <section class="min-w-0 pt-2" aria-labelledby="tasks-title">
          <h2 id="tasks-title" class="mb-2.5 px-0.5 text-sm font-semibold">
            {{ t('overview.todo') }}
            <span class="ml-2 font-normal text-muted-foreground">{{ count }}</span>
          </h2>
          <ul v-if="rows.length" class="divide-y rounded-xl border bg-card">
            <li
              v-for="row in shown"
              :key="row.key"
              class="grid grid-cols-[2.25rem_minmax(0,1fr)] items-center gap-x-4 gap-y-3.5 px-4 py-3 @2xl/page-frame:grid-cols-[2.25rem_minmax(0,1fr)_auto]"
            >
              <span class="grid size-9 place-items-center rounded-lg" :class="row.tone" aria-hidden="true">
                <component :is="row.icon" class="size-4.5" />
              </span>
              <div class="min-w-0 wrap-anywhere">
                <p class="text-[0.9375rem] font-semibold">{{ row.title }}</p>
                <p class="mt-0.5 text-[0.84375rem] text-muted-foreground">{{ row.text }}</p>
              </div>
              <UiButton
                as-child
                variant="outline"
                class="h-auto min-h-9 max-w-full justify-self-start whitespace-normal max-md:min-h-11 @max-2xl/page-frame:col-start-2"
              >
                <NuxtLink :to="row.to">
                  {{ row.action }}<span class="sr-only">: {{ row.title }}</span>
                </NuxtLink>
              </UiButton>
            </li>
          </ul>
          <UiEmpty v-else class="border border-dashed">
            <UiEmptyHeader>
              <UiEmptyTitle>{{ t('overview.done.title') }}</UiEmptyTitle>
              <UiEmptyDescription>{{ t('overview.done.text') }}</UiEmptyDescription>
            </UiEmptyHeader>
          </UiEmpty>
          <ProblemAlert :error="moreError" class="mt-3" />
          <UiButton
            v-if="hidden > 0"
            variant="ghost"
            class="mt-2 max-md:h-11"
            :disabled="expanded && query.isLoading.value"
            @click="showMore"
          >
            {{ t('overview.more', { count: hidden }, hidden) }}
          </UiButton>
        </section>
        <div class="flex min-w-0 flex-col gap-4 @3xl/page-frame:mt-8">
          <QuarterCard :year="overview.year" :quarters="overview.quarters" />
          <NuxtLink
            :to="localePath(`/businesses/${businessId}/tax-years/${overview.previous_year.year}`)"
            class="grid grid-cols-[minmax(0,1fr)_auto] items-center rounded-xl border bg-card px-4.5 py-4 hover:bg-accent"
          >
            <span class="text-[0.9375rem] font-semibold">{{
              t('overview.taxYear', { year: overview.previous_year.year })
            }}</span>
            <ChevronRight class="size-4 text-muted-foreground" aria-hidden="true" />
            <span class="col-span-full mt-1 text-sm text-muted-foreground">{{
              overview.previous_year.closed_at
                ? t('overview.closed', {
                    date: day(todayInBerlin(new Date(overview.previous_year.closed_at))),
                  })
                : t('overview.notClosed')
            }}</span>
          </NuxtLink>
        </div>
      </div>
    </template>
  </ViewFrame>
</template>
