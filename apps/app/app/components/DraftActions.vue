<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { EInvoiceFormats } from '@solobill/api-client'

// The frame of the form of a draft: its two buttons beside the title, what went wrong, the fields on
// the left and the live preview on the right. A narrow window shows one of both at a time. The form
// stays on the page behind the preview, so nothing typed is lost.
const props = defineProps<{
  businessId: string
  form: DraftControls
  draft: 'invoices' | 'quotes'
  customerId: string
  /** What an invoice can be issued as. A quote has none. */
  formats?: EInvoiceFormats
  issueLabel: string
  issueTitle: string
  issueText: string
}>()
const emit = defineEmits<{ reload: [] }>()
const { t } = useI18n()
const route = useRoute()

// Set while the page asks whether to leave with unsaved changes.
const leaving = defineModel<boolean>('leaving', { required: true })
const deleting = defineModel<boolean>('deleting', { required: true })
const issuing = ref(false)

// The dialog names what the saved draft can be issued as, so unsaved changes are saved first.
async function askToIssue() {
  if (await props.form.prepare()) issuing.value = true
}
// The button of a new draft saved it and came here to ask. A reload does not ask again.
onMounted(() => {
  if (!window.history.state?.issue) return
  window.history.replaceState({ ...window.history.state, issue: false }, '')
  issuing.value = true
})

const view = computed({
  get: () => (route.query.view === 'preview' ? 'preview' : 'edit'),
  set: (value: string) => {
    const { view: _, ...query } = route.query
    void navigateTo({ query: value === 'preview' ? { ...query, view: value } : query }, { replace: true })
  },
})
async function fix(path: string) {
  if (view.value === 'preview') {
    view.value = 'edit'
    await until(() => view.value === 'edit')
  }
  await props.form.fix(path)
}
function until(done: () => boolean) {
  return new Promise<void>((resolve) => {
    const stop = watch(done, (value) => value && (resolve(), nextTick(() => stop())), { immediate: true })
  })
}
</script>

<template>
  <Teleport to="#draft-actions" defer>
    <div class="flex flex-wrap gap-2.5">
      <UiButton type="submit" form="draft-form" variant="outline" class="max-md:h-11" :disabled="form.busy">{{
        t('draft.keep')
      }}</UiButton>
      <UiButton type="button" class="max-md:h-11" :disabled="form.busy" @click="askToIssue">{{
        t('draft.issue')
      }}</UiButton>
    </div>
  </Teleport>

  <UiTabs v-model="view" :unmount-on-hide="false" class="gap-4.5 min-[901px]:gap-0">
    <UiTabsList class="h-11! w-full! justify-start! min-[901px]:hidden" :aria-label="t('draft.views')">
      <UiTabsTrigger value="edit" class="flex-none px-3.5">{{ t('draft.edit') }}</UiTabsTrigger>
      <UiTabsTrigger value="preview" class="flex-none px-3.5">{{ t('draft.preview') }}</UiTabsTrigger>
    </UiTabsList>
    <div class="grid items-start gap-7 min-[901px]:grid-cols-2">
      <UiTabsContent
        value="edit"
        force-mount
        tabindex="-1"
        class="flex min-w-0 flex-col gap-3.5 max-[901px]:data-[state=inactive]:hidden"
      >
        <ProblemAlert
          :error="form.failure"
          :business-id="businessId"
          :customer-id="customerId"
          :draft="draft"
        />
        <div v-if="form.stale">
          <UiButton type="button" variant="outline" class="max-md:h-11" @click="emit('reload')">{{
            t('invoices.reload')
          }}</UiButton>
        </div>
        <slot />
      </UiTabsContent>
      <UiTabsContent
        value="preview"
        force-mount
        tabindex="-1"
        class="min-w-0 max-[901px]:data-[state=inactive]:hidden min-[901px]:sticky min-[901px]:top-4"
      >
        <LivePreview
          :live="form.live"
          :missing="form.missing"
          :business-id="businessId"
          :customer-id="customerId"
          @fix="fix"
        />
      </UiTabsContent>
    </div>
  </UiTabs>

  <ConfirmDialog
    v-model:open="issuing"
    :destructive="false"
    :title="issueTitle"
    :description="issueText"
    :confirm-label="issueLabel"
    @confirm="form.issue"
  >
    <EInvoiceNotice v-if="formats" :formats="formats" :business-id="businessId" :customer-id="customerId" />
  </ConfirmDialog>
  <ConfirmDialog
    v-model:open="deleting"
    :title="t('invoices.delete.title')"
    :description="t('invoices.delete.text')"
    :confirm-label="t('invoices.delete.action')"
    @confirm="form.remove"
  />
  <ConfirmDialog
    v-model:open="leaving"
    :title="t('unsaved.title')"
    :description="t('unsaved.text')"
    :confirm-label="t('unsaved.leave')"
    @confirm="form.leave"
  />
</template>
