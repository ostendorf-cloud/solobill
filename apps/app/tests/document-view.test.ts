// SPDX-License-Identifier: Elastic-2.0

import { expect, it } from 'vitest'
import { previewScale } from '../app/utils/document-view'

it('bounds portrait and rotated pages and rejects invalid sizes', () => {
  expect(previewScale(400, 2000, 3) * 2000).toBe(4096)
  expect(previewScale(2000, 400, 3) * 2000).toBe(4096)
  expect(previewScale(400, 600, 1) * 400).toBe(1700)
  expect(() => previewScale(0, 600, 1)).toThrow(RangeError)
})
