// SPDX-License-Identifier: Elastic-2.0

/** Provider and mail links have no locale in the path. */
export async function useAccountLocale() {
  const { $startLocale } = useNuxtApp()
  const { locale, locales, setLocaleCookie, loadLocaleMessages } = useI18n()
  const stored = locales.value.find((item) => item.code === $startLocale)?.code
  const language = stored ?? (navigator.language.startsWith('de') ? 'de-DE' : 'en-US')
  if (language !== locale.value) {
    await loadLocaleMessages(language)
    locale.value = language
    setLocaleCookie(language)
  }
}
