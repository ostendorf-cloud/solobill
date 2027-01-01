<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { accountPath } from '#ui/account-page'
const { t } = useI18n()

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
    variant="sidebar"
    :account-id="session.me?.id ?? ''"
    :name="name"
    :picture-url="session.identity.pictureUrl"
    :account-navigation="{
      accountTo: localePath(accountPath),
      settingsTo: localePath(`/businesses/${businessId}/settings`),
      label: t('userMenu.account'),
      accountDescription: t('userMenu.accountText'),
      settingsDescription: t('userMenu.settingsText'),
    }"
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
  />
</template>
