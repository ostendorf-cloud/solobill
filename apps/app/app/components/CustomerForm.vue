<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { languages as apiLanguages, type Customer, type Language } from '@solobill/api-client'

// Creates or changes a customer. A failed save keeps the input.
const props = defineProps<{ businessId: string; customer?: Customer; language?: Language }>()
const { t } = useI18n()
const localePath = useLocalePath()
const notify = useNotify()
const { languages } = useAppearance()
const { saveCustomer } = useMutations()
const { busy, failure, run } = useAction()

const terms = useTermsQuery(props.businessId)
const termOptions = computed(() => [
  { value: 'default', label: t('terms.fallback') },
  ...(terms.data.value?.items ?? []).map((term) => ({ value: term.id!, label: term.name })),
])
const initial = () => customerValues(props.customer, props.language)
const values = ref(initial())
const baseline = ref(JSON.stringify(values.value))
const dirty = computed(() => JSON.stringify(values.value) !== baseline.value)
const { open: leaving, leave } = useUnsavedGuard(dirty)
const errors = ref<Record<string, string>>({})
const form = useTemplateRef<HTMLFormElement>('form')

const languageOptions = computed(() =>
  apiLanguages.map((code) => ({
    value: code,
    label: languages.value.find((item) => item.code === code)?.name ?? code,
  })),
)

async function submit() {
  errors.value = {}
  if (!values.value.name.trim()) errors.value.name = messageKey('form.required')
  if (!isCountryCode(values.value.country_code)) errors.value.country_code = messageKey('form.countryCode')
  if (Object.keys(errors.value).length > 0) {
    await nextTick()
    form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
    return
  }
  let id = ''
  const done = await run(async () => {
    const saved = await saveCustomer(
      props.businessId,
      props.customer?.id ?? null,
      toCustomerInput(values.value),
    )
    id = saved.id
    values.value = customerValues(saved)
    baseline.value = JSON.stringify(values.value)
  })
  if (!done) return
  notify.success(t('customers.saved'))
  if (!props.customer) await navigateTo(localePath(`/businesses/${props.businessId}/customers/${id}`))
}
</script>

<template>
  <form ref="form" novalidate class="flex flex-col gap-4" @submit.prevent="submit">
    <fieldset
      class="grid min-w-0 items-start gap-4 lg:grid-cols-2 2xl:grid-cols-3"
      :disabled="busy"
      :inert="busy"
    >
      <TextField
        v-model="values.name"
        :label="t('fields.name')"
        :error="errors.name"
        :maxlength="200"
        required
      />
      <TextField v-model="values.name_line2" :label="t('fields.nameLine2')" :maxlength="200" />
      <TextField v-model="values.street" :label="t('fields.street')" :maxlength="200" />
      <div class="grid gap-4 sm:grid-cols-[10rem_1fr]">
        <TextField v-model="values.postal_code" :label="t('fields.postalCode')" :maxlength="20" />
        <TextField v-model="values.city" :label="t('fields.city')" :maxlength="200" />
      </div>
      <TextField
        v-model="values.country_code"
        :label="t('fields.countryCode')"
        :hint="t('business.countryHint')"
        :error="errors.country_code"
        :maxlength="2"
      />
      <TextField
        v-model="values.email"
        type="email"
        inputmode="email"
        :label="t('fields.email')"
        :maxlength="254"
      />
      <TextField v-model="values.vat_id" :label="t('fields.vatId')" :maxlength="200" />

      <ProblemAlert :error="terms.error.value" />
      <SelectField
        :model-value="values.payment_term_id || 'default'"
        :label="t('terms.choice')"
        :options="termOptions"
        @update:model-value="values.payment_term_id = $event === 'default' ? '' : $event"
      />
      <TextField
        v-model="values.buyer_reference"
        :label="t('fields.buyerReference')"
        :hint="t('customers.buyerReferenceHint')"
        :maxlength="200"
      />
      <SelectField
        v-model="values.language"
        :label="t('fields.invoiceLanguage')"
        :hint="t('customers.languageHint')"
        :options="languageOptions"
      />
    </fieldset>
    <ProblemAlert :error="failure" />
    <div>
      <UiButton type="submit" class="max-md:h-11" :disabled="busy">
        {{ customer ? t('customers.save') : t('customers.create') }}
      </UiButton>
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
