<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// Picks a bank of a country, adds the connection and starts the consent.
const props = defineProps<{ businessId: string }>()
const { t } = useI18n()
const { addBankConnection } = useMutations()
const { busy, failure, run } = useAction()
const consent = useConsent(props.businessId)
const id = useId()

const input = ref('DE')
const inputError = ref<string>()
// The country whose banks are shown. It is empty until the person asks for them.
const country = ref('')
const banks = useBanksQuery(props.businessId, country)
const list = computed(() => banks.data.value ?? [])
const status = useViewState(banks, () => list.value.length)

const bank = ref('')
const bankError = ref<string>()
const kind = ref('business')
const chosen = computed(() => list.value.find((item) => item.name === bank.value))
const options = computed(() => [
  { value: '', label: t('bankConnection.add.choose') },
  ...list.value.map((item) => ({ value: item.name, label: item.name })),
])
const kinds = computed(() =>
  ['business', 'personal'].map((value) => ({ value, label: t(`bankConnection.add.kind.${value}`) })),
)
watch(list, () => {
  if (!chosen.value) bank.value = ''
})

function show() {
  const value = parseCountry(input.value)
  inputError.value = value ? undefined : messageKey('bankConnection.add.countryInvalid')
  if (!value) return
  if (value === country.value) void banks.refetch()
  country.value = value
}

async function connect() {
  bankError.value = chosen.value ? undefined : messageKey('form.required')
  const found = chosen.value
  if (!found) return
  // The kind is asked only when the bank has both.
  const only = found.psu_types.length === 1 ? found.psu_types[0]! : (kind.value as 'business' | 'personal')
  await run(async () => {
    const connection = await addBankConnection(props.businessId, {
      bank_name: found.name,
      country: found.country,
      psu_type: only,
    })
    await consent.start(connection.id)
  })
}
</script>

<template>
  <section class="flex max-w-2xl flex-col gap-4" :aria-labelledby="`${id}-title`">
    <h2 :id="`${id}-title`" class="font-semibold">{{ t('bankConnection.add.title') }}</h2>
    <p class="text-sm text-muted-foreground">{{ t('bankConnection.add.text') }}</p>
    <form novalidate class="flex flex-col items-start gap-3" @submit.prevent="show">
      <TextField
        v-model="input"
        class="max-w-xs"
        :label="t('bankConnection.add.country')"
        :hint="t('bankConnection.add.countryHint')"
        :error="inputError"
        :maxlength="2"
      />
      <UiButton type="submit" variant="outline" class="max-md:h-11">
        {{ t('bankConnection.add.show') }}
      </UiButton>
    </form>
    <SectionState
      v-if="country"
      :status="status"
      :error="banks.error.value"
      :empty-title="t('bankConnection.add.none')"
      :empty-text="t('bankConnection.add.noneText')"
      @retry="banks.refetch()"
    >
      <form novalidate class="flex flex-col items-start gap-3" @submit.prevent="connect">
        <SelectField
          v-model="bank"
          :label="t('bankConnection.add.bank')"
          :options="options"
          :error="bankError"
        />
        <SelectField
          v-if="chosen && chosen.psu_types.length > 1"
          v-model="kind"
          :label="t('bankConnection.add.kind.label')"
          :options="kinds"
        />
        <ProblemAlert :error="failure ?? consent.failure.value" />
        <UiButton type="submit" class="max-md:h-11" :disabled="busy || consent.busy.value">
          {{ t('bankConnection.add.connect') }}
        </UiButton>
      </form>
    </SectionState>
  </section>
</template>
