<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Business, Customer, Invoice } from '@solobill/api-client'

// The form of a new or saved draft of an invoice, a correction or a cancellation. A correction
// keeps the customer of its original. A cancellation has only texts, language and references.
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
  kind: cancellation ? 'cancellation' : 'invoice',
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
// Nothing was typed by hand yet, so the fields of the own text show themselves.
const more = ref(false)
function chooseTerm(id: string) {
  selectTerm(id)
  if (id === 'manual') more.value = true
}
const deleting = ref(false)
function changeDate() {
  form.values.dateOverride = true
  updateText()
}
</script>

<template>
  <form id="draft-form" ref="formElement" class="editor-fields" novalidate @submit.prevent="form.save">
    <DraftActions
      v-model:leaving="form.leaving"
      v-model:deleting="deleting"
      draft="invoices"
      :business-id="business.id!"
      :form="form"
      :customer-id="form.values.customerId"
      :formats="form.saved?.e_invoice"
      :issue-label="t(issueTexts[kind].action)"
      :issue-title="t(issueTexts[kind].title)"
      :issue-text="t(issueTexts[kind].text)"
      @reload="emit('reload')"
    >
      <RegimeNotice
        :business-id="business.id!"
        :regime="form.regime"
        :changed="form.regimeChanged"
        :original-date="invoice?.corrects?.issue_date"
      />
      <fieldset class="flex min-w-0 flex-col gap-3.5" :disabled="form.busy" :inert="form.busy">
        <FactList
          v-if="correction"
          :items="[{ label: t('fields.customer'), value: invoice!.customer_name }]"
        />
        <SelectField
          v-else
          v-model="form.values.customerId"
          data-field="customer_id"
          :label="t('fields.customer')"
          :options="customerOptions"
          :error="form.errorOf('customer_id')"
        />
        <TextField
          v-model="form.values.subject"
          data-field="subject"
          :label="t('fields.documentSubject')"
          :maxlength="200"
          :error="form.errorOf('subject')"
        />
        <template v-if="!cancellation">
          <div class="grid grid-cols-2 items-start gap-3">
            <ServiceField
              v-model:from="form.values.serviceFrom"
              v-model:to="form.values.serviceTo"
              :error-of="form.errorOf"
            />
            <SelectField
              v-if="!correction"
              data-field="payment_term_id"
              :label="t('draft.terms')"
              :options="termOptions"
              :model-value="form.values.paymentTermId || 'manual'"
              @update:model-value="chooseTerm"
            />
            <TextField
              v-else-if="!paid"
              v-model="form.values.dueDate"
              data-field="due_date"
              type="date"
              :label="t('fields.dueDate')"
              :error="form.errorOf('due_date')"
              @update:model-value="changeDate"
            />
          </div>
          <ProblemAlert :error="terms.error.value" />
          <div v-if="paid" class="grid gap-3.5 rounded-lg border p-3">
            <p class="text-sm">{{ t('terms.warning') }}</p>
            <TextField
              v-model="form.values.paymentDate"
              data-field="payment_date"
              :label="t('fields.paymentDate')"
              type="date"
              @update:model-value="form.values.dateOverride = true"
            />
            <ProblemAlert :error="accounts.error.value" />
            <SelectField
              v-if="cashOptions.length"
              v-model="form.values.cashAccountId"
              data-field="cash_account_id"
              :label="t('fields.moneyAccount')"
              :options="cashOptions"
            />
            <NoMoneyAccount v-else :business-id="business.id!" :manages="canManage(business.role)" />
          </div>

          <LineFields
            v-model:lines="form.values.lines"
            :regime="form.regime"
            :tax-case="taxCaseUnder(form.regime, form.values.taxCase)"
            :amounts="form.amounts.nets"
            :stale="form.amounts.stale"
            :error-of="form.errorOf"
            :wanted="form.wanted"
            @edited="form.live.edit"
            @removed="form.clearErrors"
          />
          <DraftTotals :form="form" :tax-case="taxCaseUnder(form.regime, form.values.taxCase)" />
        </template>

        <div>
          <DraftSection
            :title="cancellation ? t('draft.textsOnly') : t('draft.texts')"
            :paths="['introduction', 'notes', 'discount']"
            :error-of="form.errorOf"
            :wanted="form.wanted"
          >
            <TextField
              v-model="form.values.introduction"
              data-field="introduction"
              multiline
              :label="t('fields.introduction')"
              :hint="cancellation ? undefined : t('draft.introductionHint')"
              :maxlength="1000"
              :error="form.errorOf('introduction')"
            />
            <TextField
              v-model="form.values.notes"
              data-field="notes"
              multiline
              :label="t('fields.closingText')"
              :hint="cancellation ? undefined : t('draft.closingHint')"
              :maxlength="1000"
              :error="form.errorOf('notes')"
            />
            <DiscountFields
              v-if="!cancellation"
              v-model:kind="form.values.discountKind"
              v-model:value="form.values.discount"
              path="discount"
              :label="t('discount.document')"
              :error="form.errorOf('discount')"
            />
          </DraftSection>

          <DraftSection
            v-model:open="more"
            :title="t('draft.more')"
            :paths="[
              'language',
              'due_date',
              'payment_terms',
              'customer_reference',
              'buyer_reference',
              'tax_case',
              'tax_exemption_reason',
            ]"
            :error-of="form.errorOf"
            :wanted="form.wanted"
          >
            <template v-if="!cancellation">
              <TextField
                v-if="!paid && !correction"
                v-model="form.values.dueDate"
                data-field="due_date"
                type="date"
                :label="t('fields.dueDate')"
                :error="form.errorOf('due_date')"
                @update:model-value="changeDate"
              />
              <TextField
                v-model="form.values.paymentTerms"
                data-field="payment_terms"
                multiline
                :label="t('fields.paymentTerms')"
                :hint="t('invoices.paymentTermsHint')"
                :maxlength="1000"
                :error="form.errorOf('payment_terms')"
                @update:model-value="form.values.textOverride = true"
              />
              <div
                v-if="
                  form.values.paymentTermId &&
                  terms.data.value?.items.some((item) => item.id === form.values.paymentTermId)
                "
              >
                <UiButton
                  type="button"
                  variant="outline"
                  class="h-auto min-h-9 whitespace-normal max-md:min-h-11"
                  @click="selectTerm(form.values.paymentTermId)"
                  >{{ t('terms.reset') }}</UiButton
                >
              </div>
              <TaxCaseFields
                v-model:tax-case="form.values.taxCase"
                v-model:reason="form.values.taxExemptionReason"
                :regime="form.regime"
                :error-of="form.errorOf"
              />
            </template>
            <SelectField
              v-model="form.values.language"
              data-field="language"
              :label="t('fields.invoiceLanguage')"
              :options="languageOptions"
            />
            <TextField
              v-model="form.values.customerReference"
              data-field="customer_reference"
              :label="t('fields.customerReference')"
              :maxlength="200"
              :error="form.errorOf('customer_reference')"
            />
            <TextField
              v-model="form.values.buyerReference"
              data-field="buyer_reference"
              :label="t('fields.buyerReference')"
              :hint="t('invoices.buyerReferenceHint')"
              :maxlength="200"
              :error="form.errorOf('buyer_reference')"
            />
            <DraftMore :form="form" @remove="deleting = true" />
          </DraftSection>
        </div>
      </fieldset>
    </DraftActions>
  </form>
</template>
