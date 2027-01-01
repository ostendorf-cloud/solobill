<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Business, Customer, Invoice } from '@solobill/api-client'

// The form of a new or saved draft of an invoice, a correction or a cancellation. A correction
// keeps the customer of its original. A cancellation has only language, reference and notes.
const props = defineProps<{ business: Business; customers: Customer[]; invoice?: Invoice }>()
const emit = defineEmits<{ reload: [] }>()

const { t } = useI18n()
const { createInvoice, updateInvoice, deleteInvoice, issueInvoice } = useMutations()

const correction = props.invoice?.type === 'correction'
const cancellation = props.invoice?.cancellation === true
const kind = cancellation ? 'cancellation' : correction ? 'correction' : 'invoice'

const form = useDraftForm({
  business: () => props.business,
  draft: () => props.invoice,
  path: 'invoices',
  empty: () => emptyInvoice(props.business.default_language ?? 'de-DE'),
  toValues: invoiceValues,
  toInput: toInvoiceInput,
  create: createInvoice,
  update: updateInvoice,
  issue: issueInvoice,
  remove: deleteInvoice,
  texts: () => ({
    saved: t('invoices.saved'),
    issued: t(issueTexts[kind].done),
    deleted: t('invoices.delete.done'),
    draftFileName: t('invoices.draftFileName'),
  }),
})
// A chosen customer brings their reference, unless the field holds one that was typed.
watch(
  () => form.values.customerId,
  (id, previous) => {
    const referenceOf = (wanted: string) =>
      props.customers.find((item) => item.id === wanted)?.buyer_reference
    const reference = referenceOf(id)
    const held = form.values.buyerReference
    if (held === '' || held === referenceOf(previous)) {
      form.values.buyerReference = reference ?? ''
    }
  },
)
const { customerOptions, languageOptions } = useDocumentOptions({
  customers: () => props.customers,
  values: () => form.values,
  saved: () => form.saved,
})

const terms = useTermsQuery(props.business.id!)
const accounts = useMoneyAccountsQuery(props.business.id!)
const cashOptions = computed(() =>
  (accounts.data.value ?? [])
    .filter((a) => !a.archived && a.type === 'cash')
    .map((a) => ({ value: a.id, label: a.name })),
)
const paid = computed(() => !!form.values.paymentTermId && form.values.paymentDays === undefined)
const termOptions = computed(() => {
  const options = (terms.data.value?.items ?? []).map((term) => ({ value: term.id!, label: term.name }))
  const current = form.values.paymentTermId
  if (current && !options.some((o) => o.value === current))
    options.push({ value: current, label: t('terms.retired') })
  return [{ value: 'manual', label: t('terms.manual') }, ...options]
})
function updateText() {
  const v = form.values
  if (!v.textOverride) v.paymentTerms = expandTerms(v.paymentTemplate, v.paymentDays, v.dueDate, v.language)
}
function selectTerm(id: string) {
  const v = form.values
  const term = terms.data.value?.items.find((item) => item.id === id)
  v.paymentTermId = term?.id ?? ''
  v.paymentDays = term?.days
  v.dateOverride = false
  v.textOverride = false
  v.reselect = !!term
  v.cashAccountId = ''
  v.paymentDate = paid.value ? todayInBerlin() : ''
  v.dueDate = term?.days === undefined ? '' : dueDay(todayInBerlin(), term.days)
  v.paymentTemplate = term ? (v.language === 'de-DE' ? term.text_de : term.text_en) : ''
  updateText()
  if (paid.value && cashOptions.value.length === 1) v.cashAccountId = cashOptions.value[0]!.value
}
watch(
  () => (terms.data.value ? form.values.customerId : undefined),
  (id) => {
    const items = terms.data.value?.items
    if (!id || !items || correction || form.saved) return
    const preferred = props.customers.find((customer) => customer.id === id)?.payment_term_id
    selectTerm(preferred ?? items.find((term) => term.is_default)?.id ?? 'manual')
  },
  { immediate: true },
)
watch(
  () => form.values.language,
  () => {
    const v = form.values
    const term = terms.data.value?.items.find((item) => item.id === v.paymentTermId)
    if (term) {
      v.paymentTemplate = v.language === 'de-DE' ? term.text_de : term.text_en
      updateText()
    }
  },
)
watch(
  cashOptions,
  (options) => {
    if (paid.value && !form.values.cashAccountId && options.length === 1)
      form.values.cashAccountId = options[0]!.value
  },
  { immediate: true },
)
const issueTexts = {
  invoice: {
    action: messageKey('invoices.issue.action'),
    title: messageKey('invoices.issue.title'),
    text: messageKey('invoices.issue.text'),
    done: messageKey('invoices.issue.done'),
  },
  correction: {
    action: messageKey('corrections.issue.action'),
    title: messageKey('corrections.issue.title'),
    text: messageKey('corrections.issue.text'),
    done: messageKey('corrections.issue.done'),
  },
  cancellation: {
    action: messageKey('cancellations.issue.action'),
    title: messageKey('cancellations.issue.title'),
    text: messageKey('cancellations.issue.text'),
    done: messageKey('cancellations.issue.done'),
  },
}
const amounts = computed(() => (form.dirty ? [] : (form.saved?.lines.map((line) => line.net_cents) ?? [])))
function changeDate() {
  form.values.dateOverride = true
  updateText()
}
</script>

<template>
  <form ref="formElement" novalidate class="flex flex-col gap-6" @submit.prevent="form.save">
    <CustomPageFrame kind="split">
      <div class="grid gap-6">
        <RegimeNotice
          :business-id="business.id!"
          :regime="form.regime"
          :changed="form.regimeChanged"
          :original-date="invoice?.corrects?.issue_date"
        />

        <fieldset class="flex min-w-0 flex-col gap-6" :disabled="form.busy" :inert="form.busy">
          <div class="grid gap-4 sm:grid-cols-2 2xl:grid-cols-3">
            <FactList
              v-if="correction"
              :items="[{ label: t('fields.customer'), value: invoice!.customer_name }]"
            />
            <SelectField
              v-else
              v-model="form.values.customerId"
              :label="t('fields.customer')"
              :options="customerOptions"
              :error="form.errorOf('customer_id')"
            />
            <SelectField
              v-model="form.values.language"
              :label="t('fields.invoiceLanguage')"
              :options="languageOptions"
            />
            <template v-if="!cancellation">
              <TextField
                v-model="form.values.serviceFrom"
                type="date"
                :label="t('fields.serviceFrom')"
                :error="form.errorOf('service_date_from')"
              />
              <TextField
                v-model="form.values.serviceTo"
                type="date"
                :label="t('fields.serviceTo')"
                :hint="t('invoices.serviceToHint')"
                :error="form.errorOf('service_date_to')"
              />
              <SelectField
                v-if="!correction"
                :label="t('terms.choice')"
                :options="termOptions"
                :model-value="form.values.paymentTermId || 'manual'"
                @update:model-value="selectTerm"
              />
              <UiButton
                v-if="
                  form.values.paymentTermId &&
                  terms.data.value?.items.some((item) => item.id === form.values.paymentTermId)
                "
                type="button"
                variant="outline"
                @click="selectTerm(form.values.paymentTermId)"
                >{{ t('terms.reset') }}</UiButton
              >
              <ProblemAlert :error="terms.error.value" />
              <template v-if="paid">
                <p>{{ t('terms.warning') }}</p>
                <TextField
                  v-model="form.values.paymentDate"
                  :label="t('fields.paymentDate')"
                  type="date"
                  @update:model-value="form.values.dateOverride = true"
                />
                <ProblemAlert :error="accounts.error.value" />
                <SelectField
                  v-if="cashOptions.length"
                  v-model="form.values.cashAccountId"
                  :label="t('fields.moneyAccount')"
                  :options="cashOptions"
                />
                <NoMoneyAccount v-else :business-id="business.id!" :manages="canManage(business.role)" />
              </template>
              <TextField
                v-else
                v-model="form.values.dueDate"
                type="date"
                :label="t('fields.dueDate')"
                :error="form.errorOf('due_date')"
                @update:model-value="changeDate"
              />
            </template>
            <TextField
              v-model="form.values.subject"
              :label="t('fields.documentSubject')"
              :maxlength="200"
              :error="form.errorOf('subject')"
            />
            <TextField
              v-model="form.values.customerReference"
              :label="t('fields.customerReference')"
              :maxlength="200"
              :error="form.errorOf('customer_reference')"
            />
            <TextField
              v-model="form.values.buyerReference"
              :label="t('fields.buyerReference')"
              :hint="t('invoices.buyerReferenceHint')"
              :maxlength="200"
              :error="form.errorOf('buyer_reference')"
            />
          </div>

          <TaxCaseFields
            v-if="!cancellation"
            v-model:tax-case="form.values.taxCase"
            v-model:reason="form.values.taxExemptionReason"
            :regime="form.regime"
            :error-of="form.errorOf"
          />
          <template v-if="!cancellation">
            <LineFields
              v-model:lines="form.values.lines"
              :regime="form.regime"
              :tax-case="taxCaseUnder(form.regime, form.values.taxCase)"
              :amounts="amounts"
              :error-of="form.errorOf"
              @removed="form.clearErrors"
            />
            <div>
              <DiscountFields
                v-model:kind="form.values.discountKind"
                v-model:value="form.values.discount"
                :label="t('discount.document')"
                :error="form.errorOf('discount')"
              />
            </div>
          </template>
          <div class="grid gap-4">
            <TextField
              v-if="!cancellation"
              v-model="form.values.paymentTerms"
              multiline
              :label="t('fields.paymentTerms')"
              :hint="t('invoices.paymentTermsHint')"
              :maxlength="1000"
              :error="form.errorOf('payment_terms')"
              @update:model-value="form.values.textOverride = true"
            />
            <TextField
              v-model="form.values.notes"
              multiline
              :label="t('fields.notes')"
              :hint="t('invoices.notesHint')"
              :maxlength="1000"
              :error="form.errorOf('notes')"
            />
          </div>
        </fieldset>
      </div>
      <template #aside>
        <div class="flex min-w-0 flex-col gap-6">
          <DraftActions
            v-model:leaving="form.leaving"
            draft="invoices"
            :business-id="business.id!"
            :form="form"
            :customer-id="form.values.customerId"
            :totals="form.saved?.totals"
            :totals-regime="form.saved?.vat_regime"
            :tax-case="form.saved?.tax_case"
            :formats="form.saved?.e_invoice"
            :issue-label="t(issueTexts[kind].action)"
            :issue-title="t(issueTexts[kind].title)"
            :issue-text="t(issueTexts[kind].text)"
            @reload="emit('reload')"
          />
        </div>
      </template>
    </CustomPageFrame>
  </form>
</template>
