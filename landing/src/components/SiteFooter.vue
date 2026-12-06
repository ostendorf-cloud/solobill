<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
import { GovueFooter } from '@ostendorf-cloud/govue'

import { LEGAL } from '../site'

// The footer of every page: the imprint, the privacy page and the data
// processing agreement, all linked by govue from the LEGAL list.
</script>

<template>
  <GovueFooter :legal="LEGAL" />
</template>
