<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { TaxCase, VatRegime } from '@solobill/api-client'

// The totals under the lines of a draft: those printed in the preview, which the API computed.
const props = defineProps<{ form: DraftControls & { regime: VatRegime | null }; taxCase: TaxCase }>()
const { t } = useI18n()
const totals = computed(() => props.form.amounts.totals)
// Marked inside the list: a line that comes and goes would move the field below it while a person types.
const outdated = computed(() => props.form.amounts.stale && props.form.live.status !== 'updating')
</script>

<template>
  <section class="flex flex-col gap-2 border-t pt-4" :aria-label="t('totals.title')">
    <TotalsList
      v-if="totals && form.regime"
      plain
      :totals="totals"
      :regime="form.regime"
      :tax-case="taxCase"
      :stale="form.amounts.stale"
      :outdated="outdated"
    />
    <p v-else class="text-sm text-muted-foreground">{{ t('draft.totalsLater') }}</p>
  </section>
</template>
