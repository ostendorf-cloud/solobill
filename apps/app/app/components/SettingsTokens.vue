<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@solobill/api-client'
import { KeyRound, ChevronRight } from '@lucide/vue'

const props = defineProps<{ businessId: string; businessName: string }>()
const { t, locale } = useI18n()
const { time } = useFormat()
const keys = useBusinessTokens(props.businessId)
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
const resume = takeTokenResume(props.businessId)
const { state, grant, revoke } = useKeyMutations(props.businessId, resume)
const account = useAccountLabels()
const labels = computed(() => ({
  ...account.value,
  confirmation: { ...account.value.confirmation!, text: t('tokens.proof') },
}))
const { busy, failure, run } = useAction()
const open = ref(false)
const name = ref(resume?.input.name ?? '')
const right = ref(resume?.input.right ?? 'draft')
const period = ref(resume?.input.expiry ? 'custom' : 'none')
const custom = ref(resume?.input.expiry ? localDay(new Date(resume.input.expiry)) : '')
const secret = ref('')
const copyResult = ref('')
const selected = shallowRef<Schemas['APIKey']>()
const confirming = ref(false)
const rights = computed(() => ({
  read: t('tokens.read'),
  draft: t('tokens.draft'),
  full: t('tokens.full'),
  legacy: t('tokens.legacy'),
}))
const choices = computed(() => [
  { value: 'read', label: rights.value.read, description: t('tokens.readHint') },
  { value: 'draft', label: rights.value.draft, description: t('tokens.draftHint') },
  { value: 'full', label: rights.value.full, description: t('tokens.fullHint') },
])
const periods = computed(() => [
  { value: 'none', label: t('tokens.none') },
  { value: '30', label: t('tokens.days', { count: 30 }) },
  { value: '90', label: t('tokens.days', { count: 90 }) },
  { value: 'year', label: t('tokens.year') },
  { value: 'custom', label: t('tokens.custom') },
])
function permission(key: Schemas['APIKey']) {
  return rights.value[tokenRight(key.scope, props.businessId) ?? 'legacy']
}
function date(value: string, zone?: string) {
  return new Date(value).toLocaleDateString(locale.value, {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    timeZone: zone,
  })
}
function lastUse(value?: string) {
  if (!value) return t('tokens.never')
  const day = todayInBerlin(new Date(value))
  const today = todayInBerlin()
  if (day === today)
    return t('tokens.today', {
      time: new Date(value).toLocaleTimeString(locale.value, {
        timeZone: 'Europe/Berlin',
        hour: '2-digit',
        minute: '2-digit',
      }),
    })
  const yesterday = new Date(today)
  yesterday.setUTCDate(yesterday.getUTCDate() - 1)
  if (day === todayInBerlin(yesterday)) return t('tokens.yesterday')
  return t('tokens.used', { date: date(value, 'Europe/Berlin') })
}
function expires(value: string) {
  return new Date(value).getTime() <= Date.now()
    ? t('tokens.expired', { date: date(value) })
    : t('tokens.expires', { date: date(value) })
}
function showDetails(key: Schemas['APIKey']) {
  failure.value = null
  selected.value = key
}
function start() {
  name.value = ''
  right.value = 'draft'
  period.value = 'none'
  custom.value = ''
  failure.value = null
  open.value = true
}
function close() {
  if (busy.value) return
  open.value = false
  secret.value = ''
  copyResult.value = ''
  failure.value = null
}
onScopeDispose(() => {
  secret.value = ''
})
async function create(expiry = tokenExpiry(period.value, custom.value)) {
  if (!name.value.trim() || expiry === undefined) return
  await run(async () => {
    secret.value = await grant(name.value.trim(), right.value, expiry)
  })
}
onMounted(() => {
  if (resume) {
    open.value = true
    void create(resume.input.expiry)
  }
})
async function copy() {
  try {
    await navigator.clipboard.writeText(secret.value)
    copyResult.value = t('tokens.copied')
  } catch {
    copyResult.value = t('tokens.manual')
  }
}
async function remove() {
  const id = selected.value?.id
  if (id && (await run(() => revoke(id)))) selected.value = undefined
}
</script>
<template>
  <CustomSettingsCard
    :title="t('tokens.title')"
    :description="t('tokens.description')"
    class="[&_[data-slot=card-header]]:pr-16 max-sm:[&_[data-slot=card-header]]:grid-cols-1! max-sm:[&_[data-slot=card-action]]:col-start-1 max-sm:[&_[data-slot=card-action]]:row-start-3 max-sm:[&_[data-slot=card-action]]:justify-self-start"
  >
    <template #action
      ><UiButton @click="start">{{ t('tokens.create') }}</UiButton></template
    >
    <SectionState
      :status="status"
      :error="keys.error.value"
      :empty-title="t('tokens.empty')"
      :empty-text="t('tokens.creator')"
      @retry="keys.refetch()"
    >
      <TextField v-if="items.length > 10" v-model="search" type="search" :label="t('tokens.search')" />
      <p v-if="!visibleKeys.length" role="status">{{ t('tokens.noMatch') }}</p>
      <ul v-else class="-mx-5 -mb-5 divide-y border-t [&>li:last-child>button]:rounded-b-xl">
        <li v-for="key in visibleKeys" :key="key.id">
          <button
            class="flex w-full items-center gap-3.5 px-5 py-3.5 text-left hover:bg-muted"
            @click="showDetails(key)"
          >
            <span class="grid size-9 shrink-0 place-items-center rounded-lg bg-primary/15 text-primary"
              ><KeyRound class="size-[18px]" aria-hidden="true"
            /></span>
            <span class="min-w-0 flex-1 break-words"
              ><span class="block font-medium">{{ key.name }}</span>
              <span class="block text-sm text-muted-foreground">{{
                [permission(key), lastUse(key.last_used_at), key.expires_at ? expires(key.expires_at) : '']
                  .filter(Boolean)
                  .join(' · ')
              }}</span></span
            >
            <ChevronRight class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          </button>
        </li></ul
    ></SectionState>
  </CustomSettingsCard>
  <CustomDetailPanel
    v-if="selected"
    :open="true"
    :title="selected.name"
    :close-label="t('dialog.close')"
    @update:open="!$event && (selected = undefined)"
  >
    <p>{{ permission(selected) }}</p>
    <p>{{ t('tokens.created', { date: time(selected.created_at) }) }}</p>
    <p>
      {{
        selected.last_used_at ? t('tokens.last', { date: time(selected.last_used_at) }) : t('tokens.never')
      }}
    </p>
    <p>{{ selected.expires_at ? expires(selected.expires_at) : t('tokens.none') }}</p>
    <ProblemAlert :error="failure" />
    <UiButton variant="destructive" :disabled="busy" @click="confirming = true">{{
      t('tokens.revoke')
    }}</UiButton>
    <ConfirmDialog
      v-model:open="confirming"
      :title="t('tokens.confirm', { name: selected.name })"
      :description="t('tokens.stop')"
      :confirm-label="t('tokens.revoke')"
      @confirm="remove"
    />
  </CustomDetailPanel>
  <UiSheet :open="open" @update:open="!$event && close()">
    <CustomSheetContent
      :close-label="t('dialog.close')"
      class="w-full overflow-y-auto bg-card p-6 text-card-foreground motion-reduce:animate-none! motion-reduce:transition-none sm:max-w-[520px]"
      @interact-outside="secret && $event.preventDefault()"
    >
      <UiSheetHeader class="p-0 pr-10"
        ><UiSheetTitle class="text-lg">{{ secret ? t('tokens.copy') : t('tokens.create') }}</UiSheetTitle>
        <UiSheetDescription>{{
          secret ? t('tokens.once') : t('tokens.business', { name: businessName })
        }}</UiSheetDescription></UiSheetHeader
      >
      <div v-if="secret" class="space-y-4">
        <p class="font-mono break-all select-all">{{ secret }}</p>
        <UiButton @click="copy">{{ t('tokens.copy') }}</UiButton>
        <p role="status">{{ copyResult }}</p>
        <UiButton variant="outline" @click="close">{{ t('dialog.close') }}</UiButton>
      </div>
      <form v-else class="space-y-4" @submit.prevent="create()">
        <TextField v-model="name" required :label="t('tokens.name')" />
        <CustomChoiceTiles
          v-model="right"
          class="[&>div]:grid-cols-1! [&>div>div:has(:checked)]:bg-primary/10 [&_label]:items-center [&_input]:mt-0"
          :label="t('tokens.right')"
          :choices="choices"
        />
        <SelectField v-model="period" :options="periods" :label="t('tokens.expiry')" />
        <label v-if="period === 'custom'" class="block"
          >{{ t('tokens.custom') }}<UiInput v-model="custom" required type="date" :min="localDay()"
        /></label>
        <ProblemAlert :error="failure" />
        <div class="flex gap-2.5 pt-2">
          <UiButton type="submit" :disabled="busy || !name.trim()">{{ t('tokens.create') }}</UiButton>
          <UiButton type="button" variant="outline" :disabled="busy" @click="close">{{
            t('dialog.cancel')
          }}</UiButton>
        </div>
      </form>
    </CustomSheetContent>
  </UiSheet>
  <CustomIdentityConfirmation :state="state" :labels="labels" />
</template>
