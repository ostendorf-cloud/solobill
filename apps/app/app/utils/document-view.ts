// SPDX-License-Identifier: Elastic-2.0

/** Bound both canvas dimensions even on a long receipt at maximum zoom. */
export function previewScale(width: number, height: number, zoom: number) {
  if (!Number.isFinite(width + height) || Math.min(width, height) <= 0)
    throw new RangeError('Invalid page size')
  return Math.min((1700 * zoom) / width, 4096 / Math.max(width, height))
}
