<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Invoice } from '@solobill/api-client'

// An invoice without write controls: an issued one, or any one for a person who only reads.
const props = defineProps<{ invoice: Invoice }>()
const { t } = useI18n()
const { day } = useFormat()
const { languages } = useAppearance()

const date = (value?: string) => (value ? day(value) : '')
const facts = computed(() => {
  const invoice = props.invoice
  return [
    { label: t('invoices.number'), value: invoice.number },
    { label: t('invoices.issueDate'), value: date(invoice.issue_date) },
    { label: t('fields.customer'), value: invoice.customer_name },
    {
      label: t('fields.invoiceLanguage'),
      value: languages.value.find((item) => item.code === invoice.language)?.name ?? '',
    },
    { label: t('vat.regime'), value: t(`vatRegime.${invoice.vat_regime}`) },
    { label: t('fields.taxCase'), value: t(`taxCase.${invoice.tax_case}.label`) },
    ...(invoice.tax_case === 'exempt'
      ? [{ label: t('fields.taxExemptionReason'), value: invoice.tax_exemption_reason }]
      : []),
    ...(invoice.cancellation
      ? []
      : [
          { label: t('fields.serviceFrom'), value: date(invoice.service_date_from) },
          { label: t('fields.serviceTo'), value: date(invoice.service_date_to) },
          invoice.payment_date
            ? { label: t('fields.paymentDate'), value: date(invoice.payment_date) }
            : { label: t('fields.dueDate'), value: date(invoice.due_date) },
        ]),
    { label: t('fields.documentSubject'), value: invoice.subject ?? '' },
    { label: t('fields.customerReference'), value: invoice.customer_reference },
    { label: t('fields.buyerReference'), value: invoice.buyer_reference },
    ...(invoice.cancellation ? [] : [{ label: t('fields.paymentTerms'), value: invoice.payment_terms }]),
    { label: t('fields.introduction'), value: invoice.introduction ?? '' },
    { label: t('fields.closingText'), value: invoice.notes },
  ]
})
</script>

<template>
  <DocumentView
    :facts="facts"
    :lines="invoice.lines"
    :totals="invoice.totals"
    :regime="invoice.vat_regime"
    :tax-case="invoice.tax_case"
  />
</template>
