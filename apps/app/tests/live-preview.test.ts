// SPDX-License-Identifier: Elastic-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { toApiError } from '../../../packages/api-client/src/index'
import { createLivePreview, previewDelay, type PreviewStatus } from '../app/utils/live-preview'

beforeEach(() => void vi.useFakeTimers())
afterEach(() => void vi.useRealTimers())

/** A preview whose requests and drawings end when the test says so. */
function harness() {
  const sent: { input: string; signal: AbortSignal; done: PromiseWithResolvers<string> }[] = []
  const drawn: { answer: string; signal: AbortSignal; done: PromiseWithResolvers<null> }[] = []
  const states: PreviewStatus[] = []
  const live = createLivePreview<string, string>({
    send: (input, signal) => {
      const done = Promise.withResolvers<string>()
      sent.push({ input, signal, done })
      return done.promise
    },
    show: (answer, signal) => {
      const done = Promise.withResolvers<null>()
      drawn.push({ answer, signal, done })
      return done.promise.then(() => {})
    },
    onStatus: (status) => states.push(status),
  })
  const pass = (ms = previewDelay) => vi.advanceTimersByTimeAsync(ms)
  return { live, sent, drawn, states, pass }
}

const throttled = toApiError(429, { title: '', status: 429, code: 'rate_limited' }, '2')

describe('createLivePreview', () => {
  it('sends the last of several quick inputs once, after the pause', async () => {
    const { live, sent, states, pass } = harness()
    live.update('a')
    await pass(previewDelay - 1)
    live.update('b')
    await pass(previewDelay - 1)
    expect(sent).toEqual([])
    await pass(1)
    expect(sent.map((item) => item.input)).toEqual(['b'])
    expect(states).toEqual(['updating', 'updating'])
  })

  it('ends the work of an older input at once and ignores its answer', async () => {
    const { live, sent, drawn, states, pass } = harness()
    live.update('a')
    await pass()
    live.update('b')
    expect(sent[0]!.signal.aborted).toBe(true)
    await pass()
    sent[1]!.done.resolve('B')
    await pass(0)
    sent[0]!.done.resolve('A')
    await pass(0)
    expect(drawn.map((item) => item.answer)).toEqual(['B'])
    drawn[0]!.done.resolve(null)
    await pass(0)
    expect(states.at(-1)).toBe('live')
  })

  it('is not live when an older drawing ends after a newer input', async () => {
    const { live, sent, drawn, states, pass } = harness()
    live.update('a')
    await pass()
    sent[0]!.done.resolve('A')
    await pass(0)
    live.update('b')
    expect(drawn[0]!.signal.aborted).toBe(true)
    drawn[0]!.done.resolve(null)
    await pass(0)
    expect(states).not.toContain('live')
  })

  it('sends the current input again when the API asked to wait', async () => {
    const { live, sent, states, pass } = harness()
    live.update('a')
    await pass()
    sent[0]!.done.reject(throttled)
    await pass(1999)
    expect(states.at(-1)).toBe('waiting')
    expect(sent).toHaveLength(1)
    await pass(1)
    expect(sent.map((item) => item.input)).toEqual(['a', 'a'])

    // A new input ends the waiting of the old one.
    sent[1]!.done.reject(throttled)
    await pass(0)
    live.update('b')
    await pass(5000)
    expect(sent.map((item) => item.input)).toEqual(['a', 'a', 'b'])
  })

  it('gives up after a few answers that ask to wait, and tries again on request', async () => {
    const { live, sent, states, pass } = harness()
    live.update('a')
    await pass()
    for (let i = 0; i < 20; i++) {
      sent.at(-1)!.done.reject(throttled)
      await pass(2000)
    }
    expect(sent).toHaveLength(6)
    expect(states.at(-1)).toBe('failed')
    live.retry()
    await pass(0)
    expect(sent).toHaveLength(7)
  })

  it('sends nothing for an incomplete form and after its end', async () => {
    const { live, sent, states, pass } = harness()
    live.update('a')
    live.incomplete()
    live.retry()
    await pass(1000)
    expect(states.at(-1)).toBe('incomplete')
    live.update('b')
    live.stop()
    await pass(1000)
    expect(sent).toEqual([])
  })
})
