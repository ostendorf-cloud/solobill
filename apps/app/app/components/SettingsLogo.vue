<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Business } from '@solobill/api-client'

// The logo on new documents. Owners set it, everybody else sees it.
const props = defineProps<{ business: Business }>()
const { t } = useI18n()
const notify = useNotify()
const { setLogo, removeLogo } = useMutations()
const { busy, failure, run } = useAction()
const businessId = props.business.id!

const manages = computed(() => canManage(props.business.role))
const store = useFileStoreQuery()
const { day } = useFormat()
const ready = computed(() => store.data.value?.state === 'ready')
const logo = useLogoQuery(businessId, () => props.business.logo_sha256, ready)
const id = useId()
const removing = ref(false)
const uploadError = computed(() => logoErrorKey(failure.value))
const tooLarge = ref(false)

// A stored logo cannot be deleted, so nothing is sent before the person has confirmed the file.
const input = useTemplateRef('input')
const chosen = shallowRef<File | null>(null)
const asking = ref(false)
const keptText = computed(() => {
  const value = store.data.value
  if (!value) return ''
  const kept = t('receipts.kept', { date: day(lastKeptDay(value.retain_until)) })
  return value.lock === 'none' ? `${kept} ${t('receipts.unlocked')}` : kept
})

// The input is emptied, so that the same file can be chosen again.
function reset() {
  const element = input.value?.$el as HTMLInputElement | undefined
  if (element) element.value = ''
}
watch(asking, (open) => {
  if (!open) reset()
})

function choose(file: File) {
  failure.value = null
  tooLarge.value = file.size > 5 * 1024 * 1024
  if (tooLarge.value) return reset()
  chosen.value = file
  asking.value = true
}

async function upload() {
  const file = chosen.value
  if (file && (await run(() => setLogo(businessId, file)))) notify.success(t('logo.saved'))
}

async function remove() {
  if (await run(() => removeLogo(businessId))) notify.success(t('logo.removed'))
}
</script>

<template>
  <CustomSettingsCard :title="t('logo.title')">
    <section class="flex flex-col gap-3">
      <p class="text-sm text-muted-foreground">{{ t('logo.text') }}</p>
      <FileStoreNotice :state="store.data.value?.state" />
      <UiAlert v-if="uploadError" variant="destructive" role="alert">
        <UiAlertDescription>{{ t(uploadError) }}</UiAlertDescription>
      </UiAlert>
      <ProblemAlert v-else :error="failure ?? logo.error.value ?? store.error.value" />
      <img
        v-if="business.logo_sha256 && logo.data.value"
        :src="logo.data.value"
        :alt="t('logo.alt', { name: business.legal_name })"
        class="max-h-16 max-w-60 self-start rounded border bg-white object-contain p-2"
      />
      <p v-else-if="!business.logo_sha256" class="text-sm">{{ t('logo.none') }}</p>
      <template v-if="manages">
        <UiField :data-invalid="tooLarge">
          <UiFieldLabel :for="`${id}-file`">
            {{ business.logo_sha256 ? t('logo.replace') : t('logo.choose') }}
          </UiFieldLabel>
          <FileInput
            :id="`${id}-file`"
            ref="input"
            accept=".png,.jpg,.jpeg,image/png,image/jpeg"
            :disabled="!ready || busy"
            :aria-invalid="tooLarge"
            :aria-describedby="`${id}-hint`"
            @choose="choose"
          />
          <UiFieldDescription :id="`${id}-hint`">{{ t('logo.hint') }}</UiFieldDescription>
          <UiFieldError v-if="tooLarge" :errors="[t('logo.tooLarge')]" />
        </UiField>
        <div v-if="business.logo_sha256">
          <UiButton variant="outline" class="max-md:h-11" :disabled="!ready || busy" @click="removing = true">
            {{ t('logo.remove') }}
          </UiButton>
        </div>
        <ConfirmDialog
          v-model:open="asking"
          :title="t('logo.confirmTitle', { name: chosen?.name ?? '' })"
          :description="keptText"
          :confirm-label="t('logo.upload')"
          :destructive="false"
          @confirm="upload"
        />
        <ConfirmDialog
          v-model:open="removing"
          :title="t('logo.removeTitle')"
          :description="t('logo.removeText')"
          :confirm-label="t('logo.remove')"
          @confirm="remove"
        />
      </template>
    </section>
  </CustomSettingsCard>
</template>
