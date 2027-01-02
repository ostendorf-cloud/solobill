<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { ReceivedEInvoice } from '@solobill/api-client'

// What a person must know about a received e-invoice before they book it, also when the invoice is
// inside a PDF and the page shows the PDF.
const props = defineProps<{ received: ReceivedEInvoice }>()
const { t } = useI18n()
const unchecked = computed(
  () => !!props.received.invoice && !props.received.violated_rules.length && !props.received.rules_checked,
)
</script>

<template>
  <div
    v-if="
      received.state === 'unreadable' ||
      received.no_proposal_reason ||
      received.violated_rules.length ||
      unchecked
    "
    class="flex flex-col gap-2 rounded-lg border p-3 text-sm break-words"
  >
    <p v-if="received.state === 'unreadable'">{{ t('received.unreadable') }}</p>
    <p v-if="received.no_proposal_reason">{{ t(`received.reason.${received.no_proposal_reason}`) }}</p>
    <p v-if="received.violated_rules.length" class="text-destructive">
      {{ t('received.violated', { rules: received.violated_rules.join(', ') }) }}
    </p>
    <p v-if="unchecked" class="text-muted-foreground">{{ t('received.unchecked') }}</p>
  </div>
</template>
