// SPDX-License-Identifier: Elastic-2.0
import { expect, it } from 'vitest'
import { settingsQueue } from '../app/utils/settings-save'

it('waits for the first write and continues after a refusal', async () => {
  const { enqueue, pending } = settingsQueue()
  const events: string[] = []
  const gate = Promise.withResolvers<boolean>()
  const first = enqueue(async () => {
    events.push('start')
    await gate.promise
    throw new Error('refused')
  })
  const second = enqueue(async () => {
    events.push('retry')
  })
  await Promise.resolve()
  expect(events).toEqual(['start'])
  expect(pending.value).toBe(2)
  gate.resolve(true)
  await expect(first).rejects.toThrow('refused')
  await second
  expect(events).toEqual(['start', 'retry'])
  expect(pending.value).toBe(0)
})
