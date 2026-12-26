<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Copy } from '@lucide/vue'
import type { BankApplicationSetup } from '@solobill/api-client'

// The application at Enable Banking: the steps that lead to one, or the one that is stored. The
// private key is read in the browser, sent once and never kept or shown.
const props = defineProps<{ businessId: string; setup: BankApplicationSetup; manages: boolean }>()
const { t } = useI18n()
const { time } = useFormat()
const notify = useNotify()
const { addBankApplication, removeBankApplication } = useMutations()
const { busy, failure, run } = useAction()

const applicationId = ref('')
const privateKey = ref('')
const idError = ref<string>()
const keyError = ref<string>()
const form = ref<HTMLFormElement>()
const id = useId()

async function choose(file: File) {
  privateKey.value = ''
  keyError.value = undefined
  const text = file.size > maxKeyLength ? '' : await file.text()
  if (looksLikePrivateKey(text)) privateKey.value = text
  else keyError.value = messageKey('bankConnection.application.keyInvalid')
}

async function save() {
  idError.value = applicationId.value.trim() ? undefined : messageKey('form.required')
  if (!privateKey.value) keyError.value ??= messageKey('form.required')
  if (idError.value || keyError.value) {
    void nextTick(() => form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus())
    return
  }
  const input = { application_id: applicationId.value.trim(), private_key: privateKey.value }
  if (!(await run(() => addBankApplication(props.businessId, input)))) return
  applicationId.value = ''
  privateKey.value = ''
  notify.success(t('bankConnection.application.saved'))
}

async function copy() {
  try {
    await navigator.clipboard.writeText(props.setup.redirect_url)
    notify.success(t('bankConnection.application.copied'))
  } catch {
    // Without access to the clipboard the address can still be selected.
    notify.success(t('bankConnection.application.copyByHand'))
  }
}

const removing = ref(false)
async function remove() {
  if (await run(() => removeBankApplication(props.businessId)))
    notify.success(t('bankConnection.application.removed'))
}
</script>

<template>
  <section class="flex max-w-2xl min-w-0 flex-col gap-4" :aria-labelledby="`${id}-title`">
    <h2 :id="`${id}-title`" class="font-semibold">{{ t('bankConnection.application.title') }}</h2>
    <p class="text-sm text-muted-foreground">{{ t('bankConnection.application.text') }}</p>

    <p v-if="!setup.application && !manages" class="text-sm">{{ t('bankConnection.application.none') }}</p>
    <template v-else>
      <dl v-if="setup.application" class="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[9rem_1fr]">
        <dt class="text-muted-foreground">{{ t('bankConnection.application.id') }}</dt>
        <dd class="break-all">{{ setup.application.application_id }}</dd>
        <dt class="text-muted-foreground">{{ t('bankConnection.application.added') }}</dt>
        <dd>{{ time(setup.application.created_at) }}</dd>
      </dl>
      <p v-else class="text-sm">
        {{ t('bankConnection.application.steps') }}
        <a
          href="https://enablebanking.com/"
          target="_blank"
          rel="noopener noreferrer"
          class="inline-block py-1 underline underline-offset-4"
          >{{ t('bankConnection.application.site') }}</a
        >
      </p>
      <div class="flex flex-col gap-1">
        <span :id="`${id}-redirect`" class="text-sm font-medium">{{
          t('bankConnection.application.redirect')
        }}</span>
        <div class="flex flex-wrap items-center gap-2">
          <code
            class="min-w-0 rounded-md border bg-muted px-3 py-2 text-sm break-all"
            :aria-labelledby="`${id}-redirect`"
            >{{ setup.redirect_url }}</code
          >
          <UiButton variant="outline" class="max-md:h-11" @click="copy">
            <Copy aria-hidden="true" />
            {{ t('bankConnection.application.copy') }}
          </UiButton>
        </div>
      </div>
      <ProblemAlert :error="failure" />
      <div v-if="setup.application && manages">
        <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="removing = true">
          {{ t('bankConnection.application.remove') }}
        </UiButton>
      </div>
      <form
        v-else-if="!setup.application"
        ref="form"
        novalidate
        class="flex flex-col items-start gap-4"
        @submit.prevent="save"
      >
        <TextField
          v-model="applicationId"
          :label="t('bankConnection.application.id')"
          :error="idError"
          :maxlength="100"
          required
        />
        <UiField :data-invalid="!!keyError">
          <UiFieldLabel :for="`${id}-key`">{{ t('bankConnection.application.key') }}</UiFieldLabel>
          <FileInput
            :id="`${id}-key`"
            accept=".pem,.key"
            :aria-invalid="!!keyError"
            :aria-describedby="keyError ? `${id}-hint ${id}-error` : `${id}-hint`"
            @choose="choose"
          />
          <UiFieldDescription :id="`${id}-hint`">{{
            t('bankConnection.application.keyHint')
          }}</UiFieldDescription>
          <UiFieldError v-if="keyError" :id="`${id}-error`" :errors="[t(keyError)]" />
        </UiField>
        <UiButton type="submit" class="max-md:h-11" :disabled="busy">
          {{ t('bankConnection.application.save') }}
        </UiButton>
      </form>
    </template>

    <ConfirmDialog
      v-model:open="removing"
      :title="t('bankConnection.application.removeTitle')"
      :description="t('bankConnection.application.removeText')"
      :confirm-label="t('bankConnection.application.remove')"
      @confirm="remove"
    />
  </section>
</template>
