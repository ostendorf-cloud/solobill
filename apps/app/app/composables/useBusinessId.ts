// SPDX-License-Identifier: Elastic-2.0

/** The business of the address, empty outside `/businesses/<id>`. */
export function useBusinessId() {
  const route = useRoute()
  return computed(() => String((route.params as Record<string, unknown>).businessId ?? ''))
}
