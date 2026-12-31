<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { settingsQueue } from '../utils/settings-save'
import type { Schemas } from '@solobill/api-client'

const props = defineProps<{ businessId: string }>()
const { t } = useI18n()
const notify = useNotify()
const terms = useTermsQuery(props.businessId)
const { saveTerms } = useMutations()
const { enqueue, pending } = settingsQueue()
const { busy, run, failure } = useAction()
type Term = Schemas['PaymentTerm']
const creating = ref(false)
const rows = ref<Term[]>([])
const baseline = ref('[]')
const hasChanges = computed(() => JSON.stringify(rows.value) !== baseline.value)
const changed = defineModel<boolean>('dirty')
watchEffect(() => {
  changed.value = hasChanges.value || pending.value > 0
})
onUnmounted(() => {
  changed.value = false
})
function load(items: Term[]) {
  rows.value = items.map((item) => ({ ...item }))
  baseline.value = JSON.stringify(items)
}
watch(
  terms.data,
  (items) => {
    if (items && !hasChanges.value && !pending.value) load(items)
  },
  { immediate: true },
)
function move(i: number, by: number) {
  const item = rows.value.splice(i, 1)[0]!
  rows.value.splice(i + by, 0, item)
  void submit()
}
function makeDefault(index: number) {
  rows.value.forEach((item, i) => {
    item.is_default = i === index
  })
}
function chooseDefault(index: number) {
  makeDefault(index)
  void submit()
}
const removing = ref<number>()
function requestRemoval(index: number) {
  if (rows.value[index]?.id) removing.value = index
  else remove(index)
}
function remove(index: number) {
  if (rows.value.splice(index, 1)[0]?.is_default) makeDefault(0)
  if (hasChanges.value) void submit()
}
async function submit(create = false) {
  if (!create && rows.value.some((row) => !row.id)) return
  if (creating.value) return
  creating.value = rows.value.some((row) => !row.id)
  const draft = rows.value.map((row) => ({ ...row }))
  await enqueue(async () => {
    if (
      await run(async () => {
        const saved = await saveTerms(props.businessId, draft)
        baseline.value = JSON.stringify(saved)
        if (JSON.stringify(rows.value) === JSON.stringify(draft)) load(saved)
      })
    )
      notify.success(t('terms.saved'))
    creating.value = false
  })
}
const tokens = { days: '{days}', date: '{due_date}' }
function setKind(row: Term, kind: string) {
  row.kind = kind === 'paid' ? 'paid' : 'days'
  row.days = row.kind === 'days' ? 0 : undefined
}
</script>

<template>
  <CustomSettingsCard :title="t('terms.title')" :description="t('terms.hint', tokens)">
    <ProblemAlert :error="failure ?? terms.error.value" />
    <form
      v-if="terms.data.value"
      class="flex flex-col gap-6"
      @submit.prevent="submit(true)"
      @change="submit()"
    >
      <fieldset
        v-for="(row, i) in rows"
        :key="row.id ?? i"
        :disabled="creating"
        class="grid min-w-0 grid-cols-1 gap-3"
      >
        <legend class="font-semibold">{{ row.name || t('terms.add') }}</legend>
        <TextField v-model="row.name" :label="t('terms.name')" :maxlength="80" />
        <SelectField
          :model-value="row.kind"
          :label="t('terms.kind')"
          :options="[
            { value: 'days', label: t('terms.days') },
            { value: 'paid', label: t('terms.cash') },
          ]"
          @update:model-value="setKind(row, $event)"
        />
        <TextField
          v-if="row.kind === 'days'"
          :model-value="String(row.days ?? '')"
          :label="t('terms.days')"
          type="number"
          @update:model-value="row.days = $event === '' ? undefined : Number($event)"
        />
        <TextField v-model="row.text_de" multiline :label="t('terms.de')" :maxlength="1000" />
        <TextField v-model="row.text_en" multiline :label="t('terms.en')" :maxlength="1000" />
        <div
          class="flex flex-wrap gap-2 [&_button]:h-auto [&_button]:min-h-11 [&_button]:max-w-full [&_button]:whitespace-normal"
        >
          <UiButton type="button" variant="outline" :disabled="i === 0" @click="move(i, -1)">{{
            t('terms.up')
          }}</UiButton>
          <UiButton type="button" variant="outline" :disabled="i === rows.length - 1" @click="move(i, 1)">{{
            t('terms.down')
          }}</UiButton>
          <UiButton type="button" variant="outline" :disabled="row.is_default" @click="chooseDefault(i)">{{
            row.is_default ? t('terms.standard') : t('terms.choose')
          }}</UiButton>
          <UiButton
            type="button"
            variant="outline"
            :disabled="rows.length === 1"
            @click="requestRemoval(i)"
            >{{ t('terms.remove') }}</UiButton
          >
        </div>
      </fieldset>
      <UiButton
        type="button"
        variant="outline"
        :disabled="rows.length >= 100 || busy || rows.some((row) => !row.id)"
        @click="rows.push({ kind: 'days', days: 14, name: '', text_de: '', text_en: '', is_default: false })"
        >{{ t('terms.add') }}</UiButton
      >
      <UiButton v-if="failure || rows.some((row) => !row.id)" type="submit" :disabled="busy || !hasChanges">{{
        failure ? t('states.retry') : t('terms.save')
      }}</UiButton>
    </form>
    <ConfirmDialog
      :open="removing !== undefined"
      :title="t('terms.confirmRemoval', { name: rows[removing ?? -1]?.name })"
      :description="t('terms.consequences')"
      :confirm-label="t('terms.remove')"
      @update:open="removing = undefined"
      @confirm="remove(removing!)"
    />
  </CustomSettingsCard>
</template>
