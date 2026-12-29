<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { manualAmountKeys, type ManualAmountKey } from '@solobill/api-client'

// The lines no booking holds. Each change is a new entry, and the newest one counts.
const props = defineProps<{ businessId: string; year: number; writes: boolean }>()
const { t, locale } = useI18n()
const notify = useNotify()
const { money, day, person } = useFormat()
const { recordManualAmount } = useMutations()
const { busy, failure, run } = useAction()

const query = useManualAmountsQuery(props.businessId, () => props.year)
const { status, error, retry } = useCombinedState(query)
const newest = computed(() => newestAmounts(query.data.value ?? []))

const editing = ref<ManualAmountKey | null>(null)
const dialogOpen = computed({
  get: () => editing.value !== null,
  set: (value) => {
    if (!value) editing.value = null
  },
})
const amount = ref('')
const note = ref('')
const errors = ref<Record<string, string>>({})

function edit(key: ManualAmountKey) {
  const current = newest.value[key]
  amount.value = current ? moneyInput(current.amount_cents, locale.value) : ''
  note.value = ''
  errors.value = {}
  failure.value = null
  editing.value = key
}

async function submit() {
  const key = editing.value
  if (!key) return
  const cents = parseDecimal(amount.value, locale.value, 2)
  const found: Record<string, string> = {}
  if (cents === null) found.amount = messageKey('form.price')
  if (!note.value.trim()) found.note = messageKey('form.required')
  errors.value = found
  if (cents === null || found.note) return
  const done = await run(() =>
    recordManualAmount(props.businessId, props.year, { key, amount_cents: cents, note: note.value.trim() }),
  )
  if (!done) return
  editing.value = null
  notify.success(t('taxYear.manual.saved'))
}
</script>

<template>
  <section class="flex flex-col gap-3" aria-labelledby="manual">
    <div class="flex flex-col gap-1">
      <h2 id="manual" class="font-semibold">{{ t('taxYear.manual.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('taxYear.manual.text') }}</p>
    </div>
    <SectionState :status="status" :error="error" empty-title="" empty-text="" @retry="retry">
      <ul class="divide-y rounded-lg border bg-card">
        <li
          v-for="key in manualAmountKeys"
          :key="key"
          class="flex flex-wrap items-center justify-between gap-3 p-4"
        >
          <div class="flex max-w-xl min-w-0 flex-col">
            <span class="font-medium break-words">{{ t(`manualKey.${key}`) }}</span>
            <span class="text-sm text-muted-foreground">{{ t(`manualHint.${key}`) }}</span>
            <template v-if="newest[key]">
              <span class="text-sm break-words">{{ newest[key].note }}</span>
              <span class="text-sm break-words">
                {{
                  t('taxYear.manual.by', {
                    name: person(newest[key].created_by),
                    date: day(todayInBerlin(new Date(newest[key].created_at))),
                  })
                }}
              </span>
            </template>
          </div>
          <div class="flex flex-wrap items-center gap-3">
            <span class="font-medium tabular-nums">
              {{ newest[key] ? money(newest[key].amount_cents) : t('taxYear.manual.none') }}
            </span>
            <UiButton v-if="writes" variant="outline" class="max-md:h-11" @click="edit(key)">
              {{ newest[key] ? t('taxYear.manual.change') : t('taxYear.manual.enter') }}
              <span class="sr-only">{{ t(`manualKey.${key}`) }}</span>
            </UiButton>
          </div>
        </li>
      </ul>
    </SectionState>
    <FormDialog
      v-model:open="dialogOpen"
      :title="editing ? t(`manualKey.${editing}`) : ''"
      :description="t('taxYear.manual.dialogText', { year: String(year) })"
      :submit-label="t('taxYear.manual.save')"
      :failure="failure"
      :busy="busy"
      @submit="submit"
    >
      <TextField
        v-model="amount"
        inputmode="decimal"
        :label="t('fields.amount')"
        :error="errors.amount"
        required
      />
      <TextField
        v-model="note"
        :label="t('taxYear.manual.note')"
        :hint="t('taxYear.manual.noteHint')"
        :error="errors.note"
        :maxlength="500"
        required
      />
    </FormDialog>
  </section>
</template>
