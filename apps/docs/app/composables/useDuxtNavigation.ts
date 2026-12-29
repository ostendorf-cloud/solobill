// SPDX-License-Identifier: Elastic-2.0

import { useDuxtNavigation as useLayerDuxtNavigation } from '@duxt/composables/useDuxtNavigation'

// @kirchdev/duxt 0.29.0 updates `duxt-navigation-source` in a default-flush `watchEffect`, while
// Nuxt's `useAsyncData` watches its reactive key with `flush: 'sync'` and invokes the handler at
// once. On a client-side language switch the handler can therefore read the previous locale's
// collections and store their titles under the new cache key. Keeping the shared state in step
// with `flush: 'sync'` before calling the layer composable ensures the handler sees the new locale
// when the key changes.
export function useDuxtNavigation() {
  const duxt = useDuxtConfig()
  const { collection, baseCollection, source: served, fallbacks } = useDuxtCollection()
  const { locale } = useI18n()
  const localePath = useLocalePath()
  const localePrefix = computed(() => localePath('/').replace(/\/$/, ''))

  const translations = computed(() => {
    const names = titleSources(
      [served.value, ...fallbacks.value].filter((entry) => entry != null),
      locale.value,
    ).map((entry) => entry.collection)
    return names.length ? names : [collection.value]
  })
  const otherScript = computed(() => {
    const original = [served.value, ...fallbacks.value].find(
      (entry) => entry?.collection === baseCollection.value,
    )?.locale
    return !!original && otherChineseScript(original, locale.value)
  })

  const current = () => ({
    base: baseCollection.value,
    translations: translations.value,
    otherScript: otherScript.value,
    prefix: served.value?.prefix ?? '',
    localePrefix: localePrefix.value,
    decisionLog: duxt.decisionLog,
  })
  const source = useState('duxt-navigation-source', current)

  watchEffect(
    () => {
      source.value = current()
    },
    { flush: 'sync' },
  )

  return useLayerDuxtNavigation()
}
