<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Download, Trash2 } from '@lucide/vue'

// What can be done with a saved draft besides writing it.
defineProps<{ form: DraftControls }>()
const emit = defineEmits<{ remove: [] }>()
const { t } = useI18n()
</script>

<template>
  <div v-if="form.saved" class="flex flex-wrap gap-3">
    <UiButton
      type="button"
      variant="outline"
      class="max-md:h-11"
      :disabled="form.busy"
      @click="form.download"
    >
      <Download aria-hidden="true" />
      {{ t('draft.download') }}
    </UiButton>
    <UiButton type="button" variant="ghost" class="max-md:h-11" :disabled="form.busy" @click="emit('remove')">
      <Trash2 aria-hidden="true" />
      {{ t('invoices.delete.action') }}
    </UiButton>
  </div>
</template>
