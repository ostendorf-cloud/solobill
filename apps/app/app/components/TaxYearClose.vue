<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The check before a close, the close and the reopening, and every earlier close.
const props = defineProps<{ businessId: string; year: number; owner: boolean }>()
const { t } = useI18n()
const notify = useNotify()
const { money, day, person } = useFormat()
const { closeTaxYear, reopenTaxYear } = useMutations()
const { busy, failure, run } = useAction()

const check = useClosingCheckQuery(props.businessId, () => props.year)
const closings = useClosingsQuery(props.businessId, () => props.year)
const { status, error, retry } = useCombinedState(check, closings)
const history = computed(() => closings.data.value ?? [])
const historyStatus = useViewState(closings, () => history.value.length)

const differs = computed(() => check.data.value?.filed_figures === 'different')

const closing = ref(false)
const reopening = ref(false)
const note = ref('')
const reason = ref('')
const errors = ref<Record<string, string>>({})
// The figures the person saw when they chose to close. A change since then refuses the close.
const seen = ref('')

function start(dialog: 'close' | 'reopen') {
  note.value = ''
  reason.value = ''
  errors.value = {}
  failure.value = null
  seen.value = check.data.value?.figures_sha256 ?? ''
  if (dialog === 'close') closing.value = true
  else reopening.value = true
}

async function close() {
  const year = String(props.year)
  errors.value = differs.value && !note.value.trim() ? { note: messageKey('form.required') } : {}
  if (errors.value.note) return
  if (!(await run(() => closeTaxYear(props.businessId, props.year, seen.value, note.value.trim())))) return
  closing.value = false
  notify.success(`${t('taxYear.close.done')}: ${year}`)
}

async function reopen() {
  errors.value = reason.value.trim() ? {} : { reason: messageKey('form.required') }
  if (errors.value.reason) return
  if (!(await run(() => reopenTaxYear(props.businessId, props.year, reason.value.trim())))) return
  reopening.value = false
  notify.success(t('taxYear.close.reopened'))
}

const moment = (value: string) => day(todayInBerlin(new Date(value)))
</script>

<template>
  <section class="flex flex-col gap-3" aria-labelledby="close">
    <h2 id="close" class="font-semibold">{{ t('taxYear.close.title') }}</h2>
    <SectionState :status="status" :error="error" empty-title="" empty-text="" @retry="retry">
      <div v-if="check.data.value" class="flex flex-col gap-3 rounded-lg border bg-card p-4">
        <template v-if="check.data.value.closed">
          <p>{{ t('taxYear.close.closed', { year: String(year) }) }}</p>
          <UiButton v-if="owner" variant="outline" class="self-start max-md:h-11" @click="start('reopen')">
            {{ t('taxYear.close.reopen', { year: String(year) }) }}
          </UiButton>
        </template>
        <template v-else>
          <p class="text-sm">{{ t('taxYear.close.text') }}</p>
          <ul
            v-if="check.data.value.blockers.length"
            class="flex list-disc flex-col gap-1 pl-4 text-destructive"
          >
            <li v-for="blocker in check.data.value.blockers" :key="blocker">{{ t(`blocker.${blocker}`) }}</li>
          </ul>
          <ul v-if="check.data.value.warnings.length" class="flex list-disc flex-col gap-1 pl-4">
            <li v-for="warning in check.data.value.warnings" :key="warning">{{ t(`warning.${warning}`) }}</li>
          </ul>
          <UiButton
            v-if="owner"
            class="self-start max-md:h-11"
            :disabled="check.data.value.blockers.length > 0"
            @click="start('close')"
          >
            {{ t('taxYear.close.open', { year: String(year) }) }}
          </UiButton>
          <p v-else class="text-sm text-muted-foreground">{{ t('taxYear.close.ownerOnly') }}</p>
        </template>
      </div>
    </SectionState>

    <h2 id="history" class="font-semibold">{{ t('taxYear.history.title') }}</h2>
    <SectionState
      :status="historyStatus"
      :error="closings.error.value"
      :empty-title="t('taxYear.history.empty.title')"
      :empty-text="t('taxYear.history.empty.text')"
      @retry="closings.refetch()"
    >
      <ul class="divide-y rounded-lg border bg-card" aria-labelledby="history">
        <li v-for="item in history" :key="item.id" class="flex flex-col gap-1 p-4 text-sm break-words">
          <span class="font-medium">
            {{
              t('taxYear.history.closed', {
                revision: item.revision,
                name: person(item.closed_by),
                date: moment(item.closed_at),
              })
            }}
          </span>
          <span class="tabular-nums">
            {{
              t('taxYear.history.figures', {
                income: money(item.figures.income_cents),
                expense: money(item.figures.expense_cents),
              })
            }}
          </span>
          <template v-if="item.filed_figures">
            <span v-if="item.filed_figures.every((row) => row.difference_cents === 0)">
              {{ t('taxYear.history.filedEqual') }}
            </span>
            <template v-else>
              <span>{{ t('taxYear.history.filedDifferent') }}</span>
              <ul class="list-disc pl-4 tabular-nums">
                <li
                  v-for="row in item.filed_figures.filter((entry) => entry.difference_cents !== 0)"
                  :key="row.code"
                >
                  {{
                    t('taxYear.history.difference', {
                      code: row.code,
                      difference: money(row.difference_cents),
                    })
                  }}
                </li>
              </ul>
            </template>
          </template>
          <span v-if="item.note">{{ item.note }}</span>
          <span v-if="item.reopening">
            {{
              t('taxYear.history.reopened', {
                name: person(item.reopening.reopened_by),
                date: moment(item.reopening.reopened_at),
                reason: item.reopening.reason,
              })
            }}
          </span>
        </li>
      </ul>
    </SectionState>

    <FormDialog
      v-model:open="closing"
      :title="t('taxYear.close.open', { year: String(year) })"
      :description="
        differs
          ? t('taxYear.close.dialogTextDiffers', { year: String(year) })
          : t('taxYear.close.dialogText', { year: String(year) })
      "
      :submit-label="t('taxYear.close.open', { year: String(year) })"
      :failure="failure"
      :busy="busy"
      @submit="close"
    >
      <TextField
        v-model="note"
        :label="t('taxYear.close.note')"
        :hint="differs ? t('taxYear.close.noteHintDiffers') : t('taxYear.close.noteHint')"
        :error="errors.note"
        :required="differs"
        :maxlength="500"
      />
    </FormDialog>
    <FormDialog
      v-model:open="reopening"
      :title="t('taxYear.close.reopen', { year: String(year) })"
      :description="t('taxYear.close.reopenText')"
      :submit-label="t('taxYear.close.reopen', { year: String(year) })"
      :failure="failure"
      :busy="busy"
      @submit="reopen"
    >
      <TextField
        v-model="reason"
        :label="t('taxYear.close.reason')"
        :hint="t('taxYear.close.reasonHint')"
        :error="errors.reason"
        :maxlength="500"
        required
      />
    </FormDialog>
  </section>
</template>
