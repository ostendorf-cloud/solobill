<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A labeled input with a hint and the error of its field. The error is a message key.
const props = withDefaults(
  defineProps<{
    label: string
    error?: string
    hint?: string
    type?: string
    inputmode?: 'text' | 'numeric' | 'decimal' | 'email' | 'tel' | 'url'
    maxlength?: number
    required?: boolean
    multiline?: boolean
  }>(),
  {
    error: undefined,
    hint: undefined,
    type: 'text',
    inputmode: 'text',
    maxlength: undefined,
    required: false,
    multiline: false,
  },
)

const model = defineModel<string>({ required: true })
const { t } = useI18n()
const id = useId()
const describedBy = computed(
  () =>
    [props.hint ? `${id}-hint` : '', props.error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined,
)
</script>

<template>
  <UiField :data-invalid="!!error">
    <UiFieldLabel :for="id">{{ label }}</UiFieldLabel>
    <UiTextarea
      v-if="multiline"
      :id="id"
      :model-value="model"
      :maxlength="maxlength"
      :aria-invalid="!!error"
      :aria-describedby="describedBy"
      @update:model-value="model = String($event ?? '')"
    />
    <UiInput
      v-else
      :id="id"
      :model-value="model"
      :type="type"
      :inputmode="inputmode"
      :maxlength="maxlength"
      autocomplete="off"
      class="max-md:h-11"
      :aria-required="required ? 'true' : undefined"
      :aria-invalid="!!error"
      :aria-describedby="describedBy"
      @update:model-value="model = String($event ?? '')"
    />
    <UiFieldDescription v-if="hint" :id="`${id}-hint`">{{ hint }}</UiFieldDescription>
    <UiFieldError v-if="error" :id="`${id}-error`" :errors="[t(error)]" />
  </UiField>
</template>
