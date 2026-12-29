<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The buttons for recovery codes, which the server shows only once.
const props = defineProps<{ codes: string }>()
const { t } = useI18n()
const failed = ref(false)
const copied = ref(false)

async function copy() {
  failed.value = false
  copied.value = false
  try {
    await navigator.clipboard.writeText(props.codes)
    copied.value = true
  } catch {
    failed.value = true
  }
}
function save() {
  saveFile(new Blob([`${props.codes}\n`], { type: 'text/plain' }), t('account.codes.fileName'))
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="flex flex-wrap gap-3">
      <UiButton class="max-md:h-11" @click="copy">{{ t('account.codes.copy') }}</UiButton>
      <UiButton variant="outline" class="max-md:h-11" @click="save">{{ t('account.codes.save') }}</UiButton>
    </div>
    <p role="status" class="text-sm empty:hidden">
      {{ copied ? t('account.codes.copied') : failed ? t('account.codes.copyFailed') : '' }}
    </p>
  </div>
</template>
