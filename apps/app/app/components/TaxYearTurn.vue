<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { TurnOfYearEntry } from '@solobill/api-client'

// The bookings around the turn of the year, and the year each one counts in.
const props = defineProps<{ businessId: string; year: number; writes: boolean }>()
const { t } = useI18n()
const notify = useNotify()
const { money, day } = useFormat()
const { assignTaxYear } = useMutations()
const { busy, failure, run } = useAction()

const query = useTurnOfYearQuery(props.businessId, () => props.year)
const items = computed(() => query.data.value ?? [])
const status = useViewState(query, () => items.value.length)

/** The other year a booking may count in: the one across the turn from its payment date. */
function neighbor(entry: TurnOfYearEntry): number {
  const paid = Number(entry.payment_date.slice(0, 4))
  return entry.payment_date.slice(5, 7) === '12' ? paid + 1 : paid - 1
}
const paidIn = (entry: TurnOfYearEntry) => Number(entry.payment_date.slice(0, 4))
const other = (entry: TurnOfYearEntry) => (entry.tax_year === paidIn(entry) ? neighbor(entry) : paidIn(entry))

async function assign(entry: TurnOfYearEntry, year: number) {
  if (await run(() => assignTaxYear(props.businessId, entry.booking_id, year)))
    notify.success(t('taxYear.turn.saved'))
}
</script>

<template>
  <section class="flex flex-col gap-3" aria-labelledby="turn">
    <div class="flex flex-col gap-1">
      <h2 id="turn" class="font-semibold">{{ t('taxYear.turn.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('taxYear.turn.text') }}</p>
    </div>
    <ProblemAlert :error="failure" />
    <SectionState
      :status="status"
      :error="query.error.value"
      :empty-title="t('taxYear.turn.empty.title')"
      :empty-text="t('taxYear.turn.empty.text')"
      @retry="query.refetch()"
    >
      <ul class="divide-y rounded-lg border bg-card">
        <li v-for="entry in items" :key="entry.booking_id" class="flex flex-col gap-2 p-4">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="flex min-w-0 flex-col">
              <span class="font-medium break-words">{{ entry.description || entry.document_number }}</span>
              <span class="text-sm text-muted-foreground">{{ day(entry.payment_date) }}</span>
              <span class="text-sm">{{ t('taxYear.turn.countsIn', { year: String(entry.tax_year) }) }}</span>
            </div>
            <div class="flex flex-wrap items-center gap-3">
              <UiBadge v-if="entry.reviewed" variant="outline">{{ t('taxYear.turn.reviewed') }}</UiBadge>
              <span class="font-medium tabular-nums">{{ money(entry.gross_cents) }}</span>
            </div>
          </div>
          <div v-if="writes" class="flex flex-wrap gap-2">
            <UiButton
              variant="outline"
              class="max-md:h-11"
              :disabled="busy"
              @click="assign(entry, other(entry))"
            >
              {{ t('taxYear.turn.countIn', { year: String(other(entry)) }) }}
              <span class="sr-only">{{ entry.description || entry.document_number }}</span>
            </UiButton>
            <UiButton
              v-if="!entry.reviewed"
              variant="outline"
              class="max-md:h-11"
              :disabled="busy"
              @click="assign(entry, entry.tax_year)"
            >
              {{ t('taxYear.turn.keep', { year: String(entry.tax_year) }) }}
              <span class="sr-only">{{ entry.description || entry.document_number }}</span>
            </UiButton>
          </div>
        </li>
      </ul>
    </SectionState>
  </section>
</template>
