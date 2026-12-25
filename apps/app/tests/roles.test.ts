// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { canManage, canWrite } from '../app/utils/roles'

describe('role rules', () => {
  it.each([
    ['owner', true, true],
    ['member', true, false],
    ['read_only', false, false],
    [undefined, false, false],
  ] as const)('%s', (role, writes, manages) => {
    expect(canWrite(role)).toBe(writes)
    expect(canManage(role)).toBe(manages)
  })
})
