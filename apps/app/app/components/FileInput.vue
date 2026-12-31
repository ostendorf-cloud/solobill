<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The native file input. The input of the UI library binds a value, which a file input refuses.
const emit = defineEmits<{ choose: [file: File] }>()

function change(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (file) emit('choose', file)
}
</script>

<template>
  <input
    type="file"
    class="min-h-11 w-full max-w-[720px] min-w-0 rounded-md border border-input bg-transparent px-3 py-2 text-sm file:mr-3 file:border-0 file:bg-transparent file:font-medium file:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive md:min-h-9"
    @change="change"
  />
</template>
