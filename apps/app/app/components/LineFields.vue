<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Plus, Trash2 } from '@lucide/vue'
import { units, type TaxCase, type VatRegime } from '@solobill/api-client'

// The lines in the form of a draft.
const props = defineProps<{
  quote?: boolean
  regime: VatRegime | null
  /** A line outside the domestic case has no VAT rate. */
  taxCase: TaxCase
  /** The net amounts the API computed, empty while the form has unsaved changes. */
  amounts: number[]
  errorOf: (path: string) => string | undefined
}>()
const emit = defineEmits<{ removed: [] }>()

const { t } = useI18n()
const { money, rate } = useFormat()

const lines = defineModel<LineValues[]>('lines', { required: true })
const linesError = computed(() => props.errorOf('lines'))
const unitOptions = computed(() => units.map((value) => ({ value, label: t(`unit.${value}`) })))
const rateOptions = computed(() =>
  standardRates.map((value) => ({ value: String(value), label: rate(value) })),
)

function add() {
  lines.value = [...lines.value, emptyLine()]
}
function remove(index: number) {
  lines.value = lines.value.toSpliced(index, 1)
  emit('removed')
}
</script>

<template>
  <section class="flex flex-col gap-3">
    <h2 class="font-semibold">{{ t('fields.lines') }}</h2>
    <p v-if="linesError" class="text-sm text-destructive">{{ t(linesError) }}</p>
    <fieldset
      v-for="(line, index) in lines"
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
          v-if="regime === 'standard' && taxCase === 'domestic'"
          v-model="line.rate"
          :label="t('fields.vatRate')"
          :options="rateOptions"
        />
      </div>
      <DiscountFields
        v-model:reason="line.discountReason"
        :reason-label="quote ? t('discount.lineReason') : undefined"
        :reason-error="errorOf(`lines[${index}].discount.reason`)"
        v-model:kind="line.discountKind"
        v-model:value="line.discount"
        :label="t('discount.line')"
        :error="errorOf(`lines[${index}].discount`)"
      />
      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="text-sm tabular-nums">
          <template v-if="amounts[index] !== undefined">
            {{ t('invoices.lineNet', { amount: money(amounts[index]!) }) }}
          </template>
        </p>
        <UiButton type="button" variant="ghost" class="max-md:h-11" @click="remove(index)">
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
        :disabled="lines.length >= 200"
        @click="add"
      >
        <Plus aria-hidden="true" />
        {{ t('invoices.addLine') }}
      </UiButton>
    </div>
  </section>
</template>
