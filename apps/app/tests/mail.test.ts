// SPDX-License-Identifier: Elastic-2.0

import { expect, it } from 'vitest'
import { mailAttemptId } from '../app/utils/mail'

it('creates independent version seven attempt IDs with a millisecond timestamp', () => {
  const before = Date.now()
  const id = mailAttemptId()
  expect(id).toMatch(/^[a-f0-9]{8}-[a-f0-9]{4}-7[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/)
  expect(Number.parseInt(id.replaceAll('-', '').slice(0, 12), 16)).toBeGreaterThanOrEqual(before)
  expect(mailAttemptId()).not.toBe(id)
})
