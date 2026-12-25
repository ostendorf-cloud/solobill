<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Download, Plus, Send, Trash2 } from '@lucide/vue'
import {
  ApiError,
  languages as apiLanguages,
  units,
  type Business,
  type Customer,
  type Invoice,
} from '@solobill/api-client'

// The form of a new or saved draft. The totals are those the API computed for the saved draft.
const props = defineProps<{ business: Business; customers: Customer[]; invoice?: Invoice }>()
const emit = defineEmits<{ reload: [] }>()

const { t, locale } = useI18n()
const localePath = useLocalePath()
const notify = useNotify()
const { money, rate } = useFormat()
const { languages } = useAppearance()
const { createInvoice, updateInvoice, deleteInvoice, issueInvoice } = useMutations()
const download = usePdfDownload()
const { busy, failure, run } = useAction()

// The text in the fields is read in the language it was written in.
const inputLocale = locale.value
const saved = shallowRef(props.invoice)
const values = ref(
  props.invoice
    ? invoiceValues(props.invoice, inputLocale)
    : emptyInvoice(props.business.default_language ?? 'de-DE'),
)
const snapshot = () => JSON.stringify(values.value)
const baseline = ref(snapshot())
const dirty = computed(() => snapshot() !== baseline.value)
const { open: leaving, leave } = useUnsavedGuard(dirty)

// The API takes the VAT regime of today when it saves.
const regime = computed(() => props.business.current_vat_regime || null)
const regimeChanged = computed(
  () => !!saved.value && !!regime.value && saved.value.vat_regime !== regime.value,
)
const errors = ref<Record<string, string>>({})
const form = useTemplateRef<HTMLFormElement>('form')
const deleting = ref(false)
const issuing = ref(false)
const stale = computed(() => failure.value instanceof ApiError && failure.value.code === 'draft_changed')

const customerOptions = computed(() => [
  { value: '', label: t('invoices.chooseCustomer') },
  ...props.customers
    .filter((item) => !item.archived || item.id === saved.value?.customer_id)
    .map((item) => ({ value: item.id, label: item.name })),
])
const languageOptions = computed(() =>
  apiLanguages.map((code) => ({
    value: code,
    label: languages.value.find((item) => item.code === code)?.name ?? code,
  })),
)
const unitOptions = computed(() => units.map((value) => ({ value, label: t(`unit.${value}`) })))
const rateOptions = computed(() =>
  standardRates.map((value) => ({ value: String(value), label: rate(value) })),
)

// A new draft takes the language of its customer.
watch(
  () => values.value.customerId,
  (id) => {
    const customer = props.customers.find((item) => item.id === id)
    if (customer && !saved.value) values.value.language = customer.language
  },
)

// The fields the API named when it refused to issue.
const apiErrors = computed(() => {
  const result: Record<string, string> = {}
  if (!(failure.value instanceof ApiError)) return result
  for (const field of failure.value.fields) {
    const { path, codeKey } = describeField(field)
    result[path === 'service_period' ? 'service_date_from' : path] = codeKey
  }
  return result
})
const errorOf = (path: string) => errors.value[path] ?? apiErrors.value[path]
const linesError = computed(() => errorOf('lines'))

function addLine() {
  values.value.lines.push(emptyLine())
}
function removeLine(index: number) {
  values.value.lines.splice(index, 1)
  errors.value = {}
}

async function focusProblem() {
  await nextTick()
  const target =
    form.value?.querySelector<HTMLElement>('[role="alert"][tabindex]') ??
    form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')
  target?.focus()
}

/** Saves the draft and returns it. Returns null when the form is wrong. */
async function store(): Promise<Invoice | null> {
  errors.value = {}
  if (!regime.value)
    throw new ApiError(409, 'vat_regime_missing', { title: '', status: 409, code: 'vat_regime_missing' })
  const result = toInvoiceInput(values.value, regime.value, inputLocale)
  if (!result.input) {
    errors.value = result.errors
    return null
  }
  const invoice = saved.value
    ? await updateInvoice(props.business.id!, saved.value.id, result.input, saved.value.revision)
    : await createInvoice(props.business.id!, result.input)
  saved.value = invoice
  values.value = invoiceValues(invoice, inputLocale)
  baseline.value = snapshot()
  return invoice
}

/** The saved draft as it stands on the page: unsaved changes are saved first. */
async function current(): Promise<Invoice | null> {
  return !saved.value || dirty.value || regimeChanged.value ? store() : saved.value
}

async function save() {
  const isNew = !saved.value
  let invoice: Invoice | null = null
  const done = await run(async () => (invoice = await store()))
  const result = invoice as Invoice | null
  if (done && result) {
    notify.success(t('invoices.saved'))
    if (isNew) await navigateTo(localePath(`/businesses/${props.business.id}/invoices/${result.id}`))
  } else await focusProblem()
}

async function preview() {
  const done = await run(async () => {
    const invoice = await current()
    if (invoice) await download(props.business.id!, invoice.id, t('invoices.draftFileName'))
  })
  if (!done || Object.keys(errors.value).length > 0) await focusProblem()
}

async function issue() {
  let issued = false
  const done = await run(async () => {
    const invoice = await current()
    if (!invoice) return
    await issueInvoice(props.business.id!, invoice.id, invoice.revision)
    baseline.value = snapshot()
    issued = true
  })
  if (done && issued) notify.success(t('invoices.issue.done'))
  else await focusProblem()
}

async function remove() {
  const invoice = saved.value
  if (!invoice) return
  const done = await run(() => deleteInvoice(props.business.id!, invoice.id))
  if (!done) return focusProblem()
  baseline.value = snapshot()
  notify.success(t('invoices.delete.done'))
  await navigateTo(localePath(`/businesses/${props.business.id}/invoices`))
}
</script>

<template>
  <form ref="form" novalidate class="flex flex-col gap-6" @submit.prevent="save">
    <UiAlert v-if="!regime" role="alert">
      <UiAlertDescription>
        <p>{{ t('invoices.noRegime') }}</p>
        <NuxtLink
          :to="localePath(`/businesses/${business.id}/settings?tab=vat`)"
          class="inline-block py-1 underline"
        >
          {{ t('invoices.toVat') }}
        </NuxtLink>
      </UiAlertDescription>
    </UiAlert>
    <UiAlert v-else-if="regimeChanged" role="status">
      <UiAlertDescription>{{
        t('invoices.regimeChanged', { regime: t(`vatRegime.${regime}`) })
      }}</UiAlertDescription>
    </UiAlert>

    <div class="grid max-w-3xl gap-4 sm:grid-cols-2">
      <SelectField
        v-model="values.customerId"
        :label="t('fields.customer')"
        :options="customerOptions"
        :error="errorOf('customer_id')"
      />
      <SelectField
        v-model="values.language"
        :label="t('fields.invoiceLanguage')"
        :options="languageOptions"
      />
      <TextField
        v-model="values.serviceFrom"
        type="date"
        :label="t('fields.serviceFrom')"
        :error="errorOf('service_date_from')"
      />
      <TextField
        v-model="values.serviceTo"
        type="date"
        :label="t('fields.serviceTo')"
        :hint="t('invoices.serviceToHint')"
        :error="errorOf('service_date_to')"
      />
      <TextField
        v-model="values.dueDate"
        type="date"
        :label="t('fields.dueDate')"
        :error="errorOf('due_date')"
      />
      <TextField
        v-model="values.customerReference"
        :label="t('fields.customerReference')"
        :maxlength="200"
        :error="errorOf('customer_reference')"
      />
    </div>

    <section class="flex flex-col gap-3">
      <h2 class="font-semibold">{{ t('fields.lines') }}</h2>
      <p v-if="linesError" class="text-sm text-destructive">{{ t(linesError) }}</p>
      <fieldset
        v-for="(line, index) in values.lines"
        :key="line.key"
        class="flex min-w-0 flex-col gap-4 rounded-lg border bg-card p-4"
      >
        <legend class="px-1 text-sm font-medium">{{ t('invoices.line', { number: index + 1 }) }}</legend>
        <TextField
          v-model="line.description"
          multiline
          :label="t('fields.description')"
          :maxlength="1000"
          :error="errorOf(`lines[${index}].description`)"
        />
        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <TextField
            v-model="line.quantity"
            inputmode="decimal"
            :label="t('fields.quantity')"
            :error="errorOf(`lines[${index}].quantity_thousandths`)"
          />
          <SelectField v-model="line.unit" :label="t('fields.unit')" :options="unitOptions" />
          <TextField
            v-model="line.price"
            inputmode="decimal"
            :label="t('fields.unitPrice')"
            :error="errorOf(`lines[${index}].unit_price_cents`)"
          />
          <SelectField
            v-if="regime === 'standard'"
            v-model="line.rate"
            :label="t('fields.vatRate')"
            :options="rateOptions"
          />
        </div>
        <div class="flex flex-wrap items-center justify-between gap-3">
          <p class="text-sm tabular-nums">
            <template v-if="!dirty && saved?.lines[index]">
              {{ t('invoices.lineNet', { amount: money(saved.lines[index]!.net_cents) }) }}
            </template>
          </p>
          <UiButton type="button" variant="ghost" class="max-md:h-11" @click="removeLine(index)">
            <Trash2 aria-hidden="true" />
            {{ t('invoices.removeLine') }} <span class="sr-only">{{ index + 1 }}</span>
          </UiButton>
        </div>
      </fieldset>
      <div>
        <UiButton
          type="button"
          variant="outline"
          class="max-md:h-11"
          :disabled="values.lines.length >= 200"
          @click="addLine"
        >
          <Plus aria-hidden="true" />
          {{ t('invoices.addLine') }}
        </UiButton>
      </div>
    </section>

    <div class="grid max-w-3xl gap-4">
      <TextField
        v-model="values.paymentTerms"
        multiline
        :label="t('fields.paymentTerms')"
        :hint="t('invoices.paymentTermsHint')"
        :maxlength="1000"
        :error="errorOf('payment_terms')"
      />
      <TextField
        v-model="values.notes"
        multiline
        :label="t('fields.notes')"
        :hint="t('invoices.notesHint')"
        :maxlength="1000"
        :error="errorOf('notes')"
      />
    </div>

    <section class="flex max-w-md flex-col gap-2" aria-live="polite">
      <h2 class="font-semibold">{{ t('totals.title') }}</h2>
      <template v-if="saved">
        <p v-if="dirty" class="text-sm text-muted-foreground">{{ t('totals.stale') }}</p>
        <TotalsList :totals="saved.totals" :regime="saved.vat_regime" />
      </template>
      <p v-else class="text-sm text-muted-foreground">{{ t('totals.afterSave') }}</p>
    </section>

    <ProblemAlert :error="failure" :business-id="business.id" :customer-id="values.customerId" />
    <div v-if="stale">
      <UiButton type="button" variant="outline" class="max-md:h-11" @click="emit('reload')">{{
        t('invoices.reload')
      }}</UiButton>
    </div>

    <div class="flex flex-wrap gap-3">
      <UiButton type="submit" class="max-md:h-11" :disabled="busy">{{ t('invoices.save') }}</UiButton>
      <template v-if="saved">
        <UiButton type="button" variant="outline" class="max-md:h-11" :disabled="busy" @click="preview">
          <Download aria-hidden="true" />
          {{ t('invoices.preview') }}
        </UiButton>
        <UiButton
          type="button"
          variant="outline"
          class="max-md:h-11"
          :disabled="busy"
          @click="issuing = true"
        >
          <Send aria-hidden="true" />
          {{ t('invoices.issue.action') }}
        </UiButton>
        <UiButton type="button" variant="ghost" class="max-md:h-11" :disabled="busy" @click="deleting = true">
          <Trash2 aria-hidden="true" />
          {{ t('invoices.delete.action') }}
        </UiButton>
      </template>
    </div>

    <ConfirmDialog
      v-model:open="issuing"
      :destructive="false"
      :title="t('invoices.issue.title')"
      :description="t('invoices.issue.text')"
      :confirm-label="t('invoices.issue.action')"
      @confirm="issue"
    />
    <ConfirmDialog
      v-model:open="deleting"
      :title="t('invoices.delete.title')"
      :description="t('invoices.delete.text')"
      :confirm-label="t('invoices.delete.action')"
      @confirm="remove"
    />
    <ConfirmDialog
      v-model:open="leaving"
      :title="t('unsaved.title')"
      :description="t('unsaved.text')"
      :confirm-label="t('unsaved.leave')"
      @confirm="leave"
    />
  </form>
</template>
