<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A line that names a related document and links to it.
defineProps<{ to: string; text: string }>()
</script>

<template>
  <p class="text-sm">
    <NuxtLink :to="to" class="inline-flex min-h-11 items-center underline underline-offset-4 md:min-h-6">
      {{ text }}
    </NuxtLink>
  </p>
</template>
