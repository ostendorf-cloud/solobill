<script setup lang="ts">
// AvvPage is the data processing agreement (AVV, Art. 28 GDPR, issue #165) in
// govue's legal page shell. govue has no page type for it, so the shell is
// the privacy one with the agreement's own title. The text is
// src/legal/avv.de.ts and avv.en.ts, the draft the owner and a lawyer review.
import { localeFromPath, localizedPath, useLanguage } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import { avvDe } from '../legal/avv.de'
import { avvEn } from '../legal/avv.en'
import { DPA_PATH } from '../site'
import LegalDocument from './LegalDocument.vue'

const { locale } = useLanguage()
const text = computed(() => (locale.value === 'de' ? avvDe : avvEn))

// The language switch of the shell goes to the privacy page of the other
// language. The agreement keeps its own page, so only the language is taken
// from that path.
function navigate(path: string): void {
  const code = localeFromPath(path)
  if (code !== undefined) {
    window.location.assign(localizedPath(DPA_PATH, code))
  }
}
</script>

<template>
  <LegalDocument :text="text" page="privacy" :navigate="navigate" test-id="dpa" />
</template>
