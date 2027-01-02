<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { PDFDocumentProxy, PDFDocumentLoadingTask, RenderTask } from 'pdfjs-dist'
import worker from 'pdfjs-dist/build/pdf.worker.min.mjs?worker&url'
import {
  RotateCw,
  ZoomIn,
  ZoomOut,
  ChevronLeft,
  ChevronRight,
  Maximize,
  Download,
  Minus,
  Plus,
} from '@lucide/vue'

const props = defineProps<{
  compact?: boolean
  name?: string
  file?: File
  businessId?: string
  receiptId?: string
  invoiceId?: string
}>()
const { t } = useI18n()
const { rate } = useFormat()
const receipt = useReceiptDownload()
const invoice = usePdfDownload()
const base = useRuntimeConfig().app.baseURL + 'pdfjs/'
const original = shallowRef<File>()
const pdf = shallowRef<PDFDocumentProxy>()
const image = shallowRef<ImageBitmap>()
const error = ref('')
const page = ref(1)
const total = computed(() => pdf.value?.numPages ?? 1)
const rotation = ref(0)
const zoom = ref(100)
const large = ref(false)
const control = computed(() => (props.compact ? 'ghost' : 'outline'))
const retry = ref(0)
const surface = useTemplateRef('surface')
let opener: HTMLElement | null = null
const expanded = ref(false)
const panel = useTemplateRef('panel')
function enlarge(event: MouseEvent) {
  opener = event.currentTarget as HTMLElement
  large.value = true
  panel.value?.showModal()
}
function restore() {
  large.value = false
  void nextTick(() => opener?.focus())
}

watch(
  [() => props.file, () => props.businessId, () => props.receiptId, () => props.invoiceId, retry],
  async ([file, business, id, doc], _, cleanup) => {
    const controller = new AbortController()
    const signal = controller.signal
    let task: PDFDocumentLoadingTask | undefined
    cleanup(() => {
      controller.abort()
      image.value?.close()
      void task?.destroy()
    })
    original.value = undefined
    pdf.value = undefined
    image.value = undefined
    error.value = ''
    page.value = 1
    zoom.value = 100
    rotation.value = 0
    try {
      const source =
        file ??
        (business && id
          ? await receipt(business, id, true, signal)
          : business && doc
            ? await invoice(business, doc, 'invoice.pdf', true, signal)
            : undefined)
      if (!source || signal.aborted) return
      original.value = source
      if (source.type.includes('xml') || /\.xml$/i.test(source.name)) {
        error.value = 'xml'
        return
      }
      if (['image/jpeg', 'image/png'].includes(source.type)) {
        const bitmap = await createImageBitmap(source)
        if (signal.aborted) bitmap.close()
        else image.value = bitmap
        return
      }
      const lib = await import('pdfjs-dist')
      const data = await source.arrayBuffer()
      if (signal.aborted) return
      lib.GlobalWorkerOptions.workerSrc = worker
      task = lib.getDocument({
        data,
        cMapUrl: base + 'cmaps/',
        standardFontDataUrl: base + 'standard_fonts/',
        iccUrl: base + 'iccs/',
        wasmUrl: base + 'wasm/',
        useWasm: false,
        useSystemFonts: false,
        maxImageSize: 32000000,
        enableXfa: false,
      })
      const loaded = await task.promise
      if (!signal.aborted) pdf.value = loaded
    } catch (e) {
      if (!signal.aborted)
        error.value = e instanceof Error && e.name === 'PasswordException' ? 'locked' : 'invalid'
    }
  },
  { immediate: true },
)

watchEffect(async (cleanup) => {
  const host = surface.value
  const doc = pdf.value
  const bitmap = image.value
  const angle = rotation.value
  const n = page.value
  const scale = zoom.value / 100
  if (!host) return
  host.replaceChildren()
  if (!doc && !bitmap) return
  let canceled = false
  let render: RenderTask | undefined
  cleanup(() => {
    canceled = true
    render?.cancel()
  })
  const canvas = document.createElement('canvas')
  try {
    if (doc) {
      const sheet = await doc.getPage(n)
      if (canceled) return
      const rotate = (sheet.rotate + angle) % 360
      const view = sheet.getViewport({ scale: 1, rotation: rotate })
      const viewport = sheet.getViewport({
        scale: previewScale(view.width, view.height, scale),
        rotation: rotate,
      })
      canvas.width = Math.ceil(viewport.width)
      canvas.height = Math.ceil(viewport.height)
      render = sheet.render({ canvas, viewport })
      await render.promise
    } else if (bitmap) {
      const factor = Math.min(1, 4096 / Math.max(bitmap.width, bitmap.height))
      const w = bitmap.width * factor,
        h = bitmap.height * factor
      canvas.width = angle % 180 ? h : w
      canvas.height = angle % 180 ? w : h
      const ctx = canvas.getContext('2d')!
      ctx.translate(canvas.width / 2, canvas.height / 2)
      ctx.rotate((angle * Math.PI) / 180)
      ctx.drawImage(bitmap, -w / 2, -h / 2, w, h)
    }
    if (!canceled) {
      canvas.style.width = scale * 100 + '%'
      canvas.style.maxWidth = 'none'
      canvas.className = 'mx-auto'
      host.replaceChildren(canvas)
    }
  } catch {
    if (!canceled) error.value = 'invalid'
  }
})
</script>

<template>
  <section
    class="min-w-0"
    :class="{ 'rounded-lg border bg-card p-3': !compact }"
    :aria-label="t('viewer.preview')"
  >
    <UiButton
      v-if="!file && !compact"
      type="button"
      class="min-h-11 w-full md:hidden"
      variant="outline"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
      >{{ t('viewer.preview') }}</UiButton
    >
    <dialog
      ref="panel"
      class="m-auto w-[96vw] max-w-none rounded-lg bg-card p-4 text-foreground backdrop:bg-black/60"
      :aria-label="t('viewer.preview')"
      @close="restore"
    >
      <UiButton class="max-md:min-h-11 max-md:min-w-11" type="button" @click="panel?.close()">{{
        t('dialog.close')
      }}</UiButton>
    </dialog>
    <Teleport v-if="panel" :to="panel" :disabled="!large">
      <div class="flex flex-col" :class="!compact && !file && !expanded && !large ? 'hidden md:block' : ''">
        <div class="relative">
          <div
            v-if="error === 'xml' && $slots.xml"
            tabindex="0"
            role="region"
            :aria-label="t('received.title')"
            class="overflow-auto p-2"
            :class="large ? 'max-h-[70dvh]' : 'max-h-[30dvh] md:max-h-[80dvh]'"
          >
            <slot name="xml" />
          </div>
          <p v-else-if="error" role="status" class="p-3">
            {{
              error === 'locked'
                ? t('viewer.locked')
                : error === 'xml'
                  ? t('viewer.xml')
                  : t('viewer.invalid')
            }}
            <UiButton
              v-if="error === 'invalid'"
              class="max-md:min-h-11"
              type="button"
              variant="outline"
              @click="retry++"
              >{{ t('states.retry') }}</UiButton
            >
          </p>
          <div
            v-else
            ref="surface"
            tabindex="0"
            role="region"
            :aria-label="t('viewer.preview')"
            class="mt-2 min-h-32 overflow-auto rounded bg-muted"
            :class="[
              large ? 'max-h-[70dvh]' : compact ? 'max-h-[30dvh] md:max-h-[80dvh]' : 'max-h-[58dvh]',
              { 'rounded-md shadow-xl': compact },
            ]"
          />
          <UiButton
            v-show="!large"
            v-if="compact && (!error || (error === 'xml' && $slots.xml))"
            variant="ghost"
            type="button"
            class="absolute inset-0 h-full w-full md:hidden"
            :aria-label="t('viewer.preview')"
            @click="enlarge"
          />
        </div>
        <div
          class="flex flex-wrap items-center"
          :class="compact ? '-order-1 text-muted-foreground' : 'mt-3 justify-center gap-2'"
        >
          <span
            v-if="compact"
            :class="{ 'basis-full!': total > 1 }"
            class="min-w-0 flex-1 truncate text-sm font-semibold text-foreground"
            >{{ name }}</span
          >
          <template v-if="!error">
            <UiButton
              v-if="!compact || large || total > 1"
              type="button"
              :variant="control"
              size="icon"
              class="max-md:min-h-11 max-md:min-w-11"
              :aria-label="t('viewer.rotate')"
              @click="rotation = (rotation + 90) % 360"
              ><RotateCw
            /></UiButton>
            <UiButton
              type="button"
              :variant="control"
              size="icon"
              class="max-md:min-h-11 max-md:min-w-11"
              :disabled="zoom <= 50"
              :aria-label="t('viewer.out')"
              @click="zoom -= 25"
              ><component :is="compact ? Minus : ZoomOut" /></UiButton
            ><span v-if="compact && total === 1" aria-live="polite" class="text-sm">{{
              rate(zoom * 100)
            }}</span>
            <UiButton
              type="button"
              :variant="control"
              size="icon"
              class="max-md:min-h-11 max-md:min-w-11"
              :disabled="zoom >= 300"
              :aria-label="t('viewer.in')"
              @click="zoom += 25"
              ><component :is="compact ? Plus : ZoomIn"
            /></UiButton>
            <UiButton
              v-if="!compact || total > 1"
              type="button"
              :variant="control"
              size="icon"
              class="max-md:min-h-11 max-md:min-w-11"
              :disabled="page === 1"
              :aria-label="t('viewer.previous')"
              @click="page--"
              ><ChevronLeft
            /></UiButton>
            <span v-if="!compact || total > 1" aria-live="polite" class="text-sm"
              >{{ t('viewer.page', { page, total }) }} · {{ zoom }}% · {{ rotation }}°</span
            >
            <UiButton
              v-if="!compact || total > 1"
              type="button"
              :variant="control"
              size="icon"
              class="max-md:min-h-11 max-md:min-w-11"
              :disabled="page >= total"
              :aria-label="t('viewer.next')"
              @click="page++"
              ><ChevronRight
            /></UiButton>
          </template>
          <template v-for="action in compact ? ['download', 'large'] : ['large', 'download']" :key="action">
            <UiButton
              v-if="action === 'download' && original"
              type="button"
              :variant="control"
              size="icon"
              class="max-md:min-h-11 max-md:min-w-11"
              :aria-label="t('receipts.download')"
              @click="saveFile(original, original.name)"
              ><Download
            /></UiButton>
            <UiButton
              v-show="!large"
              v-if="action === 'large' && (!error || (error === 'xml' && $slots.xml))"
              type="button"
              :variant="control"
              size="icon"
              class="max-md:min-h-11 max-md:min-w-11"
              :aria-label="t('viewer.large')"
              @click="enlarge"
            >
              <Maximize class="size-4" />
            </UiButton>
          </template>
        </div>
      </div>
    </Teleport>
  </section>
</template>
