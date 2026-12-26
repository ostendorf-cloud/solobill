<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import type { FileStoreState } from '@solobill/api-client'

// Why files cannot be stored, one text for each state. Shows nothing while the store is ready.
defineProps<{ state: FileStoreState | undefined }>()
const { t } = useI18n()
const texts: Record<Exclude<FileStoreState, 'ready'>, string> = {
  not_configured: messageKey('fileStore.notConfigured'),
  unreachable: messageKey('fileStore.unreachable'),
  no_versioning: messageKey('fileStore.noVersioning'),
  no_object_lock: messageKey('fileStore.noObjectLock'),
}
</script>

<template>
  <UiAlert v-if="state && state !== 'ready'" role="status">
    <CircleAlert />
    <UiAlertTitle>{{ t('fileStore.title') }}</UiAlertTitle>
    <UiAlertDescription>{{ t(texts[state]) }}</UiAlertDescription>
  </UiAlert>
</template>
