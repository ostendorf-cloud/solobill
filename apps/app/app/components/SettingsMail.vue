<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { settingsQueue } from '../utils/settings-save'
import type { Schemas } from '@solobill/api-client'
const { t } = useI18n()
provide('settingsRows', true)
const api = useMailSettings(useBusinessId().value)
const { busy, failure, run } = useAction()
const relay = useAction()
const templateFailures = shallowReactive(new Map<string, unknown>())
const { enqueue, pending } = settingsQueue()
const settings = ref<Schemas['MailSettings']>()
let revision = 0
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
const portId = useId()
const encryptionId = useId()
const kindId = useId()
const localeId = useId()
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
  changed.value = hasChanges.value || pending.value > 0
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
  template.value = drafts.get(key.value)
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
  if (!settings.value) return
  const draft = { ...settings.value }
  const secret = password.value
  const current = ++revision
  if (!Number.isInteger(draft.port) || draft.port < 1 || draft.port > 65535) {
    const port = document.getElementById(portId)
    if (port instanceof HTMLInputElement) port.reportValidity()
    return
  }
  const { host, username, sender_name, sender, reply_to, bcc, port, encryption } = draft
  result.value = undefined
  return enqueue(async () => {
    await relay.run(async () => {
      const next = await api.save({
        host,
        username,
        sender_name,
        sender,
        reply_to,
        bcc,
        port,
        encryption,
        ...(secret ? { password: secret } : {}),
      })
      original.value = JSON.stringify(next)
      const live = settings.value
      if (
        live &&
        live.port === port &&
        live.encryption === encryption &&
        fields.every((field) => live[field] === draft[field])
      ) {
        if (current === revision && password.value === secret) password.value = ''
        settings.value = next
      } else if (settings.value) settings.value.configured = next.configured
      saved.value = true
    })
  })
}
function test() {
  return run(async () => {
    result.value = await api.test()
  })
}
function edit(preview: boolean) {
  if (!template.value) return
  const id = key.value
  const current = api.template(kind.value, locale.value)
  const draft = { ...template.value }
  if (preview)
    return run(async () => {
      sample.value = await current.preview(draft)
    })
  return enqueue(async () => {
    try {
      const next = await current.save(draft)
      originals.set(id, JSON.stringify(next))
      if (JSON.stringify(drafts.get(id)) === JSON.stringify(draft)) {
        drafts.set(id, next)
        if (key.value === id) template.value = drafts.get(id)
      }
      saved.value = true
      templateFailures.delete(id)
    } catch (error) {
      templateFailures.set(id, error)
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
      <p v-if="saved && !hasChanges && !pending" role="status">{{ t('mail.saved') }}</p>
      <template v-if="settings">
        <p v-if="!settings.enabled">{{ t('mail.disabled') }}</p>
        <form v-else @submit.prevent="save" @change="save">
          <fieldset class="min-w-0 space-y-3" :disabled="busy">
            <TextField
              v-for="field in fields"
              :key="field"
              v-model="settings[field]"
              :label="t(mailKeys[field])"
              :required="['host', 'username', 'sender'].includes(field)"
            />
            <CustomSettingsRow>
              <label :for="portId">{{ t('mail.port') }}</label>
              <template #control
                ><input
                  :id="portId"
                  v-model.number="settings.port"
                  class="max-w-full rounded border p-2"
                  type="number"
                  min="1"
                  max="65535"
                  required
              /></template>
            </CustomSettingsRow>
            <CustomSettingsRow>
              <label :for="encryptionId">{{ t('mail.encryption') }}</label>
              <template #control
                ><select
                  :id="encryptionId"
                  v-model="settings.encryption"
                  class="max-w-full rounded border p-2"
                >
                  <option value="starttls">{{ startTLS }}</option>
                  <option value="tls">{{ t('mail.implicit') }}</option>
                </select></template
              >
            </CustomSettingsRow>
            <TextField
              v-model="password"
              :label="t('mail.password')"
              type="password"
              :required="!settings.configured"
              :hint="settings.configured ? t('mail.keep') : undefined"
            />
            <p>{{ t('mail.archive') }}</p>
            <ProblemAlert :error="relay.failure.value" />
            <UiButton v-if="relay.failure.value" type="submit">{{ t('states.retry') }}</UiButton>
            <UiButton
              type="button"
              variant="outline"
              :disabled="!settings.configured || pending > 0"
              @click="test"
              >{{ t('mail.test') }}</UiButton
            >
            <p v-if="result" role="status">
              {{ t(mailKeys[result.state]) }} {{ result.failure ? t(mailKeys[result.failure]) : '' }}
            </p>
          </fieldset>
        </form>
        <form @submit.prevent="edit(false)">
          <fieldset class="min-w-0 space-y-3" :disabled="busy">
            <legend class="font-semibold">{{ t('mail.templates') }}</legend>
            <CustomSettingsRow>
              <label :for="kindId">{{ t('mail.kind') }}</label>
              <template #control
                ><select
                  :id="kindId"
                  v-model="kind"
                  class="max-w-full rounded border p-2"
                  @change="run(loadTemplate)"
                >
                  <option value="invoice">{{ t('mail.invoice') }}</option>
                  <option value="quote">{{ t('mail.quote') }}</option>
                </select></template
              >
            </CustomSettingsRow>
            <CustomSettingsRow>
              <label :for="localeId">{{ t('mail.locale') }}</label>
              <template #control
                ><select
                  :id="localeId"
                  v-model="locale"
                  class="max-w-full rounded border p-2"
                  @change="run(loadTemplate)"
                >
                  <option v-for="language in languages" :key="language">{{ language }}</option>
                </select></template
              >
            </CustomSettingsRow>
            <template v-if="template">
              <p>
                {{ t('mail.tokens') }}
                <code>{{ tokens }}</code>
              </p>
              <TextField
                v-model="template.subject"
                :label="t('mail.subject')"
                required
                :maxlength="200"
                @change="edit(false)"
              />
              <TextField
                v-model="template.body"
                :label="t('mail.body')"
                multiline
                required
                :maxlength="10000"
                @change="edit(false)"
              />
              <ProblemAlert :error="templateFailures.get(key)" />
              <UiButton v-if="templateFailures.get(key)" type="submit">{{ t('states.retry') }}</UiButton>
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
