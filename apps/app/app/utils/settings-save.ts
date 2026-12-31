// SPDX-License-Identifier: Elastic-2.0
import { ref } from 'vue'

// Each editor owns a queue. Capture the committed values before waiting for the previous write.
export function settingsQueue() {
  let tail = Promise.resolve()
  const pending = ref(0)
  function enqueue(write: () => Promise<void>) {
    pending.value++
    const next = tail.then(write).finally(() => {
      pending.value--
    })
    tail = next.catch(() => {})
    return next
  }
  return { pending, enqueue }
}
