<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@solobill/api-client'
// The page of a document shows the message and the history in one. The panel shows one part of it,
// and that part loads at once.
const props = defineProps<{
  businessId: string
  kind: 'invoice' | 'quote'
  documentId: string
  part?: 'message' | 'history'
}>()
const emit = defineEmits<{ sent: [] }>()
const { t } = useI18n()
const { time } = useFormat()
const api = useDocumentMail(props.businessId, props.kind, props.documentId)
const { busy, failure, run } = useAction()
const message = ref<Schemas['MailPreview']>()
const history = ref<Schemas['MailHistory']>()
const last = computed(() => history.value?.items[0])
const confirm = ref(false)
const pending = ref<Schemas['MailSubmission']>()
const original = ref<string>()
const dirty = computed(() => !!pending.value || JSON.stringify(message.value) !== original.value)
const { open: leaving, leave } = useUnsavedGuard(dirty)
const needsCopy = computed(() => last.value?.state === 'accepted' || last.value?.state === 'unknown')
async function refresh() {
  const data = await api.history()
  history.value = data
  if (data.items.some((row) => row.id === pending.value?.id)) {
    pending.value = undefined
    original.value = JSON.stringify(message.value)
  }
  if (!pending.value) confirm.value = false
}
function open() {
  return run(async () => {
    await refresh()
    if (dirty.value) return
    const draft = await api.preview()
    if (last.value?.state === 'failed') {
      const { recipient, subject, body } = last.value
      Object.assign(draft, { recipient, subject, body })
    }
    message.value = draft
    original.value = JSON.stringify(draft)
  })
}
function more() {
  return run(async () => {
    if (!history.value) return
    const page = await api.history(history.value.next_cursor)
    history.value.items.push(...page.items)
    history.value.next_cursor = page.next_cursor
  })
}
function send() {
  return run(async () => {
    if (!message.value) return
    const { subject, body, recipient } = message.value
    pending.value ??= {
      id: mailAttemptId(),
      expected_latest_id: last.value?.id ?? null,
      subject,
      body,
      recipient,
      confirm_copy: confirm.value,
    }
    await api.submit(pending.value)
    await refresh()
    emit('sent')
  })
}
onMounted(() => {
  if (props.part === 'message') void open()
  if (props.part === 'history') void run(refresh)
})
</script>
<template>
  <section class="min-w-0 space-y-4 wrap-anywhere" :class="{ 'rounded-lg border p-4': part !== 'history' }">
    <UiButton
      v-if="!part"
      class="h-auto max-w-full whitespace-normal"
      :disabled="busy"
      variant="outline"
      @click="open"
      >{{ t('mail.open') }}</UiButton
    >
    <ProblemAlert :error="failure" />
    <p v-if="busy" role="status">{{ t('mail.wait') }}</p>
    <template v-if="history">
      <UiButton variant="ghost" :disabled="busy" @click="run(refresh)">{{ t('mail.refresh') }}</UiButton>
      <form v-if="message?.configured" class="space-y-3" @submit.prevent="send">
        <p>{{ t('mail.attachment') }} {{ message.attachment }}</p>
        <p v-if="message.bcc">{{ t('mail.bcc') }} {{ message.bcc }}</p>
        <fieldset class="min-w-0 space-y-3" :disabled="busy || !!pending">
          <TextField
            v-model="message.recipient"
            :label="t('mail.to')"
            type="email"
            required
            :maxlength="254"
          />
          <TextField v-model="message.subject" :label="t('mail.subject')" required :maxlength="200" />
          <TextField v-model="message.body" :label="t('mail.body')" required multiline :maxlength="10000" />
          <label v-if="needsCopy" class="block"
            ><input v-model="confirm" type="checkbox" /> {{ t('mail.confirm') }}</label
          >
        </fieldset>
        <p v-if="last?.state === 'unknown'" role="alert">{{ t('mail.unknown') }}</p>
        <UiButton
          type="submit"
          :disabled="busy || last?.state === 'sending' || (needsCopy && !confirm && !pending)"
          >{{
            pending ? t('mail.replay') : last?.state === 'failed' ? t('mail.retry') : t('mail.send')
          }}</UiButton
        >
        <UiButton
          v-if="pending"
          type="button"
          variant="outline"
          :disabled="busy"
          @click="
            run(async () => {
              await refresh()
              pending = undefined
              confirm = false
            })
          "
          >{{ t('mail.edit') }}</UiButton
        >
      </form>
      <p v-else-if="message">{{ t('mail.unavailable') }}</p>
      <p v-if="part === 'message' && last" role="status">
        {{ time(last.created_at) }} · {{ t(mailKeys[last.state]) }}
        {{ last.failure ? t(mailKeys[last.failure]) : '' }}
      </p>
      <template v-if="part !== 'message'">
        <h2 class="font-semibold">{{ t('mail.history') }}</h2>
        <p v-if="!history.items.length">{{ t('mail.empty') }}</p>
        <article v-for="row in history.items" :key="row.id" class="border-t py-2">
          <p role="status">
            {{ time(row.created_at) }} · {{ t(mailKeys[row.state]) }}
            {{ row.failure ? t(mailKeys[row.failure]) : '' }}
          </p>
          <p>{{ t('mail.actor') }} {{ row.actor_id }}</p>
          <p>{{ t('mail.to') }} {{ row.recipient }}</p>
          <p v-if="row.bcc">{{ t('mail.bcc') }} {{ row.bcc }}</p>
          <strong>{{ row.subject }}</strong>
          <p class="whitespace-pre-wrap">{{ row.body }}</p>
          <p>{{ t('mail.expires') }} {{ time(row.expires_at) }}</p>
        </article>
        <UiButton v-if="history.next_cursor" :disabled="busy" @click="more">{{ t('mail.more') }}</UiButton>
      </template>
    </template>
    <ConfirmDialog
      v-model:open="leaving"
      :title="t('unsaved.title')"
      :description="t('unsaved.text')"
      :confirm-label="t('unsaved.leave')"
      @confirm="leave"
    />
  </section>
</template>
