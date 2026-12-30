<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const props = defineProps<{ businessId: string; editable: boolean }>()
const link = defineModel<string>({ required: true })
const metadata = useReceiptQuery(props.businessId, link)
const { t } = useI18n()
const choosing = ref(false)
const uploading = ref(false)
const dropped = shallowRef<File>()
const store = useFileStoreQuery()
const ready = computed(() => store.data.value?.state === 'ready')
function upload(file?: File) {
  if (!ready.value) return
  dropped.value = file
  uploading.value = true
}
</script>
<template>
  <div class="flex flex-col gap-3">
    <p v-if="link && metadata.data.value" class="break-all">{{ metadata.data.value.name }}</p>
    <DocumentViewer v-if="link" :business-id="businessId" :receipt-id="link" />
    <template v-if="editable">
      <div
        v-if="ready"
        class="rounded-lg border border-dashed bg-muted/40 p-4"
        @dragover.prevent
        @drop.prevent="upload($event.dataTransfer?.files[0])"
      >
        <label class="flex flex-col gap-2"
          >{{ t('receipts.upload')
          }}<FileInput :key="String(uploading)" accept=".pdf,.jpg,.jpeg,.png,.xml" @choose="upload"
        /></label>
        <p class="mt-2 text-sm text-muted-foreground">{{ t('viewer.keep') }}</p>
      </div>
      <FileStoreNotice v-else :state="store.data.value?.state" />
      <div class="flex flex-wrap gap-2">
        <UiButton
          v-if="ready"
          class="max-md:min-h-11 h-auto max-w-full whitespace-normal"
          variant="outline"
          @click="choosing = true"
          >{{ link ? t('viewer.replace') : t('viewer.choose') }}</UiButton
        >
        <UiButton
          v-if="link"
          class="max-md:min-h-11 h-auto max-w-full whitespace-normal"
          variant="outline"
          @click="link = ''"
          >{{ t('viewer.remove') }}</UiButton
        >
      </div>
      <ReceiptChooseDialog
        v-model:open="choosing"
        :business-id="businessId"
        :ready="ready"
        @chosen="link = $event"
        @upload="upload()"
      />
      <ReceiptUploadDialog
        v-if="store.data.value"
        v-model:open="uploading"
        :initial="dropped"
        :business-id="businessId"
        :store="store.data.value"
        @uploaded="link = $event"
      />
    </template>
  </div>
</template>
