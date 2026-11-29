<script setup lang="ts">
import { GovueFooter, localizedPath, useLanguage } from '@ostendorf-cloud/govue'
import type { LocaleCode } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import { DPA_PATH, LEGAL } from '../site'
import { texts } from '../texts'

// The footer of every page: the imprint and the privacy page, which govue
// links, and the data processing agreement, which govue has no page type for.
const { locale } = useLanguage()
const links = computed(() => [
  {
    href: localizedPath(DPA_PATH, locale.value as LocaleCode),
    label: texts[locale.value as LocaleCode].dpaLink,
  },
])
</script>

<template>
  <GovueFooter :legal="LEGAL" :links="links" />
</template>
