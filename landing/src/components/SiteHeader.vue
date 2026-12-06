<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
import {
  GovueHeader,
  GovueLanguageSwitch,
  GovueNav,
  GovueThemeSwitch,
  localizedPath,
  useLanguage,
  type LocaleCode,
  type NavItem,
} from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import { siteConfig } from '../siteConfig'
import { texts } from '../texts'

// The header of every page: the brand, the navigation with the way into the
// app, the theme switch and the language switch. Each language is a real link
// to the same page in that language, so it works without script and a
// crawler follows it. The narrow setup below 1024px keeps the row one row on
// a phone: the cycle theme button and only the link to the other language.
const props = defineProps<{
  /** The route path of the page without a language prefix, such as /imprint. */
  path: string
  /**
   * Carry the query of the page into the language links. The pages of a mail
   * link need it, because the token is in the query.
   */
  keepQuery?: boolean
}>()

const { locale } = useLanguage()

const items = computed<NavItem[]>(() => {
  const t = texts[locale.value as LocaleCode].nav
  return [
    {
      href: localizedPath('/', locale.value as LocaleCode),
      label: t.home,
      current: props.path === '/',
    },
    // The login URL is the runtime configuration, see siteConfig.ts.
    { href: siteConfig.loginUrl, label: t.login, variant: 'cta' },
  ]
})

function linkFor(code: string): string {
  const link = localizedPath(props.path, code as LocaleCode)
  // The prerender has no window and no query, so the markup holds the plain
  // link and the client adds the query when it mounts.
  return props.keepQuery && typeof window !== 'undefined' ? link + window.location.search : link
}
</script>

<template>
  <GovueHeader nav-placement="end">
    <template #brand>
      <a :href="localizedPath('/', locale as LocaleCode)" class="text-text">
        {{ texts[locale as LocaleCode].brand }}
      </a>
    </template>
    <GovueNav :items="items" />
    <template #theme>
      <span class="contents lg:hidden"><GovueThemeSwitch cycle /></span>
      <span class="hidden lg:contents"><GovueThemeSwitch compact /></span>
    </template>
    <template #actions>
      <span class="contents lg:hidden">
        <GovueLanguageSwitch :link-for="linkFor" others-only />
      </span>
      <span class="hidden lg:contents"><GovueLanguageSwitch :link-for="linkFor" /></span>
    </template>
  </GovueHeader>
</template>
