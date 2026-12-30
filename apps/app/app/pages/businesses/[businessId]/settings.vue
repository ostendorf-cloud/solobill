<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { settingsLabels } from '#ui/settings'
definePageMeta({
  middleware(to) {
    const address = oldSettingsAddress(to)
    if (address) return navigateTo(address, { replace: true })
  },
})
const { t, locale } = useI18n()
const { languages, language } = useAppearance()
const businessId = useBusinessId().value
useHead({ title: () => t('nav.settings') })
const business = useBusinessQuery(businessId)
const { status, error, retry } = useCombinedState(business)
const push = usePushConfigQuery()
const labels = computed(() => settingsLabels[locale.value])
const names = computed(() => ({
  general: labels.value.general,
  data: labels.value.data,
  business: t('settings.tabs.business'),
  vat: t('settings.tabs.vat'),
  numbers: t('settings.tabs.numbers'),
  members: t('settings.tabs.members'),
  accounts: t('settings.tabs.accounts'),
  import: t('settings.tabs.import'),
  handover: t('handover.title'),
  mail: t('mail.title'),
}))
const groups = computed(() =>
  settingsGroups(business.data.value?.role, Boolean(push.data.value?.public_key)).map((group) => ({
    ...group,
    label: names.value[group.id],
  })),
)
const businessDirty = ref(false)
const mailDirty = ref(false)
const { open, leave } = useUnsavedGuard(
  computed(() => businessDirty.value || mailDirty.value),
  { allowSamePath: true },
)

function download() {
  // Let the browser stream the export. It can be too large to hold in memory.
  const link = document.createElement('a')
  link.href = '/v1/businesses/' + businessId + '/export'
  link.download = ''
  link.click()
}
</script>
<template>
  <div>
    <CustomSettingsPage
      :class="{ 'max-w-none!': $route.query.tab === 'handover' }"
      :labels="labels"
      :groups="groups"
      :card-labels="names"
      :loading="status === 'loading'"
      :error="status === 'error' ? t(errorMessageKey(error), errorMessageParams(error)) : undefined"
      @retry="retry"
    >
      <template #appearance
        ><CustomSettingsAppearance v-model:locale="language" :locales="languages" :labels="labels"
      /></template>
      <template #notifications><SettingsPush :labels="labels" /></template>
      <template #business
        ><SettingsBusiness
          v-if="business.data.value"
          v-model:dirty="businessDirty"
          :business="business.data.value"
      /></template>
      <template #vat><SettingsVat v-if="business.data.value" :business="business.data.value" /></template>
      <template #numbers
        ><SettingsNumbers v-if="business.data.value" :business="business.data.value"
      /></template>
      <template #accounts
        ><SettingsMoneyAccounts v-if="business.data.value" :business="business.data.value"
      /></template>
      <template #members
        ><SettingsMembers v-if="business.data.value" :business="business.data.value"
      /></template>
      <template #handover
        ><SettingsHandover
          v-if="business.data.value?.role === 'owner'"
          :key="businessId"
          :business-id="businessId"
      /></template>
      <template #mail><SettingsMail v-model:dirty="mailDirty" /></template>
      <template #import
        ><SettingsImport v-if="business.data.value" :business="business.data.value"
      /></template>
      <template #export
        ><CustomSettingsExport
          :labels="labels"
          :actions="[
            {
              id: 'export',
              label: t('export.download'),
              description: [t('export.text'), t('export.formulas')].join(' '),
            },
          ]"
          @export="download"
      /></template>
    </CustomSettingsPage>
    <ConfirmDialog
      v-model:open="open"
      :title="t('unsaved.title')"
      :description="t('unsaved.text')"
      :confirm-label="t('unsaved.leave')"
      @confirm="leave"
    />
  </div>
</template>
