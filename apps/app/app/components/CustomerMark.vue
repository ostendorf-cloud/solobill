<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The tile of a customer: two letters, in the color the customer has on every page.
defineProps<{ customerId: string; name: string }>()
</script>

<template>
  <CustomMark :color-key="customerId" :initials="initials(name)" class="size-9! text-[0.8125rem]" />
</template>
