<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { taxCases, type Schemas, type DataImportReport } from '@solobill/api-client'

const props = defineProps<{ businessId: string; back: string; quotes: boolean }>()
const { t } = useI18n()
const { money, day } = useFormat()
const validating = ref(false)
const fieldError = (value?: string) =>
  validating.value && !value?.trim() ? messageKey('form.required') : undefined
function amount(value?: string) {
  const cents = parseDecimal(value?.replace(',', '.') ?? '', 'en-US', 2)
  return cents === null ? value : money(cents)
}
function needsAccount(row: Record<string, string>) {
  return (row.date ?? '') >= '2024-01-01' || (row.tax_year ?? '') >= '2024'
}
function editPayment(row: Record<string, string>, key: string, value: string) {
  row[key] = value
  delete row.replace_income
}
const notify = useNotify()
const { busy, run, failure } = useAction()
const { previewPdfs, checkPdfs, commitPdfs } = useMutations()
const customers = useCustomersQuery(props.businessId)
const accounts = useMoneyAccountsQuery(props.businessId)
const source = ref<'lexoffice' | 'papierkram'>('lexoffice')
const files = shallowRef<File[]>([])
const lists = shallowRef<File[]>([])
const docs = ref<Schemas['PdfReview'][]>([])
const at = ref(0)
const current = computed(() => docs.value[at.value])
const report = shallowRef<DataImportReport>()
const selected = computed(() => docs.value.filter((d) => d.confirmed))
const keys = computed(() => [
  'number',
  'issue_date',
  ...(current.value?.kind === 'quote'
    ? ['valid_until']
    : ['service_from', 'service_to', 'due_date', 'source_quote']),
  'net_19',
  'vat_19',
  'net_7',
  'vat_7',
  'net_0',
  'gross',
  'sequence',
  'sequence_year',
])
const buyerKeys = ['name', 'street', 'postal_code', 'city', 'country_code', 'email', 'vat_id']
const customerOptions = computed(() => [
  { value: 'new', label: t('pdfImport.new') },
  ...(customers.data.value ?? []).filter((c) => !c.archived).map((c) => ({ value: c.id, label: c.name })),
])
const choices = (values: string[]) => values.map((value) => ({ value, label: t(`pdfImport.${value}`) }))
const focus = async () => {
  await nextTick()
  document.querySelector<HTMLElement>('main h1')?.focus()
}
function picked(e: Event) {
  return Array.from((e.target as HTMLInputElement).files ?? [])
}
async function preview() {
  await run(async () => {
    const result = await previewPdfs(props.businessId, source.value, files.value, lists.value)
    docs.value = result.documents.map((d, i) => {
      if (props.quotes && !d.fields.number) d.kind = 'quote'
      d.fields.customer = 'new'
      d.fields.tax_case ||= 'domestic'
      d.customer.reference ||= 'C-' + d.id.slice(0, 12)
      if (!d.fields.number) d.fields.number = ''
      if (!files.value[i]) throw new Error()
      return d
    })
    await focus()
  })
}
function move(index: number) {
  report.value = undefined
  at.value = index
  validating.value = false
  failure.value = null
  void focus()
}
async function next(confirmed: boolean) {
  if (!current.value) return
  if (confirmed) {
    validating.value = true
    await nextTick()
    const invalid = document.querySelector<HTMLElement>('main form [aria-invalid="true"]')
    if (invalid) {
      invalid.focus()
      return
    }
  }
  current.value.confirmed = confirmed
  move(at.value + 1)
}
function submission() {
  const originals = files.value.filter((_, i) => docs.value[i]?.confirmed)
  const documents = selected.value.map(reviewedDocument)
  return [props.businessId, source.value, originals, [] as File[], documents] as const
}
async function check() {
  await run(async () => {
    report.value = await checkPdfs(...submission())
    await focus()
  })
}
async function save() {
  if (!canImport(report.value ?? null)) return
  report.value = undefined
  await run(async () => {
    const result = await commitPdfs(...submission())
    notify.success(t('dataImport.done', result.added))
    await navigateTo(props.back)
  })
}
function addPayment() {
  const d = current.value
  if (!d) return
  let n = 1
  const prefix = 'P-' + d.id.slice(0, 12) + '-'
  while (d.payments.some((p) => p.reference?.trim() === prefix + n)) n++
  d.payments.push({
    reference: prefix + n,
    amount: '',
    date: '',
    account: '',
    tax_year: '',
  })
}
function payment(ref: string) {
  return selected.value
    .filter((d) => d.kind === 'invoice')
    .flatMap((d) => d.payments)
    .find((p) => p.reference?.trim() === ref)
}
function chooseIncome(reference: string, value: string) {
  const row = payment(reference)
  if (row) row.replace_income = value
  report.value = undefined
}
const matches = computed(() => report.value?.income_matches ?? [])
</script>

<template>
  <ViewFrame
    :title="t('pdfImport.title')"
    :status="'content'"
    :back="{ to: back, label: t('pdfImport.cancel') }"
  >
    <template v-if="current" #document><DocumentViewer :key="at" :file="files[at]" /></template>
    <ProblemAlert :error="failure" />
    <fieldset
      v-if="!docs.length"
      class="flex max-w-xl flex-col gap-5 rounded-lg border bg-card p-5"
      :disabled="busy"
    >
      <p>{{ t('pdfImport.limits') }}</p>
      <SelectField
        v-model="source"
        :label="t('pdfImport.source')"
        :options="[
          { value: 'lexoffice', label: 'Lexware Office' },
          { value: 'papierkram', label: 'Papierkram' },
        ]"
      />
      <label class="grid gap-2 text-sm font-medium"
        >{{ t('pdfImport.files')
        }}<input
          class="min-h-11 w-full max-w-[720px] rounded-md border p-2"
          type="file"
          multiple
          accept="application/pdf"
          @change="files = picked($event)"
      /></label>
      <label class="grid gap-2 text-sm font-medium"
        >{{ t('pdfImport.lists')
        }}<input
          class="min-h-11 w-full max-w-[720px] rounded-md border p-2"
          type="file"
          multiple
          accept=".csv"
          @change="lists = picked($event)"
      /></label>
      <UiButton :disabled="busy || !files.length" @click="preview">{{ t('pdfImport.preview') }}</UiButton>
    </fieldset>
    <form v-else-if="current" :key="at" class="flex min-w-0 flex-col gap-4" @submit.prevent="next(true)">
      <h2 class="font-semibold" aria-live="polite">
        {{ t('pdfImport.progress', { current: at + 1, total: docs.length }) }} · {{ files[at]?.name }}
      </h2>
      <p>{{ t('pdfImport.review') }}</p>
      <p v-for="warning in current.warnings" :key="warning" class="rounded-md bg-muted p-3">
        {{ t(`pdfImport.${warning.split(':')[0]}`) }} {{ warning.split(':')[1] }}
      </p>
      <SelectField
        v-model="current.kind"
        :label="t('pdfImport.kind')"
        :options="choices(['invoice', 'quote'])"
      />
      <SelectField
        v-if="current.kind === 'quote'"
        :model-value="current.fields.status ?? ''"
        :label="t('pdfImport.status')"
        :error="fieldError(current.fields.status)"
        :options="[{ value: '', label: t('pdfImport.choose') }, ...choices(['open', 'accepted', 'declined'])]"
        @update:model-value="current.fields.status = $event"
      />
      <SelectField
        :model-value="current.fields.customer ?? 'new'"
        :label="t('pdfImport.customer')"
        :options="customerOptions"
        @update:model-value="current.fields.customer = $event"
      />
      <ProblemAlert :error="customers.error.value" />
      <div v-if="current.fields.customer === 'new'" class="grid gap-3 sm:grid-cols-2">
        <TextField
          v-for="k in ['reference', ...buyerKeys]"
          :key="k"
          :model-value="current.customer[k] ?? ''"
          :label="t(`pdfImport.${k}`)"
          :required="k === 'reference' || k === 'name'"
          :error="k === 'reference' || k === 'name' ? fieldError(current.customer[k]) : undefined"
          @update:model-value="current.customer[k] = $event"
        />
      </div>
      <SelectField
        :model-value="current.fields.tax_case ?? 'domestic'"
        :options="taxCases.map((value) => ({ value, label: t(`taxCase.${value}.label`) }))"
        :label="t('pdfImport.tax_case')"
        @update:model-value="current.fields.tax_case = $event"
      />
      <div class="grid gap-3 sm:grid-cols-2">
        <TextField
          v-for="k in keys"
          :key="k"
          :model-value="current.fields[k] ?? ''"
          :type="
            ['issue_date', 'service_from', 'service_to', 'due_date', 'valid_until'].includes(k)
              ? 'date'
              : 'text'
          "
          :required="['number', 'issue_date', 'valid_until', 'gross'].includes(k)"
          :hint="current.sources[k]?.toUpperCase()"
          :error="
            ['number', 'issue_date', 'valid_until', 'gross'].includes(k)
              ? fieldError(current.fields[k])
              : undefined
          "
          :label="t(`pdfImport.${k}`)"
          @update:model-value="current.fields[k] = $event"
        />
      </div>
      <template v-if="current.kind === 'invoice'">
        <p>{{ t('pdfImport.explain') }}</p>
        <ProblemAlert :error="accounts.error.value" />
        <div
          v-for="(p, i) in current.payments"
          :key="i"
          class="grid gap-3 rounded-lg border p-3 sm:grid-cols-2"
        >
          <TextField
            v-for="k in ['reference', 'date', 'amount', 'tax_year']"
            :key="k"
            :model-value="p[k] ?? ''"
            :type="k === 'date' ? 'date' : 'text'"
            :label="t(`pdfImport.${k}`)"
            :required="k !== 'tax_year'"
            :error="k !== 'tax_year' ? fieldError(p[k]) : undefined"
            @update:model-value="editPayment(p, k, $event)"
          />
          <SelectField
            :model-value="p.account ?? ''"
            :label="t('pdfImport.account')"
            :options="[
              { value: '', label: t('pdfImport.choose') },
              ...(accounts.data.value ?? [])
                .filter((a) => !a.archived)
                .map((a) => ({ value: a.name, label: a.name })),
            ]"
            :error="needsAccount(p) ? fieldError(p.account) : undefined"
            @update:model-value="editPayment(p, 'account', $event)"
          />
          <UiButton type="button" variant="outline" @click="current.payments.splice(i, 1)">{{
            t('pdfImport.remove')
          }}</UiButton>
        </div>
        <UiButton type="button" variant="outline" @click="addPayment">{{ t('pdfImport.payment') }}</UiButton>
      </template>
      <div class="flex flex-wrap gap-3">
        <UiButton v-if="at" type="button" variant="outline" @click="move(at - 1)">{{
          t('pdfImport.back')
        }}</UiButton>
        <UiButton type="button" variant="outline" @click="next(false)">{{ t('pdfImport.skip') }}</UiButton>
        <UiButton type="submit">{{ t('pdfImport.confirm') }}</UiButton>
      </div>
    </form>
    <fieldset v-else class="grid gap-4" :disabled="busy">
      <p>{{ t('pdfImport.summary') }}</p>
      <UiButton
        v-for="(d, i) in docs"
        :key="i"
        variant="outline"
        class="h-auto justify-start whitespace-normal"
        @click="move(i)"
        >{{ files[i]?.name }} ·
        {{ d.confirmed ? d.fields.number + ' · ' + amount(d.fields.gross) : t('pdfImport.skip') }}</UiButton
      >
      <template v-for="d in selected" :key="d.id">
        <p v-if="d.kind === 'quote'">{{ d.fields.number }} · {{ t(`pdfImport.${d.fields.status}`) }}</p>
        <template v-else>
          <p v-for="p in d.payments" :key="p.reference" class="break-words">
            {{ d.fields.number }} · {{ p.reference }} · {{ day(p.date!) }} · {{ amount(p.amount) }} ·
            {{ needsAccount(p) ? p.account : t('pdfImport.historical') }}
            <strong v-if="p.replace_income">{{
              p.replace_income === 'distinct'
                ? t('pdfImport.distinct')
                : t('pdfImport.replace') + ' ' + p.replace_income
            }}</strong>
          </p>
        </template>
      </template>
      <template v-if="report">
        <p v-for="row in report.tables.filter((r) => r.rows)" :key="row.table">
          {{ t(`dataImport.table.${row.table}`) }} ·
          {{ t('dataImport.counts', { rows: row.rows, added: row.new, known: row.known }) }}
        </p>
        <p v-for="(problem, i) in report.problems" :key="i" role="alert">
          {{ problem.table }} · {{ problem.row }} · {{ problem.column }} ·
          {{ t(importProblemKeys[problem.code], { detail: problem.detail }) }}
        </p>
        <div
          v-for="m in matches"
          :key="m.payment + m.booking_id"
          class="flex flex-wrap gap-3 rounded-lg border p-3"
        >
          <p>{{ m.payment }} · {{ m.description }} · {{ m.booking_id }}</p>
          <UiButton
            v-if="m.eligible && payment(m.payment)"
            variant="outline"
            @click="chooseIncome(m.payment, m.booking_id)"
            >{{ t('pdfImport.replace') }}</UiButton
          >
          <p v-else>{{ t('pdfImport.locked') }}</p>
          <UiButton
            v-if="payment(m.payment)"
            variant="outline"
            @click="chooseIncome(m.payment, 'distinct')"
            >{{ t('pdfImport.distinct') }}</UiButton
          >
        </div>
      </template>
      <UiButton v-if="canImport(report ?? null)" @click="save">{{ t('pdfImport.save') }}</UiButton>
      <UiButton v-else :disabled="!selected.length" @click="check">{{ t('pdfImport.check') }}</UiButton>
    </fieldset>
  </ViewFrame>
</template>
