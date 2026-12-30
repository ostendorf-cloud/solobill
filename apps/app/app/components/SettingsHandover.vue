<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@solobill/api-client'

const props = defineProps<{ businessId: string }>()
const { t } = useI18n()
const { time } = useFormat()
const keys = useHandoverKeys(props.businessId)
const items = computed(() => keys.data.value ?? [])
const route = useRoute()
const router = useRouter()
const search = computed({
  get: () => (typeof route.query.keyName === 'string' ? route.query.keyName : ''),
  set: (value: string) => void router.replace({ query: { ...route.query, keyName: value || undefined } }),
})
const visibleKeys = computed(() => {
  const term = search.value.trim().toLowerCase()
  if (items.value.length <= 10 || !term) return items.value
  return items.value.filter((key) => key.name.toLowerCase().includes(term))
})
const status = useViewState(keys, () => items.value.length)
const { grant, revoke } = useKeyMutations(props.businessId)
const { busy, failure, run } = useAction()
const open = ref(false)
const name = ref('')
const expiry = ref('')
const method = ref('recent')
const otp = ref('')
const secret = ref('')
const copyResult = ref('')
const missing = ref(false)
const removing = shallowRef<Schemas['APIKey']>()
const confirming = computed({
  get: () => Boolean(removing.value),
  set: (value) => {
    if (!value) removing.value = undefined
  },
})
const options = computed(() => [
  { value: 'recent', label: t('account.state.recent') },
  { value: 'passkey', label: t('account.methods.passkey') },
])
function start() {
  name.value = ''
  expiry.value = ''
  method.value = 'recent'
  missing.value = false
  failure.value = null
  open.value = true
}
watch(open, (value) => {
  if (!value) otp.value = ''
})
async function create() {
  missing.value = !name.value.trim()
  if (missing.value) return
  const ok = await run(async () => {
    secret.value = await grant(name.value.trim(), expiry.value, method.value, otp.value)
  })
  otp.value = ''
  if (ok) open.value = false
}
async function copy() {
  try {
    await navigator.clipboard.writeText(secret.value)
    copyResult.value = t('handover.copied')
  } catch {
    copyResult.value = t('handover.manual')
  }
}
function dismiss() {
  secret.value = ''
  copyResult.value = ''
}
function remove() {
  const id = removing.value?.id
  if (id) void run(() => revoke(id))
}
onScopeDispose(dismiss)
</script>
<template>
  <CustomSettingsCard :title="t('handover.title')" :description="t('handover.description')">
    <div class="flex min-w-0 flex-col gap-4">
      <UiButton class="self-start max-md:h-11" :disabled="busy" @click="start">{{
        t('handover.create')
      }}</UiButton>
      <ProblemAlert v-if="!open" :error="failure" />
      <SectionState
        :status="status"
        :error="keys.error.value"
        :empty-title="t('handover.empty')"
        :empty-text="t('handover.creator')"
        @retry="keys.refetch()"
      >
        <TextField v-if="items.length > 10" v-model="search" type="search" :label="t('handover.search')" />
        <p v-if="!visibleKeys.length" role="status">{{ t('handover.noMatch') }}</p>
        <ul v-else class="divide-y">
          <li
            v-for="key in visibleKeys"
            :key="key.id"
            class="flex flex-wrap items-center justify-between gap-3 py-4"
          >
            <div class="min-w-0">
              <p class="font-medium break-words">{{ key.name }}</p>
              <p class="text-sm text-muted-foreground">
                {{ t('handover.created', { date: time(key.created_at) }) }}
              </p>
              <p v-if="key.expires_at" class="text-sm">
                {{ t('handover.expires', { date: time(key.expires_at) }) }}
              </p>
              <p v-if="key.last_used_at" class="text-sm">
                {{ t('handover.used', { date: time(key.last_used_at) }) }}
              </p>
            </div>
            <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="removing = key"
              >{{ t('handover.revoke') }}<span class="sr-only">{{ key.name }}</span></UiButton
            >
          </li>
        </ul></SectionState
      >
      <FormDialog
        v-model:open="open"
        :title="t('handover.create')"
        :description="t('handover.proof')"
        :submit-label="t('handover.create')"
        :busy="busy"
        :failure="failure"
        @submit="create"
      >
        <TextField
          v-model="name"
          required
          :label="t('handover.name')"
          :error="missing ? 'form.required' : undefined"
        />
        <TextField v-model="expiry" type="datetime-local" :label="t('handover.expiry')" />
        <SelectField v-model="method" :options="options" :label="t('account.state.verify')" />
        <TextField
          v-if="method === 'passkey'"
          v-model="otp"
          :label="t('account.fields.otp')"
          inputmode="numeric"
          :maxlength="6"
          :hint="t('handover.otp')"
        />
      </FormDialog>
      <UiDialog :open="Boolean(secret)" @update:open="!$event && dismiss()">
        <CustomDialogContent :close-label="t('dialog.close')" @interact-outside.prevent>
          <UiDialogTitle>{{ t('handover.copy') }}</UiDialogTitle>
          <UiDialogDescription>{{ t('handover.once') }}</UiDialogDescription>
          <p class="font-mono break-all select-all">{{ secret }}</p>
          <UiButton @click="copy">{{ t('handover.copy') }}</UiButton>
          <p role="status" class="empty:hidden">{{ copyResult }}</p>
          <UiDialogClose as-child
            ><UiButton variant="outline">{{ t('dialog.close') }}</UiButton></UiDialogClose
          >
        </CustomDialogContent></UiDialog
      >
      <ConfirmDialog
        v-model:open="confirming"
        :title="t('handover.confirm', { name: removing?.name ?? '' })"
        :description="t('handover.stop')"
        :confirm-label="t('handover.revoke')"
        @confirm="remove"
      /></div
  ></CustomSettingsCard>
</template>
