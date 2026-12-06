<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
// ImprintPage is the imprint of the service in govue's legal page shell. Every
// fact of it is the operator the deployment supplies, see operator.ts and
// src/legal/imprint.ts. The repository holds none.
import { useLanguage } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import { imprintText } from '../legal/imprint'
import { operator } from '../operator'
import LegalDocument from './LegalDocument.vue'

const { locale } = useLanguage()
const text = computed(() => imprintText(operator.value, locale.value === 'de' ? 'de' : 'en'))
</script>

<template>
  <LegalDocument :text="text" page="imprint" test-id="imprint" />
</template>
