<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { settingsQueue } from '../utils/settings-save'
import type { Business } from '@solobill/api-client'

const props = defineProps<{ business: Business }>()
const { t } = useI18n()
provide('settingsRows', true)
const notify = useNotify()
const { updateBusiness } = useMutations()
const { enqueue, pending } = settingsQueue()
const { busy, failure, run } = useAction()
const { languages } = useAppearance()

const manages = computed(() => canManage(props.business.role))
const values = ref(businessValues(props.business))
const baseline = ref(JSON.stringify(values.value))
const hasChanges = computed(() => JSON.stringify(values.value) !== baseline.value)
const changed = defineModel<boolean>('dirty')
const termsDirty = ref(false)
watchEffect(() => {
  changed.value = hasChanges.value || pending.value > 0 || termsDirty.value
})
onUnmounted(() => {
  changed.value = false
})
const errors = ref<Record<string, string>>({})
const form = useTemplateRef<HTMLFormElement>('form')

async function submit() {
  errors.value = {}
  if (!values.value.legal_name.trim()) errors.value.legal_name = messageKey('form.required')
  if (!isCountryCode(values.value.country_code)) errors.value.country_code = messageKey('form.countryCode')
  if (Object.keys(errors.value).length > 0) {
    await nextTick()
    form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
    return
  }
  const draft = { ...values.value }
  await enqueue(async () => {
    const done = await run(async () => {
      const saved = await updateBusiness(props.business.id!, toBusinessInput(draft))
      const next = businessValues(saved)
      baseline.value = JSON.stringify(next)
      if (JSON.stringify(values.value) === JSON.stringify(draft)) values.value = next
    })
    if (JSON.stringify(values.value) !== JSON.stringify(draft) && hasChanges.value) return
    if (done) return notify.success(t('business.saved'))
    await nextTick()
    form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
  })
}
// A field the API refused is marked like one the form refused.
const shown = computed(() => ({ ...fieldErrors(failure.value), ...errors.value }))

const facts = computed(() => [
  ...businessFields.map((name) => ({ label: t(labels[name]), value: props.business[name] ?? '' })),
  {
    label: t('fields.defaultLanguage'),
    value: languages.value.find((item) => item.code === props.business.default_language)?.name ?? '',
  },
])
const labels: Record<(typeof businessFields)[number], string> = {
  legal_name: messageKey('fields.legalName'),
  street: messageKey('fields.street'),
  line2: messageKey('fields.line2'),
  postal_code: messageKey('fields.postalCode'),
  city: messageKey('fields.city'),
  country_code: messageKey('fields.countryCode'),
  tax_number: messageKey('fields.taxNumber'),
  vat_id: messageKey('fields.vatId'),
  kleinunternehmer_id: messageKey('fields.kleinunternehmerId'),
  bank_name: messageKey('fields.bankName'),
  iban: messageKey('fields.iban'),
  bic: messageKey('fields.bic'),
  email: messageKey('fields.email'),
  phone: messageKey('fields.phone'),
  website: messageKey('fields.website'),
  owner: messageKey('fields.owner'),
  contact_name: messageKey('fields.contactName'),
  footer_text: messageKey('fields.footerText'),
  invoice_number_format: messageKey('fields.numberFormat'),
  quote_number_format: messageKey('fields.quoteNumberFormat'),
}
</script>

<template>
  <SettingsLogo :business="business" class="mb-6" />
  <CustomSettingsCard :title="t('settings.tabs.business')">
    <form
      v-if="manages"
      ref="form"
      novalidate
      class="flex flex-col gap-6"
      @submit.prevent="submit"
      @change="submit"
    >
      <BusinessFields :values="values" :errors="shown" />
      <ProblemAlert :error="failure" />
      <div v-if="failure">
        <UiButton type="submit" class="max-md:h-11" :disabled="busy">{{ t('states.retry') }}</UiButton>
      </div>
    </form>
    <FactList v-else :items="facts" />
  </CustomSettingsCard>
  <SettingsTerms v-if="manages" v-model:dirty="termsDirty" :business-id="business.id!" class="mt-6" />
</template>
