<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
// PrivacyPage is the privacy notice of the service (issue #165) in govue's
// legal page shell. It covers the landing site and the app, so it lives on the
// landing and the app host redirects to it. govue gives the shell, the path
// and the footer link, never the text: that is src/legal/privacy.de.ts and
// privacy.en.ts, the draft the owner and a lawyer review.
import { useLanguage } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import { privacyDe } from '../legal/privacy.de'
import { privacyEn } from '../legal/privacy.en'
import { fillOperator, operator } from '../operator'
import LegalDocument from './LegalDocument.vue'

const { locale } = useLanguage()
const text = computed(() =>
  locale.value === 'de'
    ? fillOperator(privacyDe, operator.value, 'de')
    : fillOperator(privacyEn, operator.value, 'en'),
)
</script>

<template>
  <LegalDocument :text="text" page="privacy" test-id="privacy" />
</template>
