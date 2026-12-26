<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { BankConnection, MoneyAccount } from '@solobill/api-client'

// Says into which money account each account of a consent goes. It is open while a connection is
// given, and it is the moment the first read starts.
const props = defineProps<{
  businessId: string
  connection: BankConnection | null
  accounts: MoneyAccount[]
}>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { assignBankAccounts } = useMutations()
const { busy, failure, run } = useAction()

const readable = computed(() => props.connection?.accounts.filter((a) => a.currency === 'EUR') ?? [])
const others = computed(() => props.connection?.accounts.filter((a) => a.currency !== 'EUR') ?? [])
const chosen = ref<Record<string, string>>({})
// A cash box has no account at a bank. An assigned account stays in the list when it is archived.
const usable = computed(() => props.accounts.filter((a) => !a.archived && a.type !== 'cash'))
const options = (assigned: string | null) => [
  { value: '', label: t('bankConnection.assign.none') },
  ...props.accounts
    .filter((a) => usable.value.includes(a) || a.id === assigned)
    .map((a) => ({ value: a.id, label: a.name })),
]

watch(
  open,
  (value) => {
    if (!value) return
    failure.value = null
    chosen.value = Object.fromEntries(readable.value.map((a) => [a.id, a.money_account_id ?? '']))
  },
  { immediate: true },
)

async function submit() {
  const connection = props.connection
  if (!connection) return
  const input = readable.value.map((a) => ({ id: a.id, money_account_id: chosen.value[a.id] || null }))
  if (!(await run(() => assignBankAccounts(props.businessId, connection.id, input)))) return
  open.value = false
  notify.success(t('bankConnection.assign.saved'))
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('bankConnection.assign.title')"
    :description="t('bankConnection.assign.text', { bank: connection?.bank_name ?? '' })"
    :submit-label="t('bankConnection.assign.save')"
    :failure="failure"
    :busy="busy || usable.length === 0"
    @submit="submit"
  >
    <ul class="flex list-disc flex-col gap-1 pl-4 text-sm">
      <li>{{ t('bankConnection.assign.now') }}</li>
      <li>{{ t('bankConnection.assign.history') }}</li>
      <li>{{ t('bankConnection.assign.kept') }}</li>
      <li>{{ t('bankConnection.assign.changed') }}</li>
    </ul>
    <NoMoneyAccount v-if="usable.length === 0" :business-id="businessId" manages />
    <template v-else>
      <SelectField
        v-for="account in readable"
        :key="account.id"
        :model-value="chosen[account.id] ?? ''"
        :label="[account.name, account.iban].filter(Boolean).join(', ')"
        :options="options(account.money_account_id)"
        @update:model-value="chosen[account.id] = $event"
      />
    </template>
    <p v-for="account in others" :key="account.id" class="text-sm text-muted-foreground">
      {{ [account.name, account.iban].filter(Boolean).join(', ') }}:
      {{ t('bankConnection.accounts.notEuro') }}
    </p>
  </FormDialog>
</template>
