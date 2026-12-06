<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
// LegalDocument renders one LegalText (src/legal) inside govue's legal page
// shell, then the footer. The content is LegalBody. The agreement has its own
// shell, GovueAgreementPage, see AvvPage.vue.
import { GovueLegalPage } from '@ostendorf-cloud/govue'
import type { LegalPage } from '@ostendorf-cloud/govue'

import type { LegalText } from '../legal/document'
import LegalBody from './LegalBody.vue'
import SiteFooter from './SiteFooter.vue'

defineProps<{
  text: LegalText
  /** The govue page the shell is built for. */
  page: LegalPage
  testId: string
}>()
</script>

<template>
  <GovueLegalPage :page="page" :title="text.title">
    <LegalBody :text="text" :test-id="testId" />
  </GovueLegalPage>
  <SiteFooter />
</template>
