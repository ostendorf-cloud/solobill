<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert, RefreshCw } from '@lucide/vue'

// The four states of one section inside a page.
const props = defineProps<{ status: ViewStatus; error?: unknown; emptyTitle?: string; emptyText?: string }>()
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>

<template>
  <div v-if="props.status === 'loading'" role="status" class="flex flex-col gap-3">
    <span class="sr-only">{{ t('states.loading') }}</span>
    <UiSkeleton v-for="n in 2" :key="n" class="h-16" />
  </div>
  <UiAlert v-else-if="props.status === 'error'" variant="destructive" role="alert">
    <CircleAlert />
    <UiAlertDescription>
      <p>{{ t(errorMessageKey(props.error), errorMessageParams(props.error)) }}</p>
      <UiButton variant="outline" size="sm" class="mt-3 text-foreground max-md:h-11" @click="emit('retry')">
        <RefreshCw aria-hidden="true" />
        {{ t('states.retry') }}
      </UiButton>
    </UiAlertDescription>
  </UiAlert>
  <UiEmpty v-else-if="props.status === 'empty'" class="border border-dashed">
    <UiEmptyHeader>
      <UiEmptyTitle>{{ emptyTitle }}</UiEmptyTitle>
      <UiEmptyDescription>{{ emptyText }}</UiEmptyDescription>
    </UiEmptyHeader>
  </UiEmpty>
  <slot v-else />
</template>
