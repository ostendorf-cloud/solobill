<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChartColumn, Table2 } from '@lucide/vue'
import type { Overview } from '@solobill/api-client'

// What was paid in each quarter: bars, and the same amounts as a table behind the button.
const props = defineProps<{ year: number; quarters: Overview['quarters'] }>()
const { t } = useI18n()
const { money } = useFormat()

const table = ref(false)
const largest = computed(() =>
  Math.max(1, ...props.quarters.flatMap((item) => [item.income_cents, item.expense_cents])),
)
// A quarter in which more was paid back than paid has no bar. The table has its amount.
const height = (cents: number) => `${(Math.max(0, cents) / largest.value) * 100}%`
</script>

<template>
  <section class="rounded-xl border bg-card px-4.5 py-4" aria-labelledby="quarters-title">
    <div class="flex items-center justify-between gap-2">
      <h2 id="quarters-title" class="text-[0.9375rem] font-semibold">
        {{ t('overview.byQuarter', { year }) }}
      </h2>
      <UiButton
        variant="ghost"
        size="icon"
        class="-my-2 -mr-2 text-muted-foreground max-md:size-11"
        :aria-label="table ? t('overview.showChart') : t('overview.showTable')"
        @click="table = !table"
      >
        <ChartColumn v-if="table" aria-hidden="true" />
        <Table2 v-else aria-hidden="true" />
      </UiButton>
    </div>
    <UiTable v-if="table" class="mt-3">
      <UiTableHeader>
        <UiTableRow>
          <UiTableHead class="px-0">{{ t('overview.quarterColumn') }}</UiTableHead>
          <UiTableHead class="text-right">{{ t('overview.incomeLegend') }}</UiTableHead>
          <UiTableHead class="px-0 text-right">{{ t('overview.expenseLegend') }}</UiTableHead>
        </UiTableRow>
      </UiTableHeader>
      <UiTableBody>
        <UiTableRow v-for="item in quarters" :key="item.quarter">
          <UiTableHead scope="row" class="px-0">{{
            t('overview.quarter', { quarter: item.quarter })
          }}</UiTableHead>
          <UiTableCell class="text-right tabular-nums">{{ money(item.income_cents) }}</UiTableCell>
          <UiTableCell class="px-0 text-right tabular-nums">{{ money(item.expense_cents) }}</UiTableCell>
        </UiTableRow>
      </UiTableBody>
    </UiTable>
    <div v-else role="img" :aria-label="t('overview.chart', { year })">
      <div class="mt-4 grid grid-cols-4 text-center text-xs text-muted-foreground">
        <div v-for="item in quarters" :key="item.quarter">
          <div class="flex h-31 items-end justify-center gap-1">
            <span class="w-5.5 rounded-t bg-primary" :style="{ height: height(item.income_cents) }" />
            <span
              class="w-5.5 rounded-t bg-muted-foreground/50"
              :style="{ height: height(item.expense_cents) }"
            />
          </div>
          <p class="mt-1.5">{{ t('overview.quarter', { quarter: item.quarter }) }}</p>
        </div>
      </div>
      <p class="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-[0.8125rem] text-muted-foreground">
        <span class="flex items-center gap-1.5">
          <span class="size-2.5 bg-primary" />{{ t('overview.incomeLegend') }}
        </span>
        <span class="flex items-center gap-1.5">
          <span class="size-2.5 bg-muted-foreground/50" />{{ t('overview.expenseLegend') }}
        </span>
      </p>
    </div>
  </section>
</template>
