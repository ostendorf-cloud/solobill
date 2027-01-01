<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleUser, LogOut, Plus } from '@lucide/vue'
import { vatRegimes, type Language, type VatRegime } from '@solobill/api-client'

// The choice of a business, and the form that creates one for a person who may do so.
definePageMeta({ layout: 'blank' })

const { t, locale } = useI18n()
const localePath = useLocalePath()
const notify = useNotify()
const session = useSessionStore()
useHead({ title: () => t('businesses.title') })

const query = useBusinessesQuery()
const items = computed(() => query.data.value ?? [])
const status = useViewState(query, () => items.value.length)
const canCreate = computed(() => session.me?.can_create_businesses === true)

const creating = ref(false)
const values = ref(businessValues())
const regime = ref('')
const validFrom = ref('')
const errors = ref<Record<string, string>>({})
const { busy, failure, run } = useAction()
const { createBusiness } = useMutations()
const form = useTemplateRef<HTMLFormElement>('form')

const regimeOptions = computed(() => [
  { value: '', label: t('vat.choose') },
  ...vatRegimes.map((value) => ({ value, label: t(`vatRegime.${value}`) })),
])

async function open() {
  values.value = businessValues(undefined, locale.value as Language)
  regime.value = ''
  validFrom.value = firstOfYear()
  errors.value = {}
  failure.value = null
  creating.value = true
  await nextTick()
  form.value?.querySelector('input')?.focus()
}

// The menu at the name of a business leads here with the wish to create one.
const route = useRoute()
watch(
  [canCreate, () => query.status.value],
  ([allowed, state]) => {
    if (allowed && state !== 'pending' && 'create' in route.query && !creating.value) void open()
  },
  { immediate: true },
)

async function submit() {
  errors.value = {}
  if (!values.value.legal_name.trim()) errors.value.legal_name = messageKey('form.required')
  if (!isCountryCode(values.value.country_code)) errors.value.country_code = messageKey('form.countryCode')
  if (!regime.value) errors.value.regime = messageKey('form.required')
  if (!validFrom.value) errors.value.valid_from = messageKey('form.required')
  if (Object.keys(errors.value).length > 0) {
    await nextTick()
    form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
    return
  }
  let id = ''
  const done = await run(async () => {
    const created = await createBusiness({
      ...toBusinessInput(values.value),
      vat_regime_period: { regime: regime.value as VatRegime, valid_from: validFrom.value },
    })
    id = created.id
  })
  if (done) {
    notify.success(t('businesses.created'))
    await navigateTo(localePath(`/businesses/${id}`))
    return
  }
  await nextTick()
  form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
}
// A field the API refused is marked like one the form refused.
const shown = computed(() => ({ ...fieldErrors(failure.value), ...errors.value }))

async function signOut() {
  try {
    await session.signOut()
    await navigateTo(localePath('/sign-in'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <div class="flex flex-col gap-8">
    <ViewFrame
      :title="t('businesses.title')"
      :status="status"
      :error="query.error.value"
      :empty-title="t('businesses.empty.title')"
      :empty-text="
        canCreate
          ? t('businesses.empty.create')
          : t('businesses.empty.invite', { email: session.me?.email ?? '' })
      "
      @retry="query.refetch()"
    >
      <template v-if="canCreate && status === 'content' && !creating" #actions>
        <UiButton class="max-md:h-11" @click="open">
          <Plus aria-hidden="true" />
          {{ t('businesses.create') }}
        </UiButton>
      </template>
      <template v-if="canCreate && !creating" #empty-action>
        <UiButton class="max-md:h-11" @click="open">{{ t('businesses.create') }}</UiButton>
      </template>

      <ul class="divide-y rounded-lg border bg-card">
        <li v-for="business in items" :key="business.id">
          <NuxtLink
            :to="localePath(`/businesses/${business.id}`)"
            class="flex flex-wrap items-center justify-between gap-3 p-4 hover:bg-accent"
          >
            <span class="min-w-0 font-semibold break-words">{{ business.legal_name }}</span>
            <UiBadge variant="secondary">{{ t(`role.${business.role}`) }}</UiBadge>
          </NuxtLink>
        </li>
      </ul>
    </ViewFrame>

    <form v-if="creating" ref="form" novalidate class="flex flex-col gap-6" @submit.prevent="submit">
      <h2 class="text-lg font-semibold">{{ t('businesses.create') }}</h2>
      <BusinessFields :values="values" :errors="shown" />
      <fieldset class="flex flex-col gap-4">
        <legend class="mb-3 font-semibold">{{ t('vat.regime') }}</legend>
        <SelectField
          v-model="regime"
          :label="t('vat.regime')"
          :hint="t('vat.regimeHint')"
          :options="regimeOptions"
          :error="errors.regime"
        />
        <TextField
          v-model="validFrom"
          type="date"
          :label="t('vat.validFrom')"
          :hint="t('vat.validFromHint')"
          :error="errors.valid_from"
          required
        />
      </fieldset>
      <ProblemAlert :error="failure" />
      <div class="flex flex-wrap gap-3">
        <UiButton type="submit" class="max-md:h-11" :disabled="busy">{{ t('businesses.create') }}</UiButton>
        <UiButton type="button" variant="outline" class="max-md:h-11" @click="creating = false">{{
          t('dialog.cancel')
        }}</UiButton>
      </div>
    </form>

    <div class="flex flex-wrap items-center justify-between gap-3 border-t pt-4">
      <LegalLinks />
      <div class="flex flex-wrap gap-2">
        <UiButton as-child variant="ghost" class="max-md:h-11">
          <NuxtLink :to="localePath('/account')">
            <CircleUser aria-hidden="true" />
            {{ t('userMenu.account') }}
          </NuxtLink>
        </UiButton>
        <UiButton variant="ghost" class="max-md:h-11" @click="signOut">
          <LogOut aria-hidden="true" />
          {{ t('userMenu.signOut') }}
        </UiButton>
      </div>
    </div>
  </div>
</template>
