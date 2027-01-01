<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// Up to four figures side by side, in pairs where the page is narrow. The one of the library has
// neither lines between the figures nor a tone for a fault.
defineProps<{
  figures: { label: string; value: string; detail: string; bad?: boolean }[]
}>()
</script>

<template>
  <dl class="grid grid-cols-2 gap-px overflow-hidden rounded-xl border bg-border @3xl/page-frame:grid-cols-4">
    <div v-for="figure in figures" :key="figure.label" class="min-w-0 bg-card px-5 py-4 wrap-anywhere">
      <dt class="text-sm text-muted-foreground">{{ figure.label }}</dt>
      <dd
        class="mt-1 text-lg font-semibold tabular-nums sm:text-[1.375rem]"
        :class="{ 'text-destructive': figure.bad }"
      >
        {{ figure.value }}
      </dd>
      <dd class="mt-0.5 text-[0.8125rem] text-muted-foreground">{{ figure.detail }}</dd>
    </div>
  </dl>
</template>
