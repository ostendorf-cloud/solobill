<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { TaxCase, VatRegime } from '@solobill/api-client'

// How a document is taxed, in the form of a draft. An exempt one also says why.
const props = defineProps<{
  regime: VatRegime | null
  errorOf: (path: string) => string | undefined
}>()
const { t } = useI18n()

const taxCase = defineModel<TaxCase>('taxCase', { required: true })
const reason = defineModel<string>('reason', { required: true })
const shown = computed({
  get: () => taxCaseUnder(props.regime, taxCase.value),
  set: (value: TaxCase) => (taxCase.value = value),
})
const options = computed(() =>
  taxCasesFor(props.regime).map((value) => ({ value, label: t(`taxCase.${value}.label`) })),
)
</script>

<template>
  <div class="flex flex-col gap-4">
    <SelectField
      v-model="shown"
      data-field="tax_case"
      :label="t('fields.taxCase')"
      :hint="t(`taxCase.${shown}.hint`)"
      :options="options"
      :error="errorOf('tax_case')"
    />
    <TextField
      v-if="shown === 'exempt'"
      v-model="reason"
      data-field="tax_exemption_reason"
      multiline
      :label="t('fields.taxExemptionReason')"
      :hint="t('taxCase.reasonHint')"
      :maxlength="500"
      :error="errorOf('tax_exemption_reason')"
    />
  </div>
</template>
