<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronRight } from '@lucide/vue'

// A closed part of the form of a draft. It opens by itself when one of its fields is wrong or asked for.
const props = defineProps<{
  title: string
  /** The JSON paths of its fields. */
  paths: string[]
  errorOf: (path: string) => string | undefined
  wanted: string
}>()
const open = defineModel<boolean>('open', { default: false })

watch(
  () => props.paths.some((path) => path === props.wanted || !!props.errorOf(path)),
  (needed) => {
    if (needed) open.value = true
  },
)
</script>

<template>
  <UiCollapsible v-model:open="open" class="border-t pt-2">
    <UiCollapsibleTrigger as-child>
      <UiButton
        type="button"
        variant="ghost"
        class="-ml-2 h-auto min-h-9 max-w-full justify-start px-2 text-left font-semibold whitespace-normal text-muted-foreground has-[>svg]:px-2 max-md:min-h-11 [&[data-state=open]>svg]:rotate-90"
      >
        <ChevronRight aria-hidden="true" />
        {{ title }}
      </UiButton>
    </UiCollapsibleTrigger>
    <UiCollapsibleContent>
      <div class="grid gap-3.5 pt-2 pb-3"><slot /></div>
    </UiCollapsibleContent>
  </UiCollapsible>
</template>
