<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { takeProviderReturn } from '#ui/accounts'

// The one address the server sends the browser to after the provider, so it has no language in it.
// It redeems what the provider sent once, before anything else asks for the session.
definePageMeta({ i18n: false, layout: 'blank' })
const { $accounts } = useNuxtApp()
const { t } = useI18n()
useSessionStore().clear()
await useAccountLocale()
const handoff = await takeProviderReturn(useRouter(), $accounts)
const localePath = useLocalePath()
useHead({ title: () => t('account.return.title') })
if (!handoff) await navigateTo(localePath('/'), { replace: true })
</script>

<template>
  <CustomPageFrame kind="reading">
    <AccountPanel v-if="handoff" mode="return" :handoff="handoff" />
  </CustomPageFrame>
</template>
