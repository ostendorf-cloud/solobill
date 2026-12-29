<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleUser } from '@lucide/vue'
const { t } = useI18n()
const { languages, language } = useAppearance()
const session = useSessionStore()
const localePath = useLocalePath()
const businessId = useBusinessId()
const notify = useNotify()

const name = computed(() => session.identity.displayName || session.me?.email || '')

async function signOut() {
  try {
    await session.signOut()
    await navigateTo(localePath('/sign-in'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <CustomUserMenu
    v-model="language"
    variant="sidebar"
    :locales="languages"
    :account-id="session.me?.id ?? ''"
    :name="name"
    :picture-url="session.identity.pictureUrl"
    :settings-to="localePath(`/businesses/${businessId}/settings`)"
    :labels="{
      menu: t('userMenu.label'),
      language: t('preferences.language'),
      theme: t('preferences.theme'),
      light: t('theme.light'),
      dark: t('theme.dark'),
      system: t('theme.system'),
      settings: t('nav.settings'),
      signOut: t('userMenu.signOut'),
    }"
    @sign-out="signOut"
  >
    <UiDropdownMenuItem as-child>
      <NuxtLink :to="localePath('/account')"><CircleUser />{{ t('userMenu.account') }}</NuxtLink>
    </UiDropdownMenuItem>
  </CustomUserMenu>
</template>
