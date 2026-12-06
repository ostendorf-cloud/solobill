<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
// One visible note of a legal draft, for the owner or a lawyer: a choice only
// the owner can make, a lawyer question, or a statement the code does not
// prove. The label is the same in both languages on purpose, so a search for
// "OWNER DECISION:" finds every open point in the German and English text.
import { useLanguage } from '@ostendorf-cloud/govue'
import type { LocaleCode } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import type { LegalNote } from '../legal/document'
import { texts } from '../texts'

defineProps<{ note: LegalNote }>()

const { locale } = useLanguage()
const t = computed(() => texts[locale.value as LocaleCode].legalDocument)
</script>

<template>
  <p
    :data-kind="note.kind"
    data-testid="legal-note"
    class="rounded-md border border-border bg-warning-subtle px-3 py-2 text-warning-text"
  >
    <strong>{{ note.kind === 'decision' ? t.noteDecision : t.noteUnverified }}</strong>
    {{ note.text }}
  </p>
</template>
