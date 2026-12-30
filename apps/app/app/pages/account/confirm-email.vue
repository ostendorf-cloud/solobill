<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { takeMailLink, type MailLink } from '#ui/accounts'
import { operations } from '#ui/accounts/operations'

definePageMeta({ i18n: false, layout: 'blank' })
const { $accounts } = useNuxtApp()
const { t } = useI18n()
const labels = useAccountLabels()
const router = useRouter()
const route = useRoute()
const link = shallowRef<MailLink>()
const ready = ref(false)
const done = ref(false)
const { busy, failure, run } = useAction()
const controller = new AbortController()
onScopeDispose(() => controller.abort())
await useAccountLocale()
useHead({ title: () => labels.value.confirmEmail })
async function readLink() {
  ready.value = false
  done.value = false
  link.value = await takeMailLink(router, 'confirmEmail')
  ready.value = true
}
onMounted(readLink)
watch(
  () => route.hash,
  (hash) => {
    if (hash) void readLink()
  },
)
async function confirm() {
  if (!link.value) return
  const api = operations($accounts, controller.signal)
  await api.run({ action: 'confirmEmail' }, {}, {}, link.value.token)
  link.value = undefined
  done.value = true
}
</script>

<template>
  <CustomPageFrame kind="reading">
    <section v-if="ready" class="space-y-4">
      <h1 class="text-xl font-semibold">{{ labels.confirmEmail }}</h1>
      <p v-if="done" role="status">{{ labels.success }}</p>
      <UiButton v-else-if="link" :disabled="busy" @click="run(confirm)">{{ labels.confirmEmail }}</UiButton>
      <p v-else>{{ t('account.deletion.invalid') }}</p>
      <ProblemAlert :error="failure" />
    </section>
  </CustomPageFrame>
</template>
