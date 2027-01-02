<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Business, Customer, Quote } from '@solobill/api-client'

// The form of a new or saved draft of a quote.
const props = defineProps<{ business: Business; customers: Customer[]; quote?: Quote }>()
const emit = defineEmits<{ reload: [] }>()

const { t } = useI18n()
const { createQuote, updateQuote, deleteQuote, issueQuote } = useMutations()

const form = useDraftForm({
  business: () => props.business,
  draft: () => props.quote,
  path: 'quotes',
  kind: 'quote',
  empty: () => emptyQuote(props.business.default_language ?? 'de-DE'),
  toValues: quoteValues,
  toInput: toQuoteInput,
  create: createQuote,
  update: updateQuote,
  issue: issueQuote,
  remove: deleteQuote,
  texts: () => ({
    saved: t('quotes.saved'),
    issued: t('quotes.issue.done'),
    deleted: t('quotes.delete.done'),
    draftFileName: t('quotes.draftFileName'),
  }),
})
const { customerOptions, languageOptions } = useDocumentOptions({
  customers: () => props.customers,
  values: () => form.values,
  saved: () => form.saved,
})
const deleting = ref(false)
</script>

<template>
  <form id="draft-form" ref="formElement" class="editor-fields" novalidate @submit.prevent="form.save">
    <DraftActions
      v-model:leaving="form.leaving"
      v-model:deleting="deleting"
      draft="quotes"
      :business-id="business.id!"
      :form="form"
      :customer-id="form.values.customerId"
      :issue-label="t('quotes.issue.action')"
      :issue-title="t('quotes.issue.title')"
      :issue-text="t('quotes.issue.text')"
      @reload="emit('reload')"
    >
      <RegimeNotice :business-id="business.id!" :regime="form.regime" :changed="form.regimeChanged" />
      <fieldset class="flex min-w-0 flex-col gap-3.5" :disabled="form.busy" :inert="form.busy">
        <SelectField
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
        <LineFields
          v-model:lines="form.values.lines"
          quote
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

        <div>
          <DraftSection
            :title="t('draft.texts')"
            :paths="['introduction', 'notes', 'discount', 'discount.reason']"
            :error-of="form.errorOf"
            :wanted="form.wanted"
          >
            <TextField
              v-model="form.values.introduction"
              data-field="introduction"
              multiline
              :label="t('fields.introduction')"
              :hint="t('draft.introductionHint')"
              :maxlength="1000"
              :error="form.errorOf('introduction')"
            />
            <TextField
              v-model="form.values.notes"
              data-field="notes"
              multiline
              :label="t('fields.closingText')"
              :hint="t('draft.closingHint')"
              :maxlength="1000"
              :error="form.errorOf('notes')"
            />
            <DiscountFields
              v-model:reason="form.values.discountReason"
              v-model:kind="form.values.discountKind"
              v-model:value="form.values.discount"
              path="discount"
              :reason-label="t('discount.documentReason')"
              :reason-error="form.errorOf('discount.reason')"
              :label="t('discount.document')"
              :error="form.errorOf('discount')"
            />
          </DraftSection>

          <DraftSection
            :title="t('draft.more')"
            :paths="['valid_until', 'language', 'customer_reference', 'tax_case', 'tax_exemption_reason']"
            :error-of="form.errorOf"
            :wanted="form.wanted"
          >
            <TextField
              v-model="form.values.validUntil"
              data-field="valid_until"
              type="date"
              :label="t('fields.validUntil')"
              :error="form.errorOf('valid_until')"
            />
            <TaxCaseFields
              v-model:tax-case="form.values.taxCase"
              v-model:reason="form.values.taxExemptionReason"
              :regime="form.regime"
              :error-of="form.errorOf"
            />
            <SelectField
              v-model="form.values.language"
              data-field="language"
              :label="t('quotes.language')"
              :options="languageOptions"
            />
            <TextField
              v-model="form.values.customerReference"
              data-field="customer_reference"
              :label="t('fields.customerReference')"
              :maxlength="200"
              :error="form.errorOf('customer_reference')"
            />
            <DraftMore :form="form" @remove="deleting = true" />
          </DraftSection>
        </div>
      </fieldset>
    </DraftActions>
  </form>
</template>
