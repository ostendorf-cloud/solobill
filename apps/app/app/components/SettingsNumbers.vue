<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Business } from '@solobill/api-client'

const props = defineProps<{ business: Business }>()
const { t } = useI18n()
const notify = useNotify()
const query = useNumberSeriesQuery(props.business.id!)
const items = computed(() => query.data.value ?? [])
const status = useViewState(query, () => items.value.length)
const manages = computed(() => canManage(props.business.role))

const open = ref(false)
const year = ref('')
const last = ref('')
const errors = ref<Record<string, string>>({})
const { busy, failure, run } = useAction()
const { setNumberSeries } = useMutations()

function start() {
  year.value = String(new Date().getFullYear())
  last.value = ''
  errors.value = {}
  failure.value = null
  open.value = true
}

async function submit() {
  errors.value = {}
  const yearValue = /^\d{4}$/.test(year.value.trim()) ? Number(year.value) : 0
  if (yearValue < 2000 || yearValue > 2999) errors.value.year = messageKey('form.year')
  const lastValue = /^\d{1,8}$/.test(last.value.trim()) ? Number(last.value) : 0
  if (lastValue < 1) errors.value.last = messageKey('form.number')
  if (Object.keys(errors.value).length > 0) return
  if (await run(() => setNumberSeries(props.business.id!, yearValue, lastValue))) {
    open.value = false
    notify.success(t('numbers.saved'))
  }
}
</script>

<template>
  <CustomSettingsCard :title="t('settings.tabs.numbers')" :description="t('numbers.text')">
    <section class="flex flex-col gap-4">
      <div v-if="manages" class="flex flex-wrap items-end justify-between gap-3">
        <UiButton class="max-md:h-11" @click="start">{{ t('numbers.enter') }}</UiButton>
      </div>
      <SectionState
        :status="status"
        :error="query.error.value"
        :empty-title="t('numbers.empty.title')"
        :empty-text="t('numbers.empty.text')"
        @retry="query.refetch()"
      >
        <ul class="divide-y rounded-lg border bg-card">
          <li v-for="series in items" :key="series.year" class="flex flex-col gap-1 p-4">
            <h3 class="font-medium">{{ series.year }}</h3>
            <p class="text-sm">{{ t('numbers.last', { number: series.last_number }) }}</p>
            <p class="text-sm break-all">{{ t('numbers.next', { number: series.next_number }) }}</p>
            <p class="text-sm text-muted-foreground">
              {{ t('numbers.issued', { count: series.issued_count }, series.issued_count) }}
            </p>
          </li>
        </ul>
      </SectionState>
      <FormDialog
        v-model:open="open"
        :title="t('numbers.enter')"
        :description="t('numbers.enterText')"
        :submit-label="t('numbers.save')"
        :failure="failure"
        :busy="busy"
        @submit="submit"
      >
        <TextField
          v-model="year"
          inputmode="numeric"
          :label="t('numbers.year')"
          :error="errors.year"
          :maxlength="4"
          required
        />
        <TextField
          v-model="last"
          inputmode="numeric"
          :label="t('numbers.lastLabel')"
          :hint="t('numbers.lastHint')"
          :error="errors.last"
          :maxlength="8"
          required
        />
      </FormDialog>
    </section>
  </CustomSettingsCard>
</template>
