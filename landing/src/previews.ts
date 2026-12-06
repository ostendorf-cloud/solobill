/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

// The interface previews of the start page (issue #157). This file is the one
// place that names them: scripts/previews.ts renders exactly these files, the
// start page shows exactly these files, and previews.test.ts checks the files
// on disk against the numbers here.
//
// The images come from the real app (web/) with invented data, see
// scripts/previews/fixtures.ts. Only views that exist in web/ are listed.

/** The views shown, in the order of the start page. The order of the texts in
 *  the locale files (`previews.items`) is the same. */
export const PREVIEW_VIEWS = [
  { id: 'documents', path: '/documents' },
  { id: 'document-detail', path: '/documents/6f1f3b0e-52d1-4c53-9a4d-0d4c7a1a0007' },
  { id: 'customers', path: '/customers' },
  { id: 'euer', path: '/reports/euer/2026' },
] as const

export type PreviewViewId = (typeof PREVIEW_VIEWS)[number]['id']

export const PREVIEW_LOCALES = ['de', 'en'] as const
export const PREVIEW_MODES = ['light', 'dark'] as const

export type PreviewLocale = (typeof PREVIEW_LOCALES)[number]
export type PreviewMode = (typeof PREVIEW_MODES)[number]

/** The size of every image in pixels. The attributes of the img element carry
 *  them, so the page does not shift while an image loads. */
export const PREVIEW_WIDTH = 1200
export const PREVIEW_HEIGHT = 750

/** The size budget of one image. scripts/previews.ts fails above it. */
export const PREVIEW_MAX_BYTES = 80 * 1024

/** The directory of the images below landing/. */
export const PREVIEW_DIR = 'src/assets/previews'

export function previewFileName(
  view: PreviewViewId,
  locale: PreviewLocale,
  mode: PreviewMode,
): string {
  return `${view}.${locale}.${mode}.webp`
}
