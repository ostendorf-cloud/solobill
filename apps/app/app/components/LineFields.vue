<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Ellipsis, Plus, Trash2 } from '@lucide/vue'
import { units, type TaxCase, type VatRegime } from '@solobill/api-client'

// The lines in the form of a draft, each a card. VAT rate, discount and removal are behind a click.
const props = defineProps<{
  quote?: boolean
  regime: VatRegime | null
  /** A line outside the domestic case has no VAT rate. */
  taxCase: TaxCase
  /** The net amounts the API computed last, by the key of the line. */
  amounts: Map<number, number>
  /** Whether the form has changed since. */
  stale: boolean
  errorOf: (path: string) => string | undefined
  wanted: string
}>()
const emit = defineEmits<{ removed: []; edited: [key: number] }>()

const { t } = useI18n()
const { money, rate } = useFormat()

const lines = defineModel<LineValues[]>('lines', { required: true })
const linesError = computed(() => props.errorOf('lines'))
const unitOptions = computed(() => units.map((value) => ({ value, label: t(`draft.unit.${value}`) })))
const rateOptions = computed(() =>
  standardRates.map((value) => ({ value: String(value), label: rate(value) })),
)

const open = ref(new Set<number>())
function toggle(key: number, value: boolean) {
  if (value) open.value.add(key)
  else open.value.delete(key)
}
// The hidden fields of a line show themselves when one of them is wrong or asked for.
const needed = computed(() =>
  lines.value.flatMap((line, index) =>
    ['discount', 'discount.reason', 'vat_rate_permyriad'].some((name) => {
      const path = `lines[${index}].${name}`
      return path === props.wanted || !!props.errorOf(path)
    })
      ? [line.key]
      : [],
  ),
)
watch(needed, (keys) => keys.forEach((key) => open.value.add(key)))

function add() {
  lines.value = [...lines.value, emptyLine()]
}
function remove(index: number) {
  lines.value = lines.value.toSpliced(index, 1)
  emit('removed')
}
</script>

<template>
  <section class="flex flex-col gap-2.5 border-t pt-4">
    <h2 class="font-semibold">{{ t('fields.lines') }}</h2>
    <p v-if="linesError" class="text-sm text-destructive">{{ t(linesError) }}</p>
    <UiCollapsible
      v-for="(line, index) in lines"
      :key="line.key"
      :open="open.has(line.key)"
      as-child
      @update:open="toggle(line.key, $event)"
    >
      <fieldset
        class="@container flex min-w-0 flex-col gap-2 rounded-lg border bg-card p-3"
        @input="emit('edited', line.key)"
        @change="emit('edited', line.key)"
      >
        <legend class="sr-only">{{ t('invoices.line', { number: index + 1 }) }}</legend>
        <div class="flex items-start gap-2">
          <TextField
            v-model="line.description"
            class="min-w-0 flex-1"
            :data-field="`lines[${index}].description`"
            multiline
            one-row
            label-hidden
            :label="t('fields.description')"
            :placeholder="t('fields.description')"
            :maxlength="1000"
            :error="errorOf(`lines[${index}].description`)"
          />
          <UiCollapsibleTrigger as-child>
            <UiButton
              type="button"
              variant="ghost"
              size="icon"
              class="max-md:size-11"
              :aria-label="t('draft.lineMore', { number: index + 1 })"
            >
              <Ellipsis aria-hidden="true" />
            </UiButton>
          </UiCollapsibleTrigger>
        </div>
        <div
          class="grid grid-cols-[4rem_6.5rem_minmax(0,1fr)] items-start gap-2 @md:grid-cols-[4.5rem_7rem_minmax(0,1fr)_6.25rem]"
        >
          <TextField
            v-model="line.quantity"
            :data-field="`lines[${index}].quantity_thousandths`"
            inputmode="decimal"
            label-hidden
            :label="t('fields.quantity')"
            :error="errorOf(`lines[${index}].quantity_thousandths`)"
          />
          <SelectField v-model="line.unit" label-hidden :label="t('fields.unit')" :options="unitOptions" />
          <TextField
            v-model="line.price"
            :data-field="`lines[${index}].unit_price_cents`"
            inputmode="decimal"
            suffix="€"
            :placeholder="t('draft.price')"
            label-hidden
            :label="t('fields.unitPrice')"
            :error="errorOf(`lines[${index}].unit_price_cents`)"
          />
          <p
            class="text-right text-sm font-semibold tabular-nums @max-md:col-span-3 @md:leading-9"
            :class="{ 'text-muted-foreground': stale }"
          >
            <template v-if="amounts.has(line.key)">
              <span class="sr-only">{{ t('draft.lineNet') }}</span>
              {{ money(amounts.get(line.key)!) }}
            </template>
          </p>
        </div>
        <UiCollapsibleContent>
          <div class="flex flex-col gap-3.5 border-t pt-3">
            <SelectField
              v-if="regime === 'standard' && taxCase === 'domestic'"
              v-model="line.rate"
              :data-field="`lines[${index}].vat_rate_permyriad`"
              :label="t('fields.vatRate')"
              :options="rateOptions"
            />
            <DiscountFields
              v-model:reason="line.discountReason"
              v-model:kind="line.discountKind"
              v-model:value="line.discount"
              :path="`lines[${index}].discount`"
              :reason-label="quote ? t('discount.lineReason') : undefined"
              :reason-error="errorOf(`lines[${index}].discount.reason`)"
              :label="t('discount.line')"
              :error="errorOf(`lines[${index}].discount`)"
            />
            <div>
              <UiButton type="button" variant="ghost" class="max-md:h-11" @click="remove(index)">
                <Trash2 aria-hidden="true" />
                {{ t('invoices.removeLine') }} <span class="sr-only">{{ index + 1 }}</span>
              </UiButton>
            </div>
          </div>
        </UiCollapsibleContent>
      </fieldset>
    </UiCollapsible>
    <div data-field="lines">
      <UiButton
        type="button"
        variant="outline"
        class="max-md:h-11"
        :disabled="lines.length >= 200"
        :aria-label="t('invoices.addLine')"
        @click="add"
      >
        <Plus aria-hidden="true" />
        {{ t('draft.line') }}
      </UiButton>
    </div>
  </section>
</template>
