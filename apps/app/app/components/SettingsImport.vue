<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Download } from '@lucide/vue'
import type { Business, DataImportReport } from '@solobill/api-client'

// Brings the books of earlier years in: check a ZIP, read the report, then import the same file.
const props = defineProps<{ business: Business }>()
const { t } = useI18n()
const notify = useNotify()
const { money, day, person } = useFormat()
const { checkDataImport, importData } = useMutations()
const { busy, failure, run } = useAction()
const businessId = props.business.id!
const owner = computed(() => canManage(props.business.role))
const template = computed(() => `/v1/data-import-template`)

const imports = useDataImportsQuery(businessId)
const items = computed(() => imports.data.value ?? [])
const status = useViewState(imports, () => items.value.length)

const file = shallowRef<File | null>(null)
const error = ref<string>()
const report = shallowRef<DataImportReport | null>(null)
const confirming = ref(false)
const id = useId()

// A report is about one file.
function choose(chosen: File) {
  file.value = chosen
  report.value = null
  error.value = undefined
  failure.value = null
}

async function check() {
  error.value = undefined
  report.value = null
  if (!file.value) error.value = messageKey('form.required')
  else if (file.value.size > maxImportSize) error.value = messageKey('dataImport.tooLarge')
  const chosen = file.value
  if (error.value || !chosen) return
  await run(async () => {
    report.value = await checkDataImport(businessId, chosen)
  })
}

async function carryOut() {
  const chosen = file.value
  if (!chosen) return
  let summary = ''
  const done = await run(async () => {
    const result = await importData(businessId, chosen)
    summary = t('dataImport.done', result.added)
  })
  // The next step needs a new check either way.
  report.value = null
  if (done) notify.success(summary)
}

const moment = (value: string) => day(todayInBerlin(new Date(value)))
</script>

<template>
  <CustomSettingsCard :title="t('dataImport.title')" :description="t('dataImport.text')">
    <div class="flex flex-col gap-6">
      <section class="flex flex-col gap-3">
        <template v-if="owner">
          <UiButton as-child variant="outline" class="self-start max-md:h-11">
            <a :href="template" download>
              <Download aria-hidden="true" />
              {{ t('dataImport.template') }}
            </a>
          </UiButton>
          <form class="flex flex-col gap-3" novalidate @submit.prevent="check">
            <UiField :data-invalid="!!error">
              <UiFieldLabel :for="`${id}-file`">{{ t('dataImport.file') }}</UiFieldLabel>
              <FileInput
                :id="`${id}-file`"
                accept=".zip,application/zip"
                :disabled="busy"
                :aria-invalid="!!error"
                :aria-describedby="error ? `${id}-hint ${id}-error` : `${id}-hint`"
                @choose="choose"
              />
              <UiFieldDescription :id="`${id}-hint`">{{ t('dataImport.fileHint') }}</UiFieldDescription>
              <UiFieldError v-if="error" :id="`${id}-error`" :errors="[t(error)]" />
            </UiField>
            <div class="flex flex-wrap gap-2">
              <UiButton type="submit" class="max-md:h-11" :disabled="busy">{{
                t('dataImport.check')
              }}</UiButton>
              <UiButton
                type="button"
                class="max-md:h-11"
                :disabled="busy || !canImport(report)"
                @click="confirming = true"
              >
                {{ t('dataImport.import') }}
              </UiButton>
            </div>
          </form>
          <p v-if="busy" role="status" class="text-sm">{{ t('dataImport.working') }}</p>
          <ProblemAlert :error="failure" />
          <p v-if="failure" class="text-sm">{{ t('dataImport.lookAtList') }}</p>
        </template>
        <p v-else class="text-sm text-muted-foreground">{{ t('dataImport.ownerOnly') }}</p>
      </section>

      <section v-if="report" class="flex flex-col gap-3" :aria-labelledby="`${id}-report`">
        <h3 :id="`${id}-report`" class="font-semibold">{{ t('dataImport.report') }}</h3>
        <p role="status">
          {{
            report.error_count > 0
              ? t('dataImport.errors', report.error_count)
              : canImport(report)
                ? t('dataImport.ready')
                : t('dataImport.nothingNew')
          }}
        </p>
        <ul class="divide-y rounded-lg border bg-card">
          <li
            v-for="table in report.tables.filter((item) => item.rows > 0)"
            :key="table.table"
            class="flex flex-wrap items-center justify-between gap-2 p-4 text-sm"
          >
            <span class="font-medium">{{ t(`dataImport.table.${table.table}`) }}</span>
            <span class="tabular-nums">
              {{
                t('dataImport.counts', {
                  rows: table.rows,
                  added: table.new,
                  known: table.known,
                })
              }}
            </span>
            <span v-if="table.table !== 'customers'" class="tabular-nums">{{ money(table.sum_cents) }}</span>
          </li>
        </ul>
        <p v-for="match in report.income_matches" :key="match.payment + match.booking_id" class="break-words">
          {{ match.payment }} · {{ match.description }} ·
          {{ match.eligible ? match.booking_id : t('pdfImport.locked') }} · {{ t('pdfImport.resolve') }}
        </p>
        <ul v-if="report.problems.length" class="divide-y rounded-lg border bg-card">
          <li
            v-for="(problem, index) in report.problems"
            :key="index"
            class="flex flex-col gap-1 p-4 text-sm"
          >
            <span class="flex flex-wrap items-center gap-2">
              <UiBadge :variant="problem.severity === 'error' ? 'destructive' : 'outline'">
                {{ t(`dataImport.severity.${problem.severity}`) }}
              </UiBadge>
              <span v-if="problemPlace(problem)" class="font-medium break-all">
                {{ t(problemPlace(problem)!.key, problemPlace(problem)!.values) }}
              </span>
            </span>
            <span class="break-words">{{
              t(importProblemKeys[problem.code], { detail: problem.detail })
            }}</span>
          </li>
        </ul>
        <p v-if="report.problem_count > report.problems.length" class="text-sm">
          {{ t('dataImport.more', { shown: report.problems.length, count: report.problem_count }) }}
        </p>
      </section>

      <section class="flex flex-col gap-3" :aria-labelledby="`${id}-imports`">
        <h3 :id="`${id}-imports`" class="font-semibold">{{ t('dataImport.list.title') }}</h3>
        <SectionState
          :status="status"
          :error="imports.error.value"
          :empty-title="t('dataImport.list.empty.title')"
          :empty-text="t('dataImport.list.empty.text')"
          @retry="imports.refetch()"
        >
          <ul class="divide-y rounded-lg border bg-card" :aria-labelledby="`${id}-imports`">
            <li v-for="item in items" :key="item.id" class="flex flex-col gap-1 p-4 text-sm break-words">
              <span class="font-medium">{{ item.name }}</span>
              <span>
                {{
                  t('dataImport.list.entry', {
                    name: person(item.created_by),
                    date: moment(item.created_at),
                    added: item.added,
                    known: item.known,
                  })
                }}
              </span>
            </li>
          </ul>
        </SectionState>
      </section>

      <ConfirmDialog
        v-model:open="confirming"
        :title="t('dataImport.confirm.title')"
        :description="t('dataImport.confirm.text')"
        :confirm-label="t('dataImport.import')"
        :destructive="false"
        @confirm="carryOut"
      />
    </div>
  </CustomSettingsCard>
</template>
