<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@solobill/api-client'

const props = defineProps<{ businessId: string }>()
const { t } = useI18n()
const notify = useNotify()
const terms = useTermsQuery(props.businessId)
const { saveTerms } = useMutations()
const { busy, run, failure } = useAction()
type Term = Schemas['PaymentTerm']
const rows = ref<Term[]>([])
const baseline = ref('[]')
const dirty = computed(() => JSON.stringify(rows.value) !== baseline.value)
const { open: leaving, leave } = useUnsavedGuard(dirty)
function load(items: Term[]) {
  rows.value = items.map((item) => ({ ...item }))
  baseline.value = JSON.stringify(items)
}
watch(
  terms.data,
  (items) => {
    if (items && !dirty.value) load(items)
  },
  { immediate: true },
)
function move(i: number, by: number) {
  const item = rows.value.splice(i, 1)[0]!
  rows.value.splice(i + by, 0, item)
}
function makeDefault(index: number) {
  rows.value.forEach((item, i) => {
    item.is_default = i === index
  })
}
function remove(index: number) {
  if (rows.value.splice(index, 1)[0]?.is_default) makeDefault(0)
}
async function submit() {
  if (await run(async () => load(await saveTerms(props.businessId, rows.value))))
    notify.success(t('terms.saved'))
}
const tokens = { days: '{days}', date: '{due_date}' }
function setKind(row: Term, kind: string) {
  row.kind = kind === 'paid' ? 'paid' : 'days'
  row.days = row.kind === 'days' ? 0 : undefined
}
</script>

<template>
  <section class="mt-8 flex max-w-2xl flex-col gap-4">
    <h2 class="font-semibold">{{ t('terms.title') }}</h2>
    <p>{{ t('terms.hint', tokens) }}</p>
    <ProblemAlert :error="failure ?? terms.error.value" />
    <form v-if="terms.data.value" class="flex flex-col gap-6" @submit.prevent="submit">
      <fieldset v-for="(row, i) in rows" :key="row.id ?? i" class="grid gap-3">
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
        <div class="flex flex-wrap gap-2">
          <UiButton type="button" variant="outline" :disabled="i === 0" @click="move(i, -1)">{{
            t('terms.up')
          }}</UiButton>
          <UiButton type="button" variant="outline" :disabled="i === rows.length - 1" @click="move(i, 1)">{{
            t('terms.down')
          }}</UiButton>
          <UiButton type="button" variant="outline" :disabled="row.is_default" @click="makeDefault(i)">{{
            row.is_default ? t('terms.standard') : t('terms.choose')
          }}</UiButton>
          <UiButton type="button" variant="outline" :disabled="rows.length === 1" @click="remove(i)">{{
            t('terms.remove')
          }}</UiButton>
        </div>
      </fieldset>
      <UiButton
        type="button"
        variant="outline"
        :disabled="rows.length >= 100"
        @click="rows.push({ kind: 'days', days: 14, name: '', text_de: '', text_en: '', is_default: false })"
        >{{ t('terms.add') }}</UiButton
      >
      <UiButton type="submit" :disabled="busy || !dirty">{{ t('terms.save') }}</UiButton>
    </form>
    <ConfirmDialog
      v-model:open="leaving"
      :title="t('unsaved.title')"
      :description="t('unsaved.text')"
      :confirm-label="t('unsaved.leave')"
      @confirm="leave"
    />
  </section>
</template>
