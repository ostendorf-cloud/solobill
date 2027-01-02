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
    /** A unit at the end of the field, such as a currency. */
    suffix?: string
  }>(),
  {
    error: undefined,
    hint: undefined,
    type: 'text',
    inputmode: 'text',
    maxlength: undefined,
    required: false,
    multiline: false,
    suffix: undefined,
  },
)

const model = defineModel<string>({ required: true })

const id = useId()
const describedBy = computed(
  () =>
    [props.suffix ? `${id}-suffix` : '', props.hint ? `${id}-hint` : '', props.error ? `${id}-error` : '']
      .filter(Boolean)
      .join(' ') || undefined,
)
const input = computed(() => ({
  id,
  modelValue: model.value,
  type: props.type,
  inputmode: props.inputmode,
  maxlength: props.maxlength,
  autocomplete: 'off',
  'aria-required': props.required ? ('true' as const) : undefined,
  'aria-invalid': !!props.error,
  'aria-describedby': describedBy.value,
}))
</script>

<template>
  <FieldLayout :id="id" :label="label" :hint="hint" :error="error">
    <UiTextarea
      v-if="multiline"
      :id="id"
      :model-value="model"
      :maxlength="maxlength"
      :aria-invalid="!!error"
      :aria-describedby="describedBy"
      @update:model-value="model = String($event ?? '')"
    />
    <UiInputGroup v-else-if="suffix" class="max-md:h-11">
      <UiInputGroupInput v-bind="input" @update:model-value="model = String($event ?? '')" />
      <UiInputGroupAddon align="inline-end">
        <UiInputGroupText :id="`${id}-suffix`">{{ suffix }}</UiInputGroupText>
      </UiInputGroupAddon>
    </UiInputGroup>
    <UiInput v-else v-bind="input" class="max-md:h-11" @update:model-value="model = String($event ?? '')" />
  </FieldLayout>
</template>
