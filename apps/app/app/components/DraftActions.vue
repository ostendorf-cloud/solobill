<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Download, Send, Trash2 } from '@lucide/vue'
import type { EInvoiceFormats, TaxCase, Totals, VatRegime } from '@solobill/api-client'

// The end of the form of a draft: totals, what went wrong, the buttons and their dialogs.
defineProps<{
  businessId: string
  form: DraftControls
  draft: 'invoices' | 'quotes'
  customerId: string
  totals?: Totals
  totalsRegime?: VatRegime
  taxCase?: TaxCase
  /** What an invoice can be issued as. A quote has none. */
  formats?: EInvoiceFormats
  issueLabel: string
  issueTitle: string
  issueText: string
}>()
const emit = defineEmits<{ reload: [] }>()
const { t } = useI18n()

// Set while the page asks whether to leave with unsaved changes.
const leaving = defineModel<boolean>('leaving', { required: true })
const issuing = ref(false)
const deleting = ref(false)

// The dialog names what the saved draft can be issued as, so unsaved changes are saved first.
async function askToIssue(form: DraftControls) {
  if (await form.prepare()) issuing.value = true
}
</script>

<template>
  <section class="flex max-w-md flex-col gap-2" aria-live="polite">
    <h2 class="font-semibold">{{ t('totals.title') }}</h2>
    <template v-if="totals && totalsRegime">
      <p v-if="form.dirty" class="text-sm text-muted-foreground">{{ t('totals.stale') }}</p>
      <TotalsList :totals="totals" :regime="totalsRegime" :tax-case="taxCase" />
    </template>
    <p v-else class="text-sm text-muted-foreground">{{ t('totals.afterSave') }}</p>
  </section>

  <ProblemAlert :error="form.failure" :business-id="businessId" :customer-id="customerId" :draft="draft" />
  <div v-if="form.stale">
    <UiButton type="button" variant="outline" class="max-md:h-11" @click="emit('reload')">{{
      t('invoices.reload')
    }}</UiButton>
  </div>

  <div class="flex flex-wrap gap-3">
    <UiButton type="submit" class="max-md:h-11" :disabled="form.busy">{{ t('invoices.save') }}</UiButton>
    <template v-if="form.saved">
      <UiButton
        type="button"
        variant="outline"
        class="max-md:h-11"
        :disabled="form.busy"
        @click="form.preview"
      >
        <Download aria-hidden="true" />
        {{ t('invoices.preview') }}
      </UiButton>
      <UiButton
        type="button"
        variant="outline"
        class="max-md:h-11"
        :disabled="form.busy"
        @click="askToIssue(form)"
      >
        <Send aria-hidden="true" />
        {{ issueLabel }}
      </UiButton>
      <UiButton
        type="button"
        variant="ghost"
        class="max-md:h-11"
        :disabled="form.busy"
        @click="deleting = true"
      >
        <Trash2 aria-hidden="true" />
        {{ t('invoices.delete.action') }}
      </UiButton>
    </template>
  </div>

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
