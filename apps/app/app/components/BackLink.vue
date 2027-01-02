<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'

// The way from a page to the list it belongs to, above its title.
defineProps<{ to: string; label: string }>()
</script>

<template>
  <NuxtLink
    :to="to"
    class="inline-flex min-h-11 items-center gap-1 self-start whitespace-nowrap text-sm text-muted-foreground underline-offset-4 hover:underline md:min-h-6"
  >
    <ArrowLeft class="size-4" aria-hidden="true" />
    {{ label }}
  </NuxtLink>
</template>
