<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Plus } from '@lucide/vue'
import {
  moneyAccountTypes,
  type Business,
  type MoneyAccount,
  type MoneyAccountType,
} from '@solobill/api-client'

const props = defineProps<{ business: Business }>()
const { t } = useI18n()
const notify = useNotify()
const businessId = props.business.id!
const manages = computed(() => canManage(props.business.role))

const query = useMoneyAccountsQuery(businessId)
const items = computed(() => query.data.value ?? [])
const status = useViewState(query, () => items.value.length)
const { saveMoneyAccount, setMoneyAccountArchived } = useMutations()
const { busy, failure, run } = useAction()
const typeOptions = computed(() =>
  moneyAccountTypes.map((value) => ({ value, label: t(`accountType.${value}`) })),
)

const editing = ref(false)
const id = ref<string | null>(null)
const name = ref('')
const type = ref<string>('bank')
const nameError = ref<string>()
const form = useAction()
function edit(account?: MoneyAccount) {
  id.value = account?.id ?? null
  name.value = account?.name ?? ''
  type.value = account?.type ?? 'bank'
  nameError.value = undefined
  form.failure.value = null
  editing.value = true
}
async function save() {
  nameError.value = name.value.trim() ? undefined : messageKey('form.required')
  if (nameError.value) return
  const input = { name: name.value.trim(), type: type.value as MoneyAccountType }
  if (await form.run(() => saveMoneyAccount(businessId, id.value, input))) {
    editing.value = false
    notify.success(t('accounts.saved'))
  }
}

const archiving = shallowRef<MoneyAccount | null>(null)
const archiveOpen = computed({
  get: () => archiving.value !== null,
  set: (value) => {
    if (!value) archiving.value = null
  },
})
async function setArchived(account: MoneyAccount | null, archived: boolean) {
  if (!account) return
  if (await run(() => setMoneyAccountArchived(businessId, account.id, archived)))
    notify.success(archived ? t('accounts.archive.done') : t('accounts.restore.done'))
}
</script>

<template>
  <CustomSettingsCard :title="t('settings.tabs.accounts')" :description="t('accounts.text')">
    <div class="flex flex-col gap-4">
      <div v-if="manages" class="flex flex-wrap items-end justify-between gap-3">
        <UiButton class="max-md:h-11" @click="edit()">
          <Plus aria-hidden="true" />
          {{ t('accounts.create') }}
        </UiButton>
      </div>
      <ProblemAlert :error="failure" />
      <SectionState
        :status="status"
        :error="query.error.value"
        :empty-title="t('accounts.empty.title')"
        :empty-text="manages ? t('accounts.empty.text') : t('accounts.missingMember')"
        @retry="query.refetch()"
      >
        <ul class="divide-y rounded-lg border bg-card">
          <li
            v-for="account in items"
            :key="account.id"
            class="flex flex-wrap items-center justify-between gap-3 p-4"
          >
            <div class="flex min-w-0 flex-col">
              <span class="font-medium break-words">{{ account.name }}</span>
              <span class="text-sm text-muted-foreground">{{ t(`accountType.${account.type}`) }}</span>
            </div>
            <div class="flex flex-wrap items-center gap-3">
              <UiBadge v-if="account.archived" variant="secondary">{{ t('accounts.archived') }}</UiBadge>
              <template v-if="manages">
                <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="edit(account)">
                  {{ t('accounts.change') }} <span class="sr-only">{{ account.name }}</span>
                </UiButton>
                <UiButton
                  v-if="account.archived"
                  variant="outline"
                  class="max-md:h-11"
                  :disabled="busy"
                  @click="setArchived(account, false)"
                >
                  {{ t('accounts.restore.action') }} <span class="sr-only">{{ account.name }}</span>
                </UiButton>
                <UiButton
                  v-else
                  variant="outline"
                  class="max-md:h-11"
                  :disabled="busy"
                  @click="archiving = account"
                >
                  {{ t('accounts.archive.action') }} <span class="sr-only">{{ account.name }}</span>
                </UiButton>
              </template>
            </div>
          </li>
        </ul>
      </SectionState>

      <FormDialog
        v-model:open="editing"
        :title="id ? t('accounts.changeTitle') : t('accounts.create')"
        :description="t('accounts.formText')"
        :submit-label="id ? t('accounts.save') : t('accounts.create')"
        :failure="form.failure.value"
        :busy="form.busy.value"
        @submit="save"
      >
        <TextField
          v-model="name"
          :label="t('fields.name')"
          :hint="t('accounts.nameHint')"
          :error="nameError"
          :maxlength="200"
          required
        />
        <SelectField v-model="type" :label="t('fields.accountType')" :options="typeOptions" />
      </FormDialog>
      <ConfirmDialog
        v-model:open="archiveOpen"
        :title="t('accounts.archive.title', { name: archiving?.name ?? '' })"
        :description="t('accounts.archive.text')"
        :confirm-label="t('accounts.archive.action')"
        @confirm="setArchived(archiving, true)"
      />
    </div>
  </CustomSettingsCard>
</template>
