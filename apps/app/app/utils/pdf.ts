// SPDX-License-Identifier: Elastic-2.0

import type { PDFDocumentLoadingTask, PDFWorker } from 'pdfjs-dist'
import worker from 'pdfjs-dist/build/pdf.worker.min.mjs?worker&url'

async function library() {
  const lib = await import('pdfjs-dist')
  lib.GlobalWorkerOptions.workerSrc = worker
  return lib
}

/** A worker that reads more than one document, so that each of them starts at once. */
export async function pdfWorker(): Promise<PDFWorker> {
  return new (await library()).PDFWorker()
}

/** Reads a PDF without scripts, forms and fonts of the system. `assets` is where its helpers are. */
export async function openPdf(
  data: ArrayBuffer,
  assets: string,
  own?: PDFWorker,
): Promise<PDFDocumentLoadingTask> {
  const lib = await library()
  return lib.getDocument({
    data,
    ...(own ? { worker: own } : {}),
    cMapUrl: assets + 'cmaps/',
    standardFontDataUrl: assets + 'standard_fonts/',
    iccUrl: assets + 'iccs/',
    wasmUrl: assets + 'wasm/',
    useWasm: false,
    useSystemFonts: false,
    maxImageSize: 32000000,
    enableXfa: false,
  })
}
