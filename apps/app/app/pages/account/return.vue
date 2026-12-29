<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { takeProviderReturn } from '#ui/accounts'

// The one address the server sends the browser to after the provider, so it has no language in it.
// It redeems what the provider sent once, before anything else asks for the session.
definePageMeta({ i18n: false, layout: 'blank' })
const { $accounts, $startLocale } = useNuxtApp()
const { t, locale, locales, setLocaleCookie, loadLocaleMessages } = useI18n()
useSessionStore().clear()
const stored = locales.value.find((item) => item.code === $startLocale)?.code
if (stored && stored !== locale.value) {
  await loadLocaleMessages(stored)
  locale.value = stored
  setLocaleCookie(stored)
}
const handoff = await takeProviderReturn(useRouter(), $accounts)
const localePath = useLocalePath()
useHead({ title: () => t('account.return.title') })
</script>

<template>
  <section class="flex flex-col gap-6">
    <h1 tabindex="-1" class="text-xl font-semibold outline-none">{{ t('account.return.title') }}</h1>
    <AccountPanel v-if="handoff" mode="return" :handoff="handoff" />
    <template v-else>
      <p>{{ t('account.return.none') }}</p>
      <NuxtLink :to="localePath('/')" class="self-start underline">{{
        t('account.return.toStart')
      }}</NuxtLink>
    </template>
  </section>
</template>
