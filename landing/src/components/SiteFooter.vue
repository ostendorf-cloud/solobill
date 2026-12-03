<script setup lang="ts">
import { GovueFooter } from '@ostendorf-cloud/govue'

import { LEGAL } from '../site'

// The footer of every page: the imprint, the privacy page and the data
// processing agreement, all linked by govue from the LEGAL list.
</script>

<template>
  <GovueFooter :legal="LEGAL" />
</template>
