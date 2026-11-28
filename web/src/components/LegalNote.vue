<script setup lang="ts">
// One visible note of a legal draft, for the owner or a lawyer: a choice only
// the owner can make, a lawyer question, or a statement the code does not
// prove. The label is the same in both languages on purpose, so a search for
// "OWNER DECISION:" finds every open point in the German and English text.
import { useI18n } from 'vue-i18n'

import type { LegalNote } from '../legal/document'

defineProps<{ note: LegalNote }>()

const { t } = useI18n()
</script>

<template>
  <p
    :data-kind="note.kind"
    data-testid="legal-note"
    class="rounded-md border border-border bg-warning-subtle px-3 py-2 text-warning-text"
  >
    <strong>{{
      t(note.kind === 'decision' ? 'legalDocs.noteDecision' : 'legalDocs.noteUnverified')
    }}</strong>
    {{ note.text }}
  </p>
</template>
