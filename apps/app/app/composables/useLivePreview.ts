// SPDX-License-Identifier: Elastic-2.0

import type { PDFDocumentProxy, PDFWorker, RenderTask } from 'pdfjs-dist'
import type { InvoiceInput, QuoteInput, Totals } from '@solobill/api-client'

/** What the API answers to the input of a form: its PDF and the amounts that are printed in it. */
export interface DraftPreview {
  content: ArrayBuffer
  /** The net amount of each line, in the order of the input. */
  nets: number[]
  totals: Totals
}

/** Asks for the preview of an invoice or a quote that need not be saved. */
export function usePreviewRequest(kind: 'invoices' | 'quotes') {
  const { $api } = useNuxtApp()

  return async function preview(
    businessId: string,
    input: InvoiceInput | QuoteInput,
    draftId: string | undefined,
    signal: AbortSignal,
  ): Promise<DraftPreview> {
    const options = {
      params: { path: { business_id: businessId } },
      body: { input, ...(draftId ? { draft_id: draftId } : {}) },
      parseAs: 'arrayBuffer' as const,
      signal,
    }
    const { data, response } =
      kind === 'invoices'
        ? await $api.POST('/v1/businesses/{business_id}/invoices/preview', options)
        : await $api.POST('/v1/businesses/{business_id}/quotes/preview', options)
    const nets = response.headers.get('Solobill-Line-Net-Cents') ?? ''
    return {
      content: data as unknown as ArrayBuffer,
      nets: nets ? nets.split(',').map(Number) : [],
      totals: JSON.parse(response.headers.get('Solobill-Totals') ?? '') as Totals,
    }
  }
}

/** What a preview is made of. */
export interface PreviewInput {
  input: InvoiceInput | QuoteInput
  /** The keys of the lines on the page, in their order. */
  keys: number[]
}

interface Source {
  pdf: PDFDocumentProxy
  nets: Map<number, number>
  totals: Totals
  /** The number of the edited line, counted from 1. */
  edited: number | null
  signal?: AbortSignal
}

/** The page the person sees: a finished drawing, which the next one replaces as a whole. */
interface Shown {
  canvas: HTMLCanvasElement
  page: number
  total: number
  zoom: number
  nets: Map<number, number>
  totals: Totals
  /** Where the edited line is, as shares of the page. */
  row: { left: string; top: string; width: string; height: string } | null
}

/** How wide a page is at 100 %, in pixels. */
export const pageWidth = 530

/**
 * The PDF beside the form of a draft. A new page is drawn out of sight and replaces the old one only
 * when it is finished and no newer input has come. Until then the last good page stays.
 */
export function useLivePreview(send: (input: PreviewInput, signal: AbortSignal) => Promise<DraftPreview>) {
  const assets = useRuntimeConfig().app.baseURL + 'pdfjs/'
  const status = ref<PreviewStatus>('incomplete')
  const error = shallowRef<unknown>(null)
  const shown = shallowRef<Shown>()
  const page = ref(1)
  const zoom = ref(100)

  let worker: Promise<PDFWorker> | undefined
  // The line whose fields changed since the last page, by its key.
  let edited: number | null = null
  // The document on the page, and a newer one that is being drawn.
  let good: Source | undefined
  let next: Source | undefined
  let drawing: Promise<void> = Promise.resolve()
  let turn = 0
  let render: RenderTask | undefined

  const close = (source?: Source) => void source?.pdf.loadingTask.destroy()

  async function find(source: Source) {
    if (source.edited === null) return null
    for (let n = 1; n <= source.pdf.numPages; n++) {
      const sheet = await source.pdf.getPage(n)
      const { items } = await sheet.getTextContent()
      const box = rowBox(
        items.flatMap((item) =>
          'str' in item
            ? [{ text: item.str, x: item.transform[4] as number, y: item.transform[5] as number }]
            : [],
        ),
        source.edited,
      )
      if (box) return { n, box }
    }
    return null
  }

  async function paint(own: number): Promise<void> {
    const source = next ?? good
    if (!source) return
    try {
      const row = await find(source)
      if (own !== turn) return drawing
      // A new document opens at the edited line. Turning the page afterwards is up to the person.
      const wanted = source === next && row ? row.n : page.value
      const n = Math.min(Math.max(wanted, 1), source.pdf.numPages)
      const sheet = await source.pdf.getPage(n)
      if (own !== turn) return drawing
      const size = sheet.getViewport({ scale: 1 })
      const factor = zoom.value / 100
      const sharp = (pageWidth * factor * Math.max(1, window.devicePixelRatio)) / size.width
      const viewport = sheet.getViewport({
        scale: Math.min(sharp, previewScale(size.width, size.height, factor)),
      })
      const canvas = document.createElement('canvas')
      canvas.width = Math.ceil(viewport.width)
      canvas.height = Math.ceil(viewport.height)
      render = sheet.render({ canvas, viewport })
      await render.promise
      if (own !== turn) return drawing
      let place: Shown['row'] = null
      if (row?.n === n && source === next) {
        const [left, bottom, right, top] = row.box
        const [x1, y1] = viewport.convertToViewportPoint(left, bottom) as [number, number]
        const [x2, y2] = viewport.convertToViewportPoint(right, top) as [number, number]
        const share = (value: number, whole: number) => `${(value / whole) * 100}%`
        place = {
          left: share(Math.min(x1, x2), viewport.width),
          top: share(Math.min(y1, y2), viewport.height),
          width: share(Math.abs(x2 - x1), viewport.width),
          height: share(Math.abs(y2 - y1), viewport.height),
        }
      }
      if (source === next) {
        close(good)
        good = next
        next = undefined
        edited = null
      }
      page.value = n
      shown.value = {
        canvas,
        page: n,
        total: source.pdf.numPages,
        zoom: zoom.value,
        nets: source.nets,
        totals: source.totals,
        row: place,
      }
    } catch (failure) {
      if (own !== turn) return drawing
      throw failure
    }
  }

  function draw(): Promise<void> {
    const own = ++turn
    render?.cancel()
    drawing = paint(own)
    return drawing
  }

  /** Forgets a document whose input is no longer the one of the form. */
  function drop() {
    if (!next) return
    close(next)
    next = undefined
    // A page or zoom that was chosen meanwhile still counts for the page that stays.
    const stale = good && (shown.value?.zoom !== zoom.value || shown.value?.page !== page.value)
    if (stale) draw().catch(() => {})
    else {
      turn++
      render?.cancel()
    }
  }

  const live = createLivePreview<PreviewInput, DraftPreview & { keys: number[]; edited: number | null }>({
    send: async (input, signal) => {
      const line = edited === null ? -1 : input.keys.indexOf(edited)
      return { ...(await send(input, signal)), keys: input.keys, edited: line < 0 ? null : line + 1 }
    },
    show: async (answer, signal) => {
      const task = await openPdf(answer.content, assets, await (worker ??= pdfWorker()))
      const pdf = await task.promise
      if (signal.aborted) return void task.destroy()
      next = {
        pdf,
        nets: new Map(answer.nets.map((net, index) => [answer.keys[index]!, net])),
        totals: answer.totals,
        edited: answer.edited,
      }
      signal.addEventListener('abort', drop, { once: true })
      await draw()
      signal.removeEventListener('abort', drop)
    },
    onStatus: (value, failure = null) => {
      status.value = value
      error.value = failure
    },
  })

  function turnTo(value: number) {
    page.value = value
    draw().catch(() => {})
  }
  function zoomTo(value: number) {
    zoom.value = Math.min(300, Math.max(50, value))
    draw().catch(() => {})
  }

  onScopeDispose(() => {
    live.stop()
    turn++
    render?.cancel()
    close(next)
    close(good)
    void worker?.then((started) => started.destroy())
  })

  return reactive({
    status,
    error,
    shown,
    zoom,
    /** Marks the line a person changes, so that the next page can show where it is. */
    edit: (key: number) => (edited = key),
    update: live.update,
    incomplete: live.incomplete,
    retry: live.retry,
    turnTo,
    zoomTo,
  })
}

export type LivePreview = ReturnType<typeof useLivePreview>
