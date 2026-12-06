<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
// AvvPage is the data processing agreement (AVV, Art. 28 GDPR, issue #165) in
// govue's agreement page shell, at govue's own path /<code>/agreement. The
// text is src/legal/avv.de.ts and avv.en.ts, the draft the owner and a lawyer
// review. Its blocks (tables, notes under a clause) are more than the shell's
// plain clauses carry, so they sit in the default slot and the shell's own
// lists stay empty.
import { GovueAgreementPage, useLanguage } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import { avvDe } from '../legal/avv.de'
import { avvEn } from '../legal/avv.en'
import { fillOperator, operator } from '../operator'
import LegalBody from './LegalBody.vue'
import SiteFooter from './SiteFooter.vue'

const { locale } = useLanguage()
const text = computed(() =>
  locale.value === 'de'
    ? fillOperator(avvDe, operator.value, 'de')
    : fillOperator(avvEn, operator.value, 'en'),
)
</script>

<template>
  <GovueAgreementPage :sections="[]" :title="text.title">
    <LegalBody :text="text" test-id="dpa" />
  </GovueAgreementPage>
  <SiteFooter />
</template>
