<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { languages as apiLanguages } from '@solobill/api-client'

// The fields of a business, for the form that creates one and for its settings.
const props = defineProps<{ values: BusinessValues; errors: Record<string, string> }>()
const { t } = useI18n()
const { languages } = useAppearance()

const rows = inject('settingsRows', false)
const values = toRef(props, 'values')
const languageOptions = computed(() =>
  apiLanguages.map((code) => ({
    value: code,
    label: languages.value.find((item) => item.code === code)?.name ?? code,
  })),
)
</script>

<template>
  <fieldset class="flex min-w-0 flex-col gap-4">
    <legend class="mb-3 font-semibold">{{ t('business.section.address') }}</legend>
    <TextField
      v-model="values.legal_name"
      :label="t('fields.legalName')"
      :error="errors.legal_name"
      :maxlength="80"
      required
    />
    <TextField v-model="values.street" :label="t('fields.street')" :maxlength="80" />
    <TextField v-model="values.line2" :label="t('fields.line2')" :maxlength="80" />
    <div class="grid min-w-0 grid-cols-1 gap-4" :class="{ 'sm:grid-cols-[10rem_1fr]': !rows }">
      <TextField v-model="values.postal_code" :label="t('fields.postalCode')" :maxlength="20" />
      <TextField v-model="values.city" :label="t('fields.city')" :maxlength="80" />
    </div>
    <TextField
      v-model="values.country_code"
      :label="t('fields.countryCode')"
      :hint="t('business.countryHint')"
      :error="errors.country_code"
      :maxlength="2"
    />
  </fieldset>
  <fieldset class="flex min-w-0 flex-col gap-4">
    <legend class="mb-3 font-semibold">{{ t('business.section.tax') }}</legend>
    <TextField
      v-model="values.tax_number"
      :label="t('fields.taxNumber')"
      :hint="t('business.taxHint')"
      :maxlength="80"
    />
    <TextField v-model="values.vat_id" :label="t('fields.vatId')" :maxlength="80" />
    <TextField
      v-model="values.kleinunternehmer_id"
      :label="t('fields.kleinunternehmerId')"
      :hint="t('business.kleinunternehmerHint')"
      :maxlength="80"
    />
  </fieldset>
  <fieldset class="flex min-w-0 flex-col gap-4">
    <legend class="mb-3 font-semibold">{{ t('business.section.payment') }}</legend>
    <TextField v-model="values.bank_name" :label="t('fields.bankName')" :maxlength="80" />
    <TextField v-model="values.iban" :label="t('fields.iban')" :maxlength="80" />
    <TextField v-model="values.bic" :label="t('fields.bic')" :maxlength="80" />
  </fieldset>
  <fieldset class="flex min-w-0 flex-col gap-4">
    <legend class="mb-3 font-semibold">{{ t('business.section.contact') }}</legend>
    <TextField v-model="values.owner" :label="t('fields.owner')" :maxlength="80" />
    <TextField
      v-model="values.contact_name"
      :label="t('fields.contactName')"
      :hint="t('business.contactNameHint')"
      :maxlength="80"
    />
    <TextField
      v-model="values.email"
      type="email"
      inputmode="email"
      :label="t('fields.email')"
      :maxlength="80"
    />
    <TextField v-model="values.phone" type="tel" inputmode="tel" :label="t('fields.phone')" :maxlength="80" />
    <TextField v-model="values.website" inputmode="url" :label="t('fields.website')" :maxlength="80" />
  </fieldset>
  <fieldset class="flex min-w-0 flex-col gap-4">
    <legend class="mb-3 font-semibold">{{ t('business.section.invoices') }}</legend>
    <TextField
      v-model="values.invoice_number_format"
      :label="t('fields.numberFormat')"
      :hint="t('business.numberFormatHint', { year: '{year}', sequence: '{seq:4}' })"
      :error="errors.invoice_number_format"
      :maxlength="40"
    />
    <TextField
      v-model="values.quote_number_format"
      :label="t('fields.quoteNumberFormat')"
      :hint="t('business.quoteNumberFormatHint')"
      :error="errors.quote_number_format"
      :maxlength="40"
    />
    <SelectField
      v-model="values.default_language"
      :label="t('fields.defaultLanguage')"
      :hint="t('business.languageHint')"
      :options="languageOptions"
    />
    <TextField
      v-model="values.footer_text"
      multiline
      :label="t('fields.footerText')"
      :hint="t('business.footerHint')"
      :maxlength="300"
    />
  </fieldset>
</template>
