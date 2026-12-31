<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Language } from '@solobill/api-client'

const { t } = useI18n()

useFocusMainHeading()

// The sidebar menu hides the background from screen readers. Keep keyboard
// focus out of the same regions until the menu releases them.
const shell = useTemplateRef<HTMLElement>('shell')
onMounted(() => {
  const observer = new MutationObserver((records) => {
    for (const { target } of records) {
      if (target instanceof HTMLElement) target.inert = target.hasAttribute('data-aria-hidden')
    }
  })
  observer.observe(shell.value!, { attributes: true, attributeFilter: ['data-aria-hidden'], subtree: true })
  onBeforeUnmount(() => observer.disconnect())
})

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
  <div ref="shell">
    <UiSidebarProvider>
      <SkipLink />
      <AppSidebar />
      <UiSidebarInset id="main" tabindex="-1" class="min-w-0 outline-none">
        <header class="flex h-14 items-center gap-2 border-b px-4 md:hidden">
          <CustomSidebarTrigger :label="t('nav.toggle')" class="size-11" />
          <span class="font-semibold">{{ t('app.name') }}</span>
        </header>
        <div class="w-full flex-1 p-4 md:p-8">
          <BankConsentBanner v-if="businessId" :key="businessId" :business-id="businessId" />
          <CustomPageFrame :kind="/\/settings\/?$/.test(route.path) ? 'settings' : 'full'"
            ><slot
          /></CustomPageFrame>
        </div>
      </UiSidebarInset>
      <!-- At the top, so that a message never covers the buttons below a form. -->
      <UiToaster position="top-center" />
    </UiSidebarProvider>
  </div>
</template>
