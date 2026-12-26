<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleCheck, CircleDashed, CircleX, Clock } from '@lucide/vue'
import type { BankConnection, MoneyAccount, Role } from '@solobill/api-client'

// One connection with its consent, its accounts, its last sync and what can be done with it.
const props = defineProps<{
  businessId: string
  connection: BankConnection
  accounts: MoneyAccount[]
  role: Role | undefined
  now: number
}>()
const emit = defineEmits<{ assign: [] }>()
const { t } = useI18n()
const { time, day } = useFormat()
const notify = useNotify()
const { syncBankConnection, removeBankConnection } = useMutations()
const { busy, failure, run } = useAction()
const consent = useConsent(props.businessId)
const id = useId()

const icons = { pending: CircleDashed, active: CircleCheck, expired: Clock, revoked: CircleX }
const manages = computed(() => canManage(props.role))
const writes = computed(() => canWrite(props.role))
const blockedUntil = computed(() => {
  const at = props.connection.next_sync_at
  return at && Date.parse(at) > props.now ? at : null
})
const notice = computed(() => consentNotice(props.connection, props.now))
const moneyAccount = (accountId: string | null) =>
  props.accounts.find((account) => account.id === accountId)?.name

async function sync() {
  if (await run(() => syncBankConnection(props.businessId, props.connection.id)))
    notify.success(t('bankConnection.connections.syncStarted', { bank: props.connection.bank_name }))
}

const removing = ref(false)
async function remove() {
  const bank = props.connection.bank_name
  if (await run(() => removeBankConnection(props.businessId, props.connection.id)))
    notify.success(t('bankConnection.connections.removed', { bank }))
}
</script>

<template>
  <li class="flex min-w-0 flex-col gap-3 p-4" :aria-labelledby="`${id}-name`">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 :id="`${id}-name`" class="font-medium break-words">
        {{ connection.bank_name }}
        <span class="font-normal text-muted-foreground">{{ connection.country }}</span>
      </h3>
      <p
        class="flex items-center gap-1.5 text-sm font-medium"
        :class="{ 'text-destructive': connection.state === 'expired' || connection.state === 'revoked' }"
      >
        <component :is="icons[connection.state]" class="size-4" aria-hidden="true" />
        {{ t(`bankConnection.state.${connection.state}`) }}
      </p>
    </div>
    <dl class="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[12rem_1fr]">
      <template v-if="connection.consent_expires_at">
        <dt class="text-muted-foreground">{{ t('bankConnection.connections.consentEnds') }}</dt>
        <dd>{{ time(connection.consent_expires_at) }}</dd>
      </template>
      <dt class="text-muted-foreground">{{ t('bankConnection.connections.lastRead') }}</dt>
      <dd>
        {{
          connection.last_synced_at ? time(connection.last_synced_at) : t('bankConnection.connections.never')
        }}
      </dd>
      <template v-if="connection.next_scheduled_at">
        <dt class="text-muted-foreground">{{ t('bankConnection.connections.nextRead') }}</dt>
        <dd>
          {{
            Date.parse(connection.next_scheduled_at) > now
              ? time(connection.next_scheduled_at)
              : t('bankConnection.connections.soon')
          }}
        </dd>
      </template>
      <template v-if="connection.last_sync">
        <dt class="text-muted-foreground">{{ t('bankConnection.connections.lastSync') }}</dt>
        <dd :class="{ 'text-destructive': connection.last_sync.state === 'failed' }">
          <span role="status">
            {{ t(`bankConnection.sync.${connection.last_sync.state}`) }}
            <template v-if="connection.last_sync.state === 'failed'">
              {{ t(syncErrorKey(connection.last_sync.error_code)) }}
            </template>
            <template v-else-if="connection.last_sync.state === 'succeeded'">
              {{ t('bank.import.added', connection.last_sync.added_count) }}
            </template>
          </span>
        </dd>
      </template>
    </dl>
    <p v-if="notice === 'ending' || notice === 'gone'" class="text-sm font-medium">
      {{ t(`bankConnection.notice.${notice}Card`) }}
    </p>

    <ul v-if="connection.accounts.length" class="flex flex-col gap-1 text-sm">
      <li v-for="account in connection.accounts" :key="account.id" class="min-w-0 break-words">
        <span class="font-medium">{{ account.iban || account.name }}</span>:
        <template v-if="account.currency !== 'EUR'">{{ t('bankConnection.accounts.notEuro') }}</template>
        <template v-else-if="account.money_account_id">
          {{
            account.synced_until
              ? t('bankConnection.accounts.readUntil', {
                  account: moneyAccount(account.money_account_id) ?? '',
                  day: day(account.synced_until),
                })
              : (moneyAccount(account.money_account_id) ?? '')
          }}
        </template>
        <template v-else>{{ t('bankConnection.accounts.notRead') }}</template>
      </li>
    </ul>

    <ProblemAlert :error="failure ?? consent.failure.value" />
    <div v-if="writes" class="flex flex-wrap gap-2">
      <UiButton
        v-if="connection.state === 'active' && connection.consent_by_member"
        class="max-md:h-11"
        :disabled="!!blockedUntil || isSyncing(connection) || busy"
        :aria-describedby="blockedUntil ? `${id}-limit` : undefined"
        @click="sync"
      >
        {{ t('bankConnection.connections.sync') }}
        <span class="sr-only">{{ connection.bank_name }}</span>
      </UiButton>
      <template v-if="manages">
        <UiButton
          v-if="connection.state === 'active' && connection.accounts.length"
          variant="outline"
          class="max-md:h-11"
          @click="emit('assign')"
        >
          {{ t('bankConnection.accounts.assign') }}
          <span class="sr-only">{{ connection.bank_name }}</span>
        </UiButton>
        <UiButton
          :variant="connection.state === 'active' ? 'outline' : 'default'"
          class="max-md:h-11"
          :disabled="consent.busy.value"
          @click="consent.start(connection.id)"
        >
          {{
            connection.state === 'pending'
              ? t('bankConnection.connections.give')
              : t('bankConnection.connections.renew')
          }}
          <span class="sr-only">{{ connection.bank_name }}</span>
        </UiButton>
        <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="removing = true">
          {{ t('bankConnection.connections.remove') }}
          <span class="sr-only">{{ connection.bank_name }}</span>
        </UiButton>
      </template>
    </div>
    <p v-if="writes && blockedUntil" :id="`${id}-limit`" class="text-sm text-muted-foreground">
      {{ t('bankConnection.connections.limit', { time: time(blockedUntil) }) }}
    </p>
    <ConfirmDialog
      v-model:open="removing"
      :title="t('bankConnection.connections.removeTitle', { bank: connection.bank_name })"
      :description="t('bankConnection.connections.removeText')"
      :confirm-label="t('bankConnection.connections.remove')"
      @confirm="remove"
    />
  </li>
</template>
