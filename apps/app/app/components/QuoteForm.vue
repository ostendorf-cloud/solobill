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
const amounts = computed(() => (form.dirty ? [] : (form.saved?.lines.map((line) => line.net_cents) ?? [])))
</script>

<template>
  <form ref="formElement" novalidate class="flex flex-col gap-6" @submit.prevent="form.save">
    <CustomPageFrame kind="split">
      <div class="grid gap-6">
        <RegimeNotice :business-id="business.id!" :regime="form.regime" :changed="form.regimeChanged" />

        <fieldset class="flex min-w-0 flex-col gap-6" :disabled="form.busy" :inert="form.busy">
          <div class="grid gap-4 sm:grid-cols-2 2xl:grid-cols-3">
            <SelectField
              v-model="form.values.customerId"
              :label="t('fields.customer')"
              :options="customerOptions"
              :error="form.errorOf('customer_id')"
            />
            <SelectField
              v-model="form.values.language"
              :label="t('quotes.language')"
              :options="languageOptions"
            />
            <TextField
              v-model="form.values.validUntil"
              type="date"
              :label="t('fields.validUntil')"
              :error="form.errorOf('valid_until')"
            />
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
          </div>

          <TaxCaseFields
            v-model:tax-case="form.values.taxCase"
            v-model:reason="form.values.taxExemptionReason"
            :regime="form.regime"
            :error-of="form.errorOf"
          />

          <LineFields
            v-model:lines="form.values.lines"
            quote
            :regime="form.regime"
            :tax-case="taxCaseUnder(form.regime, form.values.taxCase)"
            :amounts="amounts"
            :error-of="form.errorOf"
            @removed="form.clearErrors"
          />
          <div>
            <DiscountFields
              v-model:reason="form.values.discountReason"
              v-model:kind="form.values.discountKind"
              v-model:value="form.values.discount"
              :reason-label="t('discount.documentReason')"
              :reason-error="form.errorOf('discount.reason')"
              :label="t('discount.document')"
              :error="form.errorOf('discount')"
            />
          </div>
          <div>
            <TextField
              v-model="form.values.notes"
              multiline
              :label="t('fields.notes')"
              :hint="t('quotes.notesHint')"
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
            draft="quotes"
            :business-id="business.id!"
            :form="form"
            :customer-id="form.values.customerId"
            :totals="form.saved?.totals"
            :totals-regime="form.saved?.vat_regime"
            :tax-case="form.saved?.tax_case"
            :issue-label="t('quotes.issue.action')"
            :issue-title="t('quotes.issue.title')"
            :issue-text="t('quotes.issue.text')"
            @reload="emit('reload')"
          />
        </div>
      </template>
    </CustomPageFrame>
  </form>
</template>
