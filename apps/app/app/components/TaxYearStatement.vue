<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { TaxYearFigures } from '@solobill/api-client'

// The amounts of a year by line of the form. The address says whose bookings are open.
const props = defineProps<{ businessId: string; year: number; figures: TaxYearFigures }>()
const { t } = useI18n()
const route = useRoute()
const { money } = useFormat()

const sides = computed(() =>
  (['income', 'expense'] as const).map((side) => ({
    side,
    rows: rowsOf(props.figures.rows, side),
    total: side === 'income' ? props.figures.income_total : props.figures.expense_total,
    sum: side === 'income' ? props.figures.income_cents : props.figures.expense_cents,
  })),
)
const titles = { income: messageKey('taxYear.income'), expense: messageKey('taxYear.expense') }
const totals = { income: messageKey('taxYear.incomeTotal'), expense: messageKey('taxYear.expenseTotal') }
const covered = computed(() => linesNotCovered(props.year))
const open = computed(() => String(route.query.entries ?? ''))
const toggle = (key: string) => ({ query: { ...route.query, entries: open.value === key ? undefined : key } })
const place = (line: number, code: string) =>
  line ? `${t('taxYear.line', { line })} · ${t('taxYear.code', { code })}` : ''
</script>

<template>
  <section class="flex flex-col gap-3" aria-labelledby="statement">
    <h2 id="statement" class="font-semibold">{{ t('taxYear.statement') }}</h2>

    <UiAlert role="note">
      <UiAlertTitle>{{ t('taxYear.notices.title') }}</UiAlertTitle>
      <UiAlertDescription>
        <ul class="flex list-disc flex-col gap-1 pl-4 wrap-anywhere">
          <li v-if="figures.checked">{{ t('taxYear.notices.checked', { source: figures.source }) }}</li>
          <li v-else>{{ t('taxYear.notices.unchecked') }}</li>
          <li v-if="figures.checked">
            {{ t('taxYear.notices.notCovered', { lines: covered.lines, after: covered.after }) }}
          </li>
          <li>{{ t('taxYear.notices.assets') }}</li>
          <li>{{ t('taxYear.notices.elster') }}</li>
        </ul>
      </UiAlertDescription>
    </UiAlert>

    <div v-for="group in sides" :key="group.side" class="flex flex-col gap-2">
      <h3 :id="`side-${group.side}`" class="text-sm font-semibold">{{ t(titles[group.side]) }}</h3>
      <ul class="divide-y rounded-lg border bg-card" :aria-labelledby="`side-${group.side}`">
        <li v-if="group.rows.length === 0" class="p-4 text-sm text-muted-foreground">
          {{ t('taxYear.noAmounts') }}
        </li>
        <li v-for="row in group.rows" :key="row.key" class="flex flex-col gap-2 p-4">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="flex min-w-0 flex-col">
              <span class="font-medium break-words">{{ t(rowNameKey(row.key)) }}</span>
              <span v-if="row.line" class="text-sm">{{ place(row.line, row.code) }}</span>
              <span v-if="row.label" lang="de" class="text-sm break-words text-muted-foreground">
                {{ row.label }}
              </span>
              <span v-if="row.sign < 0" class="text-sm">{{ t('taxYear.subtracted') }}</span>
              <span v-else-if="row.sign === 0" class="text-sm">{{ t('taxYear.notSummed') }}</span>
              <span v-if="isManualKey(row.key)" class="text-sm">{{ t('taxYear.manual.title') }}</span>
            </div>
            <span class="font-medium tabular-nums">{{ money(row.amount_cents) }}</span>
          </div>
          <UiButton
            v-if="hasEntries(row.key)"
            as-child
            variant="outline"
            size="sm"
            class="self-start max-md:h-11"
          >
            <NuxtLink :to="toggle(row.key)" :aria-expanded="open === row.key">
              {{ open === row.key ? t('taxYear.hideEntries') : t('taxYear.showEntries') }}
              <span class="sr-only">{{ t(rowNameKey(row.key)) }}</span>
            </NuxtLink>
          </UiButton>
          <TaxYearEntries
            v-if="open === row.key && hasEntries(row.key)"
            :business-id="businessId"
            :year="year"
            :category="row.key"
          />
        </li>
        <li class="flex flex-wrap items-start justify-between gap-3 p-4 font-semibold">
          <div class="flex flex-col">
            <span>{{ t(totals[group.side]) }}</span>
            <span v-if="group.total.line" class="text-sm font-normal">
              {{ place(group.total.line, group.total.code) }}
            </span>
          </div>
          <span class="tabular-nums">{{ money(group.sum) }}</span>
        </li>
      </ul>
    </div>

    <p class="flex flex-wrap justify-between gap-3 rounded-lg border bg-card p-4 font-semibold">
      <span>{{ t('taxYear.surplus') }}</span>
      <span class="tabular-nums">{{ money(figures.income_cents - figures.expense_cents) }}</span>
    </p>
  </section>
</template>
