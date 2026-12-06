<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
// TermsPage is the terms of use of the service (issue 164) in govue's legal
// page shell. They cover the app, and the app host redirects /terms and /agb
// here, see internal/frontendserver. govue gives the shell, the path and the
// footer link, never the text: that is src/legal/terms.de.ts and terms.en.ts,
// the draft the owner and a lawyer review.
import { useLanguage } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import { toLegalText } from '../legal/terms'
import { termsDe } from '../legal/terms.de'
import { termsEn } from '../legal/terms.en'
import { fillOperator, operator } from '../operator'
import LegalDocument from './LegalDocument.vue'

const { locale } = useLanguage()
const text = computed(() =>
  locale.value === 'de'
    ? fillOperator(toLegalText(termsDe), operator.value, 'de')
    : fillOperator(toLegalText(termsEn), operator.value, 'en'),
)
</script>

<template>
  <LegalDocument :text="text" page="terms" test-id="terms" />
</template>
