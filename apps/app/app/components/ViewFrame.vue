<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CustomPageFrame } from '#components'
import { CircleAlert, RefreshCw } from '@lucide/vue'

// The frame every view has: a back link, a title and the four states. Loading is a skeleton, empty
// names the next step, an error offers a retry, content is the slot.
const props = withDefaults(
  defineProps<{
    equalColumns?: boolean
    /** The content is an editor, which has its own frame and its buttons beside the title. */
    editor?: boolean
    /** One short action, which stays beside the title on a phone too. */
    oneAction?: boolean
    title: string
    description?: string
    status: ViewStatus
    error?: unknown
    emptyTitle?: string
    emptyText?: string
    back?: { to: string; label: string }
  }>(),
  { description: undefined, error: undefined, emptyTitle: '', emptyText: '', back: undefined },
)

const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()

const errorText = computed(() => t(errorMessageKey(props.error), errorMessageParams(props.error)))
</script>

<template>
  <section
    class="flex flex-col gap-6"
    :class="{ 'mx-auto w-full max-w-7xl gap-5!': editor }"
    :aria-busy="status === 'loading'"
  >
    <header class="flex flex-col gap-2">
      <BackLink v-if="back && !editor" v-bind="back" />
      <div
        class="flex flex-wrap justify-between gap-4"
        :class="[oneAction || editor ? 'items-start' : 'items-end', { 'max-md:gap-1': equalColumns }]"
      >
        <div
          class="flex min-w-0 flex-col gap-1"
          :class="{
            'grow basis-36 gap-0.5!': oneAction && !equalColumns,
            'max-md:grow max-md:basis-24': equalColumns,
            'min-w-min! grow basis-0 gap-0!': editor,
          }"
        >
          <BackLink v-if="back && editor" v-bind="back" />
          <h1 tabindex="-1" class="text-xl font-semibold break-words outline-none">{{ title }}</h1>
          <p v-if="description" class="text-sm text-muted-foreground">{{ description }}</p>
        </div>
        <div
          class="flex min-w-0 flex-wrap items-end gap-3"
          :class="{
            'max-md:flex-col max-md:gap-1 max-md:[&>*]:w-full': equalColumns,
            'max-sm:grow max-sm:basis-44': editor,
          }"
        >
          <slot name="actions" />
        </div>
      </div>
    </header>
    <UiAlert v-if="error && status === 'content'" variant="destructive" role="alert">
      <CircleAlert />
      <UiAlertDescription>
        <p>{{ errorText }}</p>
        <UiButton variant="outline" size="sm" class="mt-3 text-foreground max-md:h-11" @click="emit('retry')">
          {{ t('states.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <CustomPageFrame
      v-if="$slots.document && status === 'content'"
      kind="split"
      :class="{ 'lg:[&>div]:grid-cols-2!': equalColumns }"
      class="lg:[&>div>div:first-child]:sticky [&>div>div:first-child]:top-4"
    >
      <slot name="document" />
      <template #aside>
        <div class="flex min-w-0 flex-col gap-5">
          <slot />
          <slot name="aside" />
        </div>
      </template>
    </CustomPageFrame>
    <component
      :is="editor && status === 'content' ? 'div' : CustomPageFrame"
      v-else
      :kind="$slots.aside ? 'split' : 'full'"
    >
      <template v-if="$slots.aside && status === 'content'" #aside>
        <div class="flex min-w-0 flex-col gap-6"><slot name="aside" /></div>
      </template>
      <div class="flex min-w-0 flex-col gap-6">
        <div v-if="status === 'loading'" role="status" class="flex flex-col gap-3">
          <span class="sr-only">{{ t('states.loading') }}</span>
          <UiSkeleton v-for="n in 3" :key="n" class="h-16" />
        </div>

        <UiAlert v-else-if="status === 'error'" variant="destructive" role="alert">
          <CircleAlert />
          <UiAlertTitle>{{ t('states.errorTitle') }}</UiAlertTitle>
          <UiAlertDescription>
            <p>{{ errorText }}</p>
            <UiButton
              variant="outline"
              size="sm"
              class="mt-3 text-foreground max-md:h-11"
              @click="emit('retry')"
            >
              <RefreshCw aria-hidden="true" />
              {{ t('states.retry') }}
            </UiButton>
          </UiAlertDescription>
        </UiAlert>

        <UiEmpty v-else-if="status === 'empty'" class="border border-dashed">
          <UiEmptyHeader>
            <UiEmptyTitle>{{ emptyTitle }}</UiEmptyTitle>
            <UiEmptyDescription>{{ emptyText }}</UiEmptyDescription>
          </UiEmptyHeader>
          <UiEmptyContent v-if="$slots['empty-action']">
            <slot name="empty-action" />
          </UiEmptyContent>
        </UiEmpty>
        <template v-else>
          <slot />
        </template>
      </div>
    </component>
    <!-- Dialogs of the view. They are always there: a button in the empty state opens one too. -->
    <slot name="dialogs" />
  </section>
</template>
