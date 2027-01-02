<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Quote } from '@solobill/api-client'

// A quote without write controls: an issued one, or any one for a person who only reads.
const props = defineProps<{ quote: Quote }>()
const { t } = useI18n()
const { day } = useFormat()
const { languages } = useAppearance()

const date = (value?: string) => (value ? day(value) : '')
const facts = computed(() => {
  const quote = props.quote
  return [
    { label: t('quotes.number'), value: quote.number },
    { label: t('quotes.issueDate'), value: date(quote.issue_date) },
    { label: t('fields.validUntil'), value: date(quote.valid_until) },
    { label: t('fields.customer'), value: quote.customer_name },
    {
      label: t('quotes.language'),
      value: languages.value.find((item) => item.code === quote.language)?.name ?? '',
    },
    { label: t('vat.regime'), value: t(`vatRegime.${quote.vat_regime}`) },
    { label: t('fields.taxCase'), value: t(`taxCase.${quote.tax_case}.label`) },
    ...(quote.tax_case === 'exempt'
      ? [{ label: t('fields.taxExemptionReason'), value: quote.tax_exemption_reason }]
      : []),
    { label: t('fields.documentSubject'), value: quote.subject ?? '' },
    { label: t('fields.customerReference'), value: quote.customer_reference },
    ...(quote.discount?.reason
      ? [{ label: t('discount.documentReason'), value: quote.discount.reason }]
      : []),
    { label: t('fields.introduction'), value: quote.introduction ?? '' },
    { label: t('fields.closingText'), value: quote.notes },
  ]
})
</script>

<template>
  <DocumentView
    quote
    :facts="facts"
    :lines="quote.lines"
    :totals="quote.totals"
    :regime="quote.vat_regime"
    :tax-case="quote.tax_case"
  />
</template>
