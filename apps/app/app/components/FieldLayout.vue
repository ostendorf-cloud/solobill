<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
defineProps<{
  id: string
  label: string
  /** Keeps the label for screen readers only, where the place of the field says what it is. */
  labelHidden?: boolean
  hint?: string
  error?: string
}>()
const row = inject('settingsRows', false)
const { t } = useI18n()
</script>
<template>
  <UiField :data-invalid="!!error" :class="{ 'max-w-[720px]': !row }">
    <CustomSettingsRow v-if="row">
      <UiFieldLabel :for="id">{{ label }}</UiFieldLabel>
      <UiFieldDescription v-if="hint" :id="`${id}-hint`">{{ hint }}</UiFieldDescription>
      <template #control
        ><div class="flex w-72 max-w-full justify-end"><slot /></div
      ></template>
    </CustomSettingsRow>
    <template v-else>
      <UiFieldLabel :for="id" :class="{ 'sr-only': labelHidden }">{{ label }}</UiFieldLabel>
      <slot />
      <UiFieldDescription v-if="hint" :id="`${id}-hint`">{{ hint }}</UiFieldDescription>
    </template>
    <UiFieldError v-if="error" :id="`${id}-error`" :errors="[t(error)]" />
  </UiField>
</template>
