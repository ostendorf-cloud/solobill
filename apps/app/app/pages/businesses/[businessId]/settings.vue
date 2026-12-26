<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const route = useRoute()
const businessId = useBusinessId().value
useHead({ title: () => t('nav.settings') })

const business = useBusinessQuery(businessId)
const { status, error, retry } = useCombinedState(business)

const tabs = [
  { id: 'business', labelKey: 'settings.tabs.business' },
  { id: 'vat', labelKey: 'settings.tabs.vat' },
  { id: 'numbers', labelKey: 'settings.tabs.numbers' },
  { id: 'accounts', labelKey: 'settings.tabs.accounts' },
  { id: 'members', labelKey: 'settings.tabs.members' },
  { id: 'export', labelKey: 'settings.tabs.export' },
  { id: 'appearance', labelKey: 'settings.tabs.appearance' },
] as const
const tab = computed(() => tabs.find((item) => item.id === route.query.tab)?.id ?? 'business')
</script>

<template>
  <ViewFrame :title="t('nav.settings')" :status="status" :error="error" @retry="retry">
    <nav :aria-label="t('settings.sections')">
      <ul class="flex flex-wrap gap-1 border-b pb-2">
        <li v-for="item in tabs" :key="item.id">
          <UiButton as-child :variant="tab === item.id ? 'secondary' : 'ghost'" class="max-md:h-11">
            <NuxtLink :to="{ query: { tab: item.id } }" :aria-current="tab === item.id ? 'page' : undefined">
              {{ t(item.labelKey) }}
            </NuxtLink>
          </UiButton>
        </li>
      </ul>
    </nav>
    <template v-if="business.data.value">
      <SettingsBusiness v-if="tab === 'business'" :business="business.data.value" />
      <SettingsVat v-else-if="tab === 'vat'" :business="business.data.value" />
      <SettingsNumbers v-else-if="tab === 'numbers'" :business="business.data.value" />
      <SettingsMoneyAccounts v-else-if="tab === 'accounts'" :business="business.data.value" />
      <SettingsMembers v-else-if="tab === 'members'" :business="business.data.value" />
      <SettingsExport v-else-if="tab === 'export'" :business="business.data.value" />
      <SettingsAppearance v-else />
    </template>
  </ViewFrame>
</template>
