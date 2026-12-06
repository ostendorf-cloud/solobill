/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import {
  previewFileName,
  type PreviewLocale,
  type PreviewMode,
  type PreviewViewId,
} from './previews'

// Split from previews.ts because import.meta.glob exists only under Vite, and
// scripts/previews.ts runs under plain Node.
//
// Vite turns every file of the directory into a hashed asset under /assets,
// the one path the frontend server serves without a list of names.
const urls = import.meta.glob<string>('./assets/previews/*.webp', {
  eager: true,
  query: '?url',
  import: 'default',
})

/** The URL of one image, or undefined while it has not been rendered. */
export function previewUrl(
  view: PreviewViewId,
  locale: PreviewLocale,
  mode: PreviewMode,
): string | undefined {
  return urls[`./assets/previews/${previewFileName(view, locale, mode)}`]
}
