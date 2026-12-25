// SPDX-License-Identifier: Elastic-2.0

export type ViewStatus = 'loading' | 'error' | 'empty' | 'content'

/**
 * Picks one of the four states of a view. A failed refresh keeps the content that is there: the
 * view stays content and the frame shows the error.
 */
export function pickViewStatus(status: 'pending' | 'error' | 'success', count: number): ViewStatus {
  if (status === 'pending') return 'loading'
  if (count > 0) return 'content'
  return status === 'error' ? 'error' : 'empty'
}

export function useViewState(
  query: { status: Ref<'pending' | 'error' | 'success'> },
  count: MaybeRefOrGetter<number>,
) {
  return computed(() => pickViewStatus(query.status.value, toValue(count)))
}

type Loadable = { status: Ref<'pending' | 'error' | 'success'>; error: Ref<unknown>; refetch: () => unknown }

/** The state of a view that needs several reads: it is content only when all of them have data. */
export function useCombinedState(...queries: Loadable[]) {
  const status = computed<ViewStatus>(() => {
    if (queries.some((query) => query.status.value === 'pending')) return 'loading'
    return queries.some((query) => query.status.value === 'error') ? 'error' : 'content'
  })
  const error = computed(() => queries.find((query) => query.error.value)?.error.value ?? null)
  const retry = () => queries.forEach((query) => void query.refetch())
  return { status, error, retry }
}
