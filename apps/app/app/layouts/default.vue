<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Language } from '@solobill/api-client'

const { t } = useI18n()

useFocusMainHeading()

const route = useRoute()
const businessId = computed(() => ('businessId' in route.params ? String(route.params.businessId) : ''))

// A notification subscription of this device that is somebody else's is removed, and the own one
// follows the language.
const { $api } = useNuxtApp()
const { locale } = useI18n()
const session = useSessionStore()
const base = useRuntimeConfig().app.baseURL
watch(
  [() => session.me?.id, locale],
  ([user, language]) => {
    if (user) void reconcileSubscription($api, base, user, language as Language)
  },
  { immediate: true },
)
</script>

<template>
  <UiSidebarProvider>
    <SkipLink />
    <AppSidebar />
    <UiSidebarInset id="main" tabindex="-1" class="min-w-0 outline-none">
      <header class="flex h-14 items-center gap-2 border-b px-4 md:hidden">
        <CustomSidebarTrigger :label="t('nav.toggle')" class="size-11" />
        <span class="font-semibold">{{ t('app.name') }}</span>
      </header>
      <div class="w-full max-w-5xl flex-1 p-4 md:p-8">
        <BankConsentBanner v-if="businessId" :key="businessId" :business-id="businessId" />
        <slot />
      </div>
    </UiSidebarInset>
    <!-- At the top, so that a message never covers the buttons below a form. -->
    <UiToaster position="top-center" />
  </UiSidebarProvider>
</template>
