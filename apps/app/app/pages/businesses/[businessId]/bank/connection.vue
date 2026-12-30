<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert, CircleCheck } from '@lucide/vue'
import type { BankConnection } from '@solobill/api-client'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const businessId = useBusinessId().value
useHead({ title: () => t('bankConnection.title') })

const business = useBusinessQuery(businessId)
const setup = useBankSetupQuery(businessId)
const accounts = useMoneyAccountsQuery(businessId)
const connections = useBankConnectionsQuery(businessId, () => setup.data.value?.enabled === true)
const role = computed(() => business.data.value?.role)
const rows = computed(() => connections.data.value ?? [])

const status = computed<ViewStatus>(() => {
  const needed = setup.data.value?.enabled
    ? [business, setup, accounts, connections]
    : [business, setup, accounts]
  if (needed.every((query) => query.data.value !== undefined)) return 'content'
  return needed.some((query) => query.status.value === 'error') ? 'error' : 'loading'
})
const error = computed(
  () => business.error.value ?? setup.error.value ?? accounts.error.value ?? connections.error.value,
)
function retry() {
  void business.refetch()
  void setup.refetch()
  void accounts.refetch()
  if (setup.data.value?.enabled) void connections.refetch()
}

const now = ref(Date.now())
watch(connections.data, () => (now.value = Date.now()))

// The dialog that assigns the accounts of one connection.
const assigning = ref<string | null>(null)
const assigned = computed<BankConnection | null>(
  () => rows.value.find((item) => item.id === assigning.value) ?? null,
)
const assignOpen = computed({
  get: () => assigned.value !== null,
  set: (value) => {
    if (!value) assigning.value = null
  },
})

// The return from the bank says in the address how the consent went. Right after it the accounts are
// assigned: some banks give older transactions only for a few minutes.
const result = computed(() => parseConsentResult(route.query.result))
let offered = false
watch(
  [result, status, connections.asyncStatus],
  () => {
    if (offered || result.value !== 'connected' || status.value !== 'content') return
    // The connections may still be the ones from before the return.
    if (connections.asyncStatus.value !== 'idle' || !canManage(role.value)) return
    offered = true
    assigning.value = justConnected(rows.value, route.query.connection)?.id ?? null
  },
  { immediate: true },
)
function dismiss() {
  const query = { ...route.query }
  delete query.result
  delete query.connection
  void router.replace({ query })
}
</script>

<template>
  <ViewFrame
    :title="t('bankConnection.title')"
    :description="t('bankConnection.text')"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/bank`), label: t('bank.title') }"
    @retry="retry"
  >
    <UiAlert
      v-if="result"
      :variant="result === 'connected' ? 'default' : 'destructive'"
      :role="result === 'connected' ? 'status' : 'alert'"
    >
      <CircleCheck v-if="result === 'connected'" aria-hidden="true" />
      <CircleAlert v-else aria-hidden="true" />
      <UiAlertTitle>{{ t(`bankConnection.result.${result}.title`) }}</UiAlertTitle>
      <UiAlertDescription>
        <p>{{ t(`bankConnection.result.${result}.text`) }}</p>
        <UiButton variant="outline" size="sm" class="mt-3 text-foreground max-md:h-11" @click="dismiss">
          {{ t('bankConnection.result.dismiss') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>

    <UiAlert v-if="setup.data.value && !setup.data.value.enabled" role="note">
      <CircleAlert aria-hidden="true" />
      <UiAlertTitle>{{ t('bankConnection.off.title') }}</UiAlertTitle>
      <UiAlertDescription>{{ t('bankConnection.off.text') }}</UiAlertDescription>
    </UiAlert>

    <div v-else-if="setup.data.value" class="flex min-w-0 flex-col gap-8">
      <section class="flex flex-col gap-3" aria-labelledby="bank-connections">
        <h2 id="bank-connections" class="font-semibold">{{ t('bankConnection.connections.title') }}</h2>
        <p v-if="rows.length === 0" class="text-sm text-muted-foreground">
          {{ t('bankConnection.connections.empty') }}
        </p>
        <ul v-else class="divide-y rounded-lg border bg-card">
          <BankConnectionCard
            v-for="item in rows"
            :key="item.id"
            :business-id="businessId"
            :connection="item"
            :accounts="accounts.data.value ?? []"
            :role="role"
            :now="now"
            @assign="assigning = item.id"
          />
        </ul>
      </section>
      <BankAddConnection v-if="setup.data.value.application && canManage(role)" :business-id="businessId" />
    </div>

    <template #dialogs>
      <BankAccountsDialog
        v-model:open="assignOpen"
        :business-id="businessId"
        :connection="assigned"
        :accounts="accounts.data.value ?? []"
      />
    </template>
    <template v-if="setup.data.value?.enabled" #aside>
      <BankApplicationSection
        :business-id="businessId"
        :setup="setup.data.value"
        :manages="canManage(role)"
      />
    </template>
  </ViewFrame>
</template>
