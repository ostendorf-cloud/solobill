<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { FileStore } from '@solobill/api-client'

// Uploads a receipt. A stored file cannot be removed, so the person confirms that before.
const props = defineProps<{ businessId: string; store: FileStore; initial?: File }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ uploaded: [receiptId: string] }>()
const { t } = useI18n()
const { day } = useFormat()
const { uploadReceipt } = useMutations()
const { busy, failure, run } = useAction()

const file = shallowRef<File | null>(null)
const confirmed = ref(false)
const errors = ref<{ file?: string; confirmed?: string }>({})
const id = useId()
const until = computed(() => day(lastKeptDay(props.store.retain_until)))

watch(open, (value) => {
  if (!value) return
  file.value = props.initial ?? null
  confirmed.value = false
  errors.value = {}
  failure.value = null
})

function drop(event: DragEvent) {
  const chosen = event.dataTransfer?.files[0]
  if (chosen && !busy.value) choose(chosen)
}
function choose(chosen: File) {
  file.value = chosen
  confirmed.value = false
}
async function submit() {
  errors.value = {}
  if (!file.value) errors.value.file = messageKey('form.required')
  else if (file.value.size > 10 * 1024 * 1024) errors.value.file = messageKey('receipts.tooLarge')
  if (!confirmed.value) errors.value.confirmed = messageKey('receipts.confirmRequired')
  if (errors.value.file || errors.value.confirmed || !file.value) return
  const chosen = file.value
  let receiptId = ''
  if (!(await run(async () => (receiptId = (await uploadReceipt(props.businessId, chosen)).id)))) return
  open.value = false
  emit('uploaded', receiptId)
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('receipts.upload')"
    :description="t('receipts.uploadText')"
    :submit-label="t('receipts.upload')"
    :failure="failure"
    :busy="busy"
    @submit="submit"
  >
    <UiField :data-invalid="!!errors.file" @dragover.prevent @drop.prevent="drop">
      <UiFieldLabel :for="`${id}-file`">{{ t('fields.file') }}</UiFieldLabel>
      <FileInput
        :id="`${id}-file`"
        accept=".pdf,.jpg,.jpeg,.png,.xml,application/pdf,image/jpeg,image/png,application/xml,text/xml"
        :aria-invalid="!!errors.file"
        :aria-describedby="errors.file ? `${id}-hint ${id}-error` : `${id}-hint`"
        @choose="choose"
      />
      <UiFieldDescription :id="`${id}-hint`">{{ t('receipts.fileHint') }}</UiFieldDescription>
      <UiFieldError v-if="errors.file" :id="`${id}-error`" :errors="[t(errors.file)]" />
    </UiField>
    <p v-if="file" class="break-all">{{ file.name }}</p>
    <DocumentViewer v-if="file && file.size <= 10 * 1024 * 1024" :file="file" />
    <p class="text-sm">{{ t('receipts.kept', { date: until }) }}</p>
    <p v-if="store.lock === 'none'" class="text-sm">{{ t('receipts.unlocked') }}</p>
    <div class="flex flex-col gap-1">
      <label class="flex min-h-11 items-center gap-3 text-sm">
        <input
          v-model="confirmed"
          type="checkbox"
          class="size-5 shrink-0 accent-primary"
          :aria-invalid="!!errors.confirmed"
          :aria-describedby="errors.confirmed ? `${id}-confirm` : undefined"
        />
        {{ t('receipts.confirm') }}
      </label>
      <p v-if="errors.confirmed" :id="`${id}-confirm`" role="alert" class="text-sm text-destructive">
        {{ t(errors.confirmed) }}
      </p>
    </div>
  </FormDialog>
</template>
