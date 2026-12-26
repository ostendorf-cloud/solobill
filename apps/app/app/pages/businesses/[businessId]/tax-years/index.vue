<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The navigation leads to the year that is over: it is the one to file.
const localePath = useLocalePath()
const businessId = useBusinessId().value
const last = Number(todayInBerlin().slice(0, 4)) - 1
await navigateTo(localePath(`/businesses/${businessId}/tax-years/${last}`), { replace: true })
</script>

<template>
  <div />
</template>
