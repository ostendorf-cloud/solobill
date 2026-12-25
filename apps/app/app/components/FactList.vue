<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// Names and values for a view without write controls. An empty value shows a dash.
defineProps<{ items: { label: string; value: string }[] }>()
</script>

<template>
  <dl class="grid gap-x-6 gap-y-3 sm:grid-cols-[14rem_1fr]">
    <template v-for="item in items" :key="item.label">
      <dt class="text-sm text-muted-foreground">{{ item.label }}</dt>
      <dd class="min-w-0 text-sm break-words whitespace-pre-line">{{ item.value || '–' }}</dd>
    </template>
  </dl>
</template>
