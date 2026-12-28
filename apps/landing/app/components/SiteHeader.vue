<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t, locale, locales, setLocale } = useI18n()
const localePath = useLocalePath()
const links = useSiteLinks()

const languages = computed(() =>
  locales.value.map((item) => ({ code: item.code, name: item.name ?? item.code })),
)
const language = computed({
  get: () => locale.value as string,
  set: (code: string) => {
    void setLocale(code as typeof locale.value)
  },
})
const languageName = computed(
  () => languages.value.find((item) => item.code === locale.value)?.name ?? locale.value,
)
</script>

<template>
  <CustomSiteHeader
    v-model="language"
    :home-to="localePath('/')"
    :home-label="t('nav.home')"
    :nav-label="t('nav.label')"
    :docs-url="links.docs ?? ''"
    :docs-label="t('nav.docs')"
    :locales="languages"
    :language-label="t('preferences.languageCurrent', { name: languageName })"
    :theme-label="t('preferences.theme')"
    :light-label="t('theme.light')"
    :dark-label="t('theme.dark')"
    :system-label="t('theme.system')"
  >
    <template #logo>
      <span class="flex items-center gap-2">
        <BrandMark />
        {{ t('app.name') }}
      </span>
    </template>
    <template #controls>
      <UiButton v-if="links.repository" as-child variant="ghost" size="icon">
        <a :href="links.repository" :aria-label="t('nav.repository')" :title="t('nav.repository')">
          <GithubMark />
        </a>
      </UiButton>
    </template>
  </CustomSiteHeader>
</template>
