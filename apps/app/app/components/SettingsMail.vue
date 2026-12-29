<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@solobill/api-client'
const { t } = useI18n()
const api = useMailSettings(useBusinessId().value)
const { busy, failure, run } = useAction()
const settings = ref<Schemas['MailSettings']>()
const password = ref('')
const result = ref<Schemas['MailResult']>()
const kind = ref<'invoice' | 'quote'>('invoice')
const locale = ref<'de-DE' | 'en-US'>('de-DE')
const template = ref<Schemas['MailTemplate']>()
const sample = ref<Schemas['MailTemplate']>()
const saved = ref(false)
const startTLS = 'STARTTLS'
const languages = ['de-DE', 'en-US']
const tokens = computed(
  () => '{customer} {number} {amount} ' + (kind.value === 'invoice' ? '{due_date}' : '{valid_until}'),
)
const fields = ['host', 'username', 'sender_name', 'sender', 'reply_to', 'bcc'] as const
const original = ref<string>()
const drafts = reactive(new Map<string, Schemas['MailTemplate']>())
const originals = reactive(new Map<string, string>())
const key = computed(() => kind.value + locale.value)
const hasChanges = computed(
  () =>
    !!password.value ||
    JSON.stringify(settings.value) !== original.value ||
    [...drafts].some(([k, v]) => JSON.stringify(v) !== originals.get(k)),
)
const changed = defineModel<boolean>('dirty')
watchEffect(() => {
  changed.value = hasChanges.value
})
onUnmounted(() => {
  changed.value = false
})
async function loadTemplate() {
  sample.value = undefined
  template.value = drafts.get(key.value)
  if (template.value) return
  const data = await api.template(kind.value, locale.value).get()
  originals.set(key.value, JSON.stringify(data))
  drafts.set(key.value, data)
  template.value = data
}
function load() {
  return run(async () => {
    if (!settings.value) {
      settings.value = await api.get()
      original.value = JSON.stringify(settings.value)
    }
    await loadTemplate()
  })
}
function save() {
  return run(async () => {
    if (!settings.value) return
    const { host, username, sender_name, sender, reply_to, bcc, port, encryption } = settings.value
    result.value = undefined
    settings.value = await api.save({
      host,
      username,
      sender_name,
      sender,
      reply_to,
      bcc,
      port,
      encryption,
      ...(password.value ? { password: password.value } : {}),
    })
    original.value = JSON.stringify(settings.value)
    password.value = ''
    saved.value = true
  })
}
function test() {
  return run(async () => {
    result.value = await api.test()
  })
}
function edit(preview: boolean) {
  return run(async () => {
    if (!template.value) return
    const current = api.template(kind.value, locale.value)
    if (preview) sample.value = await current.preview(template.value)
    else {
      template.value = await current.save(template.value)
      drafts.set(key.value, template.value)
      originals.set(key.value, JSON.stringify(template.value))
      saved.value = true
    }
  })
}
onMounted(load)
</script>
<template>
  <CustomSettingsCard :title="t('mail.title')">
    <section class="space-y-5" @input="saved = false">
      <ProblemAlert :error="failure" />
      <UiButton v-if="failure" :disabled="busy" @click="load">{{ t('mail.reload') }}</UiButton>
      <p v-if="busy" role="status">{{ t('mail.wait') }}</p>
      <p v-if="saved" role="status">{{ t('mail.saved') }}</p>
      <template v-if="settings">
        <p v-if="!settings.enabled">{{ t('mail.disabled') }}</p>
        <form v-else @submit.prevent="save">
          <fieldset class="min-w-0 space-y-3" :disabled="busy">
            <TextField
              v-for="field in fields"
              :key="field"
              v-model="settings[field]"
              :label="t(mailKeys[field])"
              :required="['host', 'username', 'sender'].includes(field)"
            />
            <label class="block"
              >{{ t('mail.port') }}
              <input
                v-model.number="settings.port"
                class="rounded border p-2"
                type="number"
                min="1"
                max="65535"
                required
            /></label>
            <label class="block"
              >{{ t('mail.encryption') }}
              <select v-model="settings.encryption" class="rounded border p-2">
                <option value="starttls">{{ startTLS }}</option>
                <option value="tls">{{ t('mail.implicit') }}</option>
              </select></label
            >
            <TextField
              v-model="password"
              :label="t('mail.password')"
              type="password"
              :required="!settings.configured"
              :hint="settings.configured ? t('mail.keep') : undefined"
            />
            <p>{{ t('mail.archive') }}</p>
            <UiButton type="submit">{{ t('mail.save') }}</UiButton>
            <UiButton type="button" variant="outline" :disabled="!settings.configured" @click="test">{{
              t('mail.test')
            }}</UiButton>
            <p v-if="result" role="status">
              {{ t(mailKeys[result.state]) }} {{ result.failure ? t(mailKeys[result.failure]) : '' }}
            </p>
          </fieldset>
        </form>
        <form @submit.prevent="edit(false)">
          <fieldset class="min-w-0 space-y-3" :disabled="busy">
            <legend class="font-semibold">{{ t('mail.templates') }}</legend>
            <label class="block"
              >{{ t('mail.kind') }}
              <select v-model="kind" class="rounded border p-2" @change="run(loadTemplate)">
                <option value="invoice">{{ t('mail.invoice') }}</option>
                <option value="quote">{{ t('mail.quote') }}</option>
              </select></label
            >
            <label class="block"
              >{{ t('mail.locale') }}
              <select v-model="locale" class="rounded border p-2" @change="run(loadTemplate)">
                <option v-for="language in languages" :key="language">{{ language }}</option>
              </select></label
            >
            <template v-if="template">
              <p>
                {{ t('mail.tokens') }}
                <code>{{ tokens }}</code>
              </p>
              <TextField v-model="template.subject" :label="t('mail.subject')" required :maxlength="200" />
              <TextField
                v-model="template.body"
                :label="t('mail.body')"
                multiline
                required
                :maxlength="10000"
              />
              <UiButton type="submit">{{ t('mail.saveTemplate') }}</UiButton>
              <UiButton type="button" variant="outline" @click="edit(true)">{{ t('mail.preview') }}</UiButton>
              <div v-if="sample" role="status" class="whitespace-pre-wrap wrap-anywhere">
                <strong>{{ sample.subject }}</strong>
                <p>{{ sample.body }}</p>
              </div>
            </template>
          </fieldset>
        </form>
      </template>
    </section>
  </CustomSettingsCard>
</template>
