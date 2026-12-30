<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  assetGroups,
  type AssetGroup,
  type AssetPurchase,
  type DepreciationMethod,
} from '@solobill/api-client'

// A new entry of the register: from the line of a purchase, or an asset that was bought before the
// books with what is left of it. The fields follow the method.
const props = defineProps<{ businessId: string; purchase?: AssetPurchase }>()
const { t, locale } = useI18n()
const notify = useNotify()
const localePath = useLocalePath()
const { money } = useFormat()
const { createAsset } = useMutations()
const { busy, failure, run } = useAction()

const older = !props.purchase
const rated = (props.purchase?.vat_rate_permyriad ?? 0) > 0
const thisYear = Number(todayInBerlin().slice(0, 4))

const name = ref(props.purchase?.description ?? '')
const group = ref<string>('other_movable')
const acquired = ref(props.purchase?.payment_date ?? '')
const method = ref<string>('linear')
const life = ref('')
const gross = ref(props.purchase ? moneyInput(props.purchase.remaining_cents, locale.value) : '')
const vat = ref('')
const openingYear = ref(String(thisYear))
const openingValue = ref('')
const errors = ref<Record<string, string>>({})
const form = useTemplateRef<HTMLFormElement>('form')

const amount = computed(() => parseDecimal(gross.value, locale.value, 2))
const enteredVat = computed(() => (vat.value ? parseDecimal(vat.value, locale.value, 2) : 0))
// The limits of the law are compared without VAT.
const net = computed(() => {
  if (!amount.value) return null
  const line = props.purchase
  return netOf({
    gross: amount.value,
    ratePermyriad: line?.vat_rate_permyriad ?? 0,
    ...(line ? { remaining: { cents: line.remaining_cents, vatCents: line.remaining_vat_cents } } : {}),
    enteredVat: enteredVat.value ?? 0,
  })
})
const methods = computed(() =>
  methodsFor({ group: group.value as AssetGroup, day: acquired.value, net: net.value, older }),
)
watchEffect(() => {
  if (!methods.value.includes(method.value as DepreciationMethod)) method.value = methods.value[0]!
})

const groupOptions = computed(() => assetGroups.map((value) => ({ value, label: t(`assetGroup.${value}`) })))
const methodOptions = computed(() =>
  methods.value.map((value) => ({ value, label: t(`depreciationMethod.${value}`) })),
)

const saved = ref(false)
// Taken after the method has settled on one that the fields allow.
const fields = () => [
  name.value,
  group.value,
  method.value,
  acquired.value,
  gross.value,
  life.value,
  vat.value,
  openingYear.value,
  openingValue.value,
]
const initial = fields()
const dirty = computed(() => !saved.value && fields().some((value, i) => value !== initial[i]))
const { open: leaving, leave } = useUnsavedGuard(dirty)

const months = () => (/^\d{1,3}$/.test(life.value) ? Number(life.value) : 0)

function check() {
  const found: Record<string, string> = {}
  if (!name.value.trim()) found.name = messageKey('form.required')
  if (!acquired.value) found.acquired = messageKey('form.required')
  if (needsLife(method.value) && (months() < 1 || months() > 600)) found.life = messageKey('assets.lifeOff')
  if (!amount.value) found.gross = messageKey('form.amount')
  if (enteredVat.value === null || (amount.value && enteredVat.value >= amount.value))
    found.vat = messageKey('assets.vatOff')
  if (older) {
    if (!/^\d{4}$/.test(openingYear.value)) found.openingYear = messageKey('form.year')
    if (parseDecimal(openingValue.value, locale.value, 2) === null)
      found.openingValue = messageKey('assets.valueOff')
  }
  errors.value = found
  return Object.keys(found).length === 0
}

async function submit() {
  if (!check()) {
    await nextTick()
    form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
    return
  }
  const purchase = props.purchase
  const done = await run(() =>
    createAsset(props.businessId, {
      name: name.value.trim(),
      asset_group: group.value as AssetGroup,
      method: method.value as DepreciationMethod,
      acquired_on: acquired.value,
      ...(needsLife(method.value) ? { useful_life_months: months() } : {}),
      ...(purchase
        ? {
            purchase: {
              booking_id: purchase.booking_id,
              position: purchase.position,
              gross_cents: amount.value!,
              ...(!rated && vat.value ? { vat_cents: enteredVat.value! } : {}),
            },
          }
        : {
            opening: {
              cost_cents: amount.value!,
              opening_year: Number(openingYear.value),
              opening_value_cents: parseDecimal(openingValue.value, locale.value, 2)!,
            },
          }),
    }),
  )
  if (!done) return
  saved.value = true
  notify.success(t('assets.saved'))
  await navigateTo(localePath(`/businesses/${props.businessId}/assets`))
}
</script>

<template>
  <form ref="form" novalidate class="flex flex-col gap-6" @submit.prevent="submit">
    <p v-if="purchase" class="text-sm">
      {{ t('assets.fromPurchase', { amount: money(purchase.remaining_cents) }) }}
    </p>
    <div class="grid items-start gap-4 md:grid-cols-2 2xl:grid-cols-3">
      <TextField v-model="name" :label="t('fields.name')" :error="errors.name" :maxlength="200" required />
      <SelectField
        v-model="group"
        :label="t('fields.assetGroup')"
        :hint="t('assets.groupHint')"
        :options="groupOptions"
      />
      <TextField
        v-model="acquired"
        type="date"
        :label="t('fields.acquiredOn')"
        :hint="t('assets.acquiredHint')"
        :error="errors.acquired"
        required
      />
      <TextField
        v-model="gross"
        inputmode="decimal"
        :label="older ? t('fields.cost') : t('fields.amount')"
        :hint="older ? t('assets.costHint') : t('assets.amountHint')"
        :error="errors.gross"
        required
      />
      <TextField
        v-if="purchase && !rated"
        v-model="vat"
        inputmode="decimal"
        :label="t('fields.tax')"
        :hint="t('assets.vatHint')"
        :error="errors.vat"
      />
      <SelectField
        v-model="method"
        :label="t('fields.method')"
        :hint="t(`depreciationMethodHint.${method}`)"
        :options="methodOptions"
      />
      <p v-if="method === 'pool' || method === 'low_value'" class="text-sm">{{ t('assets.poolHint') }}</p>
      <div v-if="needsLife(method)" class="flex flex-col gap-2">
        <TextField
          v-model="life"
          inputmode="numeric"
          :label="t('fields.usefulLife')"
          :hint="t('assets.lifeHint')"
          :error="errors.life"
          required
        />
        <a
          href="https://www.bundesfinanzministerium.de/Web/DE/Themen/Steuern/Steuerverwaltungu-Steuerrecht/Betriebspruefung/AfA_Tabellen/afa_tabellen.html"
          target="_blank"
          rel="noopener noreferrer"
          class="inline-flex min-h-11 items-center self-start text-sm underline underline-offset-4 md:min-h-6"
        >
          {{ t('assets.tables') }}
        </a>
      </div>
      <template v-if="older">
        <TextField
          v-model="openingYear"
          inputmode="numeric"
          :label="t('fields.openingYear')"
          :hint="t('assets.openingYearHint')"
          :error="errors.openingYear"
          required
        />
        <TextField
          v-model="openingValue"
          inputmode="decimal"
          :label="t('fields.openingValue')"
          :hint="t('assets.openingValueHint')"
          :error="errors.openingValue"
          required
        />
      </template>
    </div>
    <ProblemAlert :error="failure" />
    <div>
      <UiButton type="submit" class="max-md:h-11" :disabled="busy">{{ t('assets.register') }}</UiButton>
    </div>
    <ConfirmDialog
      v-model:open="leaving"
      :title="t('unsaved.title')"
      :description="t('unsaved.text')"
      :confirm-label="t('unsaved.leave')"
      @confirm="leave"
    />
  </form>
</template>
