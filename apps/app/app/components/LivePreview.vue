<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronLeft, ChevronRight, Minus, Plus } from '@lucide/vue'

// The real PDF of a draft beside its form, and how current it is. The page is paper: it stays white in
// the dark theme.
const props = defineProps<{
  live: LivePreview
  missing: FieldProblem[]
  businessId: string
  customerId: string
}>()
const emit = defineEmits<{ fix: [path: string] }>()
const { t } = useI18n()
const localePath = useLocalePath()

const paper = useTemplateRef('paper')
// The edited row is marked for a moment after each new page.
const marked = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined
watch(
  [() => props.live.shown, paper],
  ([shown, host]) => {
    if (!shown || !host) return
    shown.canvas.className = 'block h-auto w-full'
    host.replaceChildren(shown.canvas)
    clearTimeout(timer)
    marked.value = !!shown.row
    timer = setTimeout(() => (marked.value = false), 2000)
  },
  { flush: 'post' },
)
onUnmounted(() => clearTimeout(timer))

const shown = computed(() => props.live.shown)
const current = computed(() => props.live.status === 'live')
const state = computed(() => {
  switch (props.live.status) {
    case 'live':
      return t('preview.live')
    case 'updating':
      return t('preview.updating')
    case 'waiting':
      return shown.value ? t('preview.stale') : t('preview.waiting')
    default:
      return shown.value ? t('preview.stale') : t('preview.none')
  }
})
// A screen reader hears when the page falls behind and when it is current again, not every pause in typing.
const announced = ref(state.value)
watch(state, (text) => {
  if (props.live.status !== 'updating') announced.value = text
})
// At most three, so that the hint stays short.
const hints = computed(() =>
  props.missing.slice(0, 3).map((field, index, visible) => ({
    path: field.path,
    // A field that is filled in says what is wrong with it.
    wrong:
      field.codeKey === messageKey('fieldError.required')
        ? undefined
        : hintSuffix(t(field.codeKey), index + 1 < visible.length),
    text:
      field.line !== null
        ? `${t('fieldPlace.line', { number: field.line })}: ${t(field.nameKey, { path: field.path })}`
        : field.place === 'invoice'
          ? t(field.nameKey, { path: field.path })
          : `${t(`fieldPlace.${field.place}`)}: ${t(field.nameKey, { path: field.path })}`,
    to:
      field.place === 'seller'
        ? localePath(`/businesses/${props.businessId}/settings?tab=business`)
        : field.place === 'customer' && props.customerId
          ? localePath(`/businesses/${props.businessId}/customers/${props.customerId}`)
          : undefined,
  })),
)
function hintSuffix(message: string, beforeComma: boolean) {
  return ' ' + (beforeComma ? message.replace(/\.$/, '') : message)
}

const failed = computed(() => props.live.status === 'failed' && props.missing.length === 0)
</script>

<template>
  <section
    class="mx-auto flex w-full max-w-[530px] min-w-0 flex-col gap-2.5"
    :aria-label="t('preview.title')"
  >
    <div class="flex min-h-9 flex-wrap items-center justify-between gap-x-3 gap-y-1 text-sm">
      <p
        class="flex items-center gap-2"
        :class="current ? 'text-success' : 'text-muted-foreground'"
        data-testid="preview-state"
      >
        <span
          class="size-2 shrink-0 rounded-full"
          :class="current ? 'bg-success' : 'bg-muted-foreground'"
          aria-hidden="true"
        />
        {{ state }}
      </p>
      <p class="sr-only" aria-live="polite" data-testid="preview-announcement">{{ announced }}</p>
      <div v-if="shown" class="flex items-center text-muted-foreground tabular-nums">
        <UiButton
          v-if="shown.total > 1"
          type="button"
          variant="ghost"
          size="icon-sm"
          class="max-md:size-11"
          :disabled="shown.page === 1"
          :aria-label="t('viewer.previous')"
          @click="live.turnTo(shown.page - 1)"
          ><ChevronLeft aria-hidden="true"
        /></UiButton>
        <span>{{ t('viewer.page', { page: shown.page, total: shown.total }) }}</span>
        <UiButton
          v-if="shown.total > 1"
          type="button"
          variant="ghost"
          size="icon-sm"
          class="max-md:size-11"
          :disabled="shown.page === shown.total"
          :aria-label="t('viewer.next')"
          @click="live.turnTo(shown.page + 1)"
          ><ChevronRight aria-hidden="true"
        /></UiButton>
        <UiButton
          type="button"
          variant="ghost"
          size="icon-sm"
          class="ml-1 max-md:size-11"
          :disabled="live.zoom <= 50"
          :aria-label="t('viewer.out')"
          @click="live.zoomTo(live.zoom - 25)"
          ><Minus aria-hidden="true"
        /></UiButton>
        <span>{{ t('preview.zoom', { zoom: live.zoom }) }}</span>
        <UiButton
          type="button"
          variant="ghost"
          size="icon-sm"
          class="max-md:size-11"
          :disabled="live.zoom >= 300"
          :aria-label="t('viewer.in')"
          @click="live.zoomTo(live.zoom + 25)"
          ><Plus aria-hidden="true"
        /></UiButton>
      </div>
    </div>

    <div role="status" class="empty:hidden">
      <p v-if="hints.length > 0" class="text-sm">
        {{ hints.some((hint) => hint.wrong) ? t('preview.wrong') : t('preview.missing') }}
        <template v-for="(hint, index) in hints" :key="hint.path">
          <template v-if="index > 0">, </template>
          <NuxtLink v-if="hint.to" :to="hint.to" class="inline-block py-1 underline underline-offset-4">{{
            hint.text
          }}</NuxtLink>
          <button
            v-else
            type="button"
            class="inline-block cursor-pointer py-1 text-left underline underline-offset-4"
            @click="emit('fix', hint.path)"
          >
            {{ hint.text }}
          </button>
          <template v-if="hint.wrong">{{ hint.wrong }}</template>
        </template>
        <template v-if="missing.length > hints.length"> …</template>
      </p>
      <p v-else-if="failed" class="flex flex-wrap items-center gap-3 text-sm">
        {{ t(errorMessageKey(live.error), errorMessageParams(live.error)) }}
        <UiButton type="button" variant="outline" size="sm" class="max-md:h-11" @click="live.retry()">{{
          t('states.retry')
        }}</UiButton>
      </p>
    </div>

    <div
      role="region"
      tabindex="0"
      class="overflow-auto rounded-md border shadow-lg outline-none focus-visible:ring-3 focus-visible:ring-ring/50 min-[901px]:max-h-[calc(100dvh-7rem)]"
      :aria-label="t('preview.page')"
      :aria-busy="live.status === 'updating'"
    >
      <div
        v-if="shown"
        class="relative bg-white transition-opacity motion-reduce:transition-none"
        :class="{ 'opacity-60': !current && live.status !== 'updating' }"
        :style="{ width: `${shown.zoom}%` }"
      >
        <div
          ref="paper"
          role="img"
          :aria-label="t('viewer.page', { page: shown.page, total: shown.total })"
        />
        <div
          v-if="shown.row"
          class="pointer-events-none absolute rounded-sm bg-primary/25 mix-blend-multiply transition-opacity duration-500 motion-reduce:transition-none"
          :class="{ 'opacity-0': !marked }"
          :style="shown.row"
          data-testid="edited-row"
        />
      </div>
      <div v-else class="aspect-[210/297] bg-white" />
    </div>
  </section>
</template>
