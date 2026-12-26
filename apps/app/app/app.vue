<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { locale, t } = useI18n()

// The base path comes from the runtime config: the image builds with a placeholder and runs under a path.
const base = useRuntimeConfig().app.baseURL

useHead({
  htmlAttrs: { lang: locale },
  titleTemplate: (title) => (title ? `${title} - ${t('app.name')}` : t('app.name')),
  link: [
    { rel: 'icon', type: 'image/svg+xml', href: `${base}favicon.svg` },
    { rel: 'manifest', href: `${base}manifest.json` },
    { rel: 'apple-touch-icon', href: `${base}icons/apple-touch-icon.png` },
  ],
})
</script>

<template>
  <UiTooltipProvider>
    <NuxtRouteAnnouncer />
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
  </UiTooltipProvider>
</template>
