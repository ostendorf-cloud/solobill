<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { FiledComparisonRow } from '@solobill/api-client'

// What the filed statement of a year shows, beside what solobill computes.
const props = defineProps<{ businessId: string; year: number; writes: boolean }>()
const { t, locale } = useI18n()
const notify = useNotify()
const { money } = useFormat()
const { recordFiledFigures } = useMutations()
const { busy, failure, run } = useAction()

const query = useFiledFiguresQuery(props.businessId, () => props.year)
const { status, error, retry } = useCombinedState(query)
const entered = computed(() => !!query.data.value && query.data.value.state !== 'none')
const rows = computed(() => comparedRows(query.data.value?.rows ?? []))

const editing = ref(false)
const inputs = ref<(FiledEntry & { row?: FiledComparisonRow })[]>([])
const errors = ref<Record<number, string>>({})

function edit() {
  inputs.value = rows.value.map((row) => ({
    row,
    code: row.code,
    amount: row.filed_cents === undefined ? '' : moneyInput(row.filed_cents, locale.value),
  }))
  errors.value = {}
  failure.value = null
  editing.value = true
}

const name = (row: FiledComparisonRow) => {
  if (row.total === 'income') return t('taxYear.incomeTotal')
  if (row.total === 'expense') return t('taxYear.expenseTotal')
  return row.label || t('taxYear.filed.unknownCode')
}

async function save() {
  const found = filedAmounts(inputs.value, locale.value)
  errors.value = found.errors
  if (Object.keys(found.errors).length > 0) return
  const done = await run(() => recordFiledFigures(props.businessId, props.year, { amounts: found.amounts }))
  if (!done) return
  editing.value = false
  notify.success(t('taxYear.filed.saved'))
}
</script>

<template>
  <section class="flex flex-col gap-3" aria-labelledby="filed">
    <div class="flex flex-col gap-1">
      <h2 id="filed" class="font-semibold">{{ t('taxYear.filed.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('taxYear.filed.text') }}</p>
    </div>
    <SectionState :status="status" :error="error" empty-title="" empty-text="" @retry="retry">
      <form
        v-if="editing"
        class="flex flex-col gap-4 rounded-lg border p-4"
        novalidate
        @submit.prevent="save"
      >
        <p class="text-sm">{{ t('taxYear.filed.emptyHint') }}</p>
        <div v-for="(input, index) in inputs" :key="index" class="flex flex-col gap-2">
          <TextField
            v-if="!input.row"
            v-model="input.code"
            inputmode="numeric"
            :label="t('taxYear.filed.codeLabel')"
            :maxlength="3"
          />
          <TextField
            v-model="input.amount"
            inputmode="decimal"
            :label="
              input.row
                ? t('taxYear.filed.amountOf', { code: input.row.code, name: name(input.row) })
                : t('taxYear.filed.amount')
            "
            :error="errors[index]"
          />
        </div>
        <UiButton
          type="button"
          variant="outline"
          class="self-start max-md:h-11"
          @click="inputs.push({ code: '', amount: '' })"
        >
          {{ t('taxYear.filed.add') }}
        </UiButton>
        <ProblemAlert :error="failure" />
        <div class="flex flex-wrap gap-2">
          <UiButton type="submit" class="max-md:h-11" :disabled="busy">{{
            t('taxYear.filed.save')
          }}</UiButton>
          <UiButton type="button" variant="ghost" class="max-md:h-11" @click="editing = false">
            {{ t('dialog.cancel') }}
          </UiButton>
        </div>
      </form>
      <template v-else>
        <p v-if="!entered">{{ t('taxYear.filed.none') }}</p>
        <template v-else>
          <p>
            {{
              query.data.value?.state === 'equal' ? t('taxYear.filed.equal') : t('taxYear.filed.different')
            }}
          </p>
          <ul class="divide-y rounded-lg border bg-card" aria-labelledby="filed">
            <li v-for="row in rows" :key="row.code" class="flex flex-col gap-2 p-4 text-sm">
              <span class="font-medium break-words">{{ name(row) }}</span>
              <span class="text-muted-foreground">
                <template v-if="row.line">{{ t('taxYear.line', { line: row.line }) }} · </template>
                {{ t('taxYear.code', { code: row.code }) }}
              </span>
              <dl class="grid grid-cols-1 gap-x-4 gap-y-1 tabular-nums sm:grid-cols-3">
                <div class="flex justify-between gap-2 sm:flex-col">
                  <dt>{{ t('taxYear.filed.solobill') }}</dt>
                  <dd>{{ money(row.amount_cents) }}</dd>
                </div>
                <div class="flex justify-between gap-2 sm:flex-col">
                  <dt>{{ t('taxYear.filed.filed') }}</dt>
                  <dd>
                    {{
                      row.filed_cents === undefined ? t('taxYear.filed.notEntered') : money(row.filed_cents)
                    }}
                  </dd>
                </div>
                <div class="flex justify-between gap-2 sm:flex-col">
                  <dt>{{ t('taxYear.filed.difference') }}</dt>
                  <dd :class="{ 'font-medium text-destructive': row.difference_cents !== 0 }">
                    {{ row.difference_cents === 0 ? t('taxYear.filed.same') : money(row.difference_cents) }}
                  </dd>
                </div>
              </dl>
            </li>
          </ul>
        </template>
        <UiButton v-if="writes" variant="outline" class="self-start max-md:h-11" @click="edit">
          {{ entered ? t('taxYear.filed.change') : t('taxYear.filed.enter') }}
        </UiButton>
      </template>
    </SectionState>
  </section>
</template>
