<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A business opens on its invoices.
definePageMeta({
  middleware: (to) => navigateTo(`${to.path.replace(/\/$/, '')}/invoices`, { replace: true }),
})
</script>

<template>
  <div />
</template>
