// SPDX-License-Identifier: Elastic-2.0

import { ApiError } from '@solobill/api-client'

/** How long the form has to rest before its preview is asked for. */
export const previewDelay = 250
/** How often one input is sent again after the API asked to wait. */
const maxRetries = 5

export type PreviewStatus = 'updating' | 'live' | 'incomplete' | 'waiting' | 'failed'

export interface LivePreviewOptions<Input, Answer> {
  send: (input: Input, signal: AbortSignal) => Promise<Answer>
  /** Puts the answer on the page. It must not change the page any more once the signal is aborted. */
  show: (answer: Answer, signal: AbortSignal) => Promise<void>
  onStatus: (status: PreviewStatus, error?: unknown) => void
}

/** The time the API asked to wait, in milliseconds. */
function pause(error: unknown): number | null {
  return error instanceof ApiError && error.retryAfter !== null ? error.retryAfter * 1000 : null
}

/**
 * Keeps one preview in step with a form. Only the newest input counts: a new one ends the timer,
 * the request and the drawing of the one before at once.
 */
export function createLivePreview<Input, Answer>(options: LivePreviewOptions<Input, Answer>) {
  let current = new AbortController()
  let timer: ReturnType<typeof setTimeout> | undefined
  let last: { input: Input } | undefined

  function renew(): AbortSignal {
    current.abort()
    clearTimeout(timer)
    current = new AbortController()
    return current.signal
  }

  async function run(input: Input, signal: AbortSignal, retries: number) {
    try {
      const answer = await options.send(input, signal)
      if (signal.aborted) return
      await options.show(answer, signal)
      if (!signal.aborted) options.onStatus('live')
    } catch (error) {
      if (signal.aborted) return
      const wait = pause(error)
      if (wait === null || retries === 0) return options.onStatus('failed', error)
      options.onStatus('waiting')
      timer = setTimeout(() => void run(input, signal, retries - 1), wait)
    }
  }

  function update(input: Input, delay = previewDelay) {
    last = { input }
    const signal = renew()
    options.onStatus('updating')
    timer = setTimeout(() => void run(input, signal, maxRetries), delay)
  }

  return {
    update,
    /** The form holds nothing that can be printed. What is on the page stays. */
    incomplete() {
      last = undefined
      renew()
      options.onStatus('incomplete')
    },
    retry() {
      if (last) update(last.input, 0)
    },
    stop: () => void renew(),
  }
}
