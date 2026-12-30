<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { takeMailLink, type MailLink } from '#ui/accounts'

definePageMeta({ i18n: false, layout: 'blank' })
const { $accounts } = useNuxtApp()
const { t } = useI18n()
const session = useSessionStore()
const labels = useAccountLabels()
const router = useRouter()
const route = useRoute()
const link = shallowRef<MailLink>()
const ready = ref(false)
await useAccountLocale()
useHead({ title: () => labels.value.accountDeletion.question })
async function readLink() {
  ready.value = false
  link.value = await takeMailLink(router, 'deletion')
  ready.value = true
}
onMounted(readLink)
watch(
  () => route.hash,
  (hash) => {
    if (hash) void readLink()
  },
)
async function deleted() {
  const response = await fetch('/v1/sessions/current', { cache: 'no-store' })
  if (response.status === 401) {
    session.clear()
    await session.forgetDevice()
  }
}
</script>

<template>
  <CustomPageFrame kind="reading">
    <CustomAccountDeletionPage
      v-if="ready"
      :config="$accounts"
      :labels="labels"
      :link="link"
      :consequences="t('account.deletion.consequences') + ' ' + t('account.deletion.link')"
      @deleted="deleted"
    />
  </CustomPageFrame>
</template>
