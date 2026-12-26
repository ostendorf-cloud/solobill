<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The bookings behind one amount of a statement.
const props = defineProps<{ businessId: string; year: number; category: string }>()
const { t } = useI18n()
const { money, day } = useFormat()

const entries = useTaxYearEntriesQuery(
  props.businessId,
  () => props.year,
  () => props.category,
)
const items = computed(() => entries.data.value ?? [])
const status = useViewState(entries, () => items.value.length)
</script>

<template>
  <SectionState
    :status="status"
    :error="entries.error.value"
    :empty-title="t('taxYear.noEntries.title')"
    :empty-text="t('taxYear.noEntries.text')"
    @retry="entries.refetch()"
  >
    <ul class="flex flex-col gap-2 border-l pl-3 text-sm">
      <li v-for="entry in items" :key="entry.id" class="flex flex-wrap justify-between gap-3">
        <span class="min-w-0 break-words">
          {{ day(entry.payment_date) }} · {{ entry.description || entry.document_number }}
          <span v-if="entry.reversal">· {{ t('taxYear.reversal') }}</span>
        </span>
        <span class="tabular-nums">{{ money(entry.amount_cents) }}</span>
      </li>
    </ul>
  </SectionState>
</template>
