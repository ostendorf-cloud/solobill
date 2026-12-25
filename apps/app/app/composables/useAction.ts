// SPDX-License-Identifier: Elastic-2.0

/** Runs one write at a time and keeps what went wrong, so that the view can show it. */
export function useAction() {
  const busy = ref(false)
  const failure = shallowRef<unknown>(null)

  /** Returns true when the task succeeded. */
  async function run(task: () => Promise<unknown>): Promise<boolean> {
    if (busy.value) return false
    busy.value = true
    failure.value = null
    try {
      await task()
      return true
    } catch (error) {
      failure.value = error
      return false
    } finally {
      busy.value = false
    }
  }

  return { busy, failure, run }
}
