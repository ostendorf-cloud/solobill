<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Business } from '@solobill/api-client'

// Imports a file of the bank into one money account. A failed import keeps the choice.
const props = defineProps<{ business: Business }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { importBankFile } = useMutations()
const { busy, failure, run } = useAction()
const businessId = props.business.id!

const accounts = useMoneyAccountsQuery(businessId)
// A cash box has no file of a bank.
const usable = computed(() =>
  (accounts.data.value ?? []).filter((account) => !account.archived && account.type !== 'cash'),
)
const options = computed(() => usable.value.map((account) => ({ value: account.id, label: account.name })))
const account = ref('')
const file = shallowRef<File | null>(null)
const error = ref<string>()
const id = useId()

watch(open, (value) => {
  if (!value) return
  account.value = usable.value[0]?.id ?? ''
  file.value = null
  error.value = undefined
  failure.value = null
})
// The accounts may arrive after the dialog opened.
watch(usable, (items) => (account.value ||= items[0]?.id ?? ''))

async function submit() {
  error.value = undefined
  if (!file.value) error.value = messageKey('form.required')
  else if (file.value.size > 5 * 1024 * 1024) error.value = messageKey('bank.import.tooLarge')
  if (error.value || !file.value || !account.value) return
  const chosen = file.value
  let summary = ''
  const done = await run(async () => {
    const result = await importBankFile(businessId, account.value, chosen)
    summary = t('bank.import.added', result.added_count)
  })
  if (!done) return
  open.value = false
  notify.success(summary)
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('bank.import.title')"
    :description="t('bank.import.text')"
    :submit-label="t('bank.import.title')"
    :failure="failure ?? accounts.error.value"
    :busy="busy || usable.length === 0"
    @submit="submit"
  >
    <NoMoneyAccount
      v-if="accounts.status.value === 'success' && usable.length === 0"
      :business-id="businessId"
      :manages="canManage(business.role)"
    />
    <template v-else>
      <SelectField v-model="account" :label="t('fields.moneyAccount')" :options="options" />
      <UiField :data-invalid="!!error">
        <UiFieldLabel :for="`${id}-file`">{{ t('fields.file') }}</UiFieldLabel>
        <FileInput
          :id="`${id}-file`"
          accept=".csv,.xml,text/csv,application/xml,text/xml"
          :aria-invalid="!!error"
          :aria-describedby="error ? `${id}-hint ${id}-error` : `${id}-hint`"
          @choose="file = $event"
        />
        <UiFieldDescription :id="`${id}-hint`">{{ t('bank.import.fileHint') }}</UiFieldDescription>
        <UiFieldError v-if="error" :id="`${id}-error`" :errors="[t(error)]" />
      </UiField>
    </template>
  </FormDialog>
</template>
