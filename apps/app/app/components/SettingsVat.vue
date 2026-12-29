<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { vatRegimes, type Business, type VatRegime, type VatRegimePeriod } from '@solobill/api-client'

const props = defineProps<{ business: Business }>()
const { t } = useI18n()
const notify = useNotify()
const { day } = useFormat()
const query = useVatPeriodsQuery(props.business.id!)
const items = computed(() => query.data.value ?? [])
const status = useViewState(query, () => items.value.length)
const manages = computed(() => canManage(props.business.role))

const open = ref(false)
const replaces = shallowRef<VatRegimePeriod | null>(null)
const regime = ref('')
const validFrom = ref('')
const note = ref('')
const errors = ref<Record<string, string>>({})
const { busy, failure, run } = useAction()
const { addVatPeriod } = useMutations()

const options = computed(() => [
  { value: '', label: t('vat.choose') },
  ...vatRegimes.map((value) => ({ value, label: t(`vatRegime.${value}`) })),
])

function start(period: VatRegimePeriod | null) {
  replaces.value = period
  regime.value = period?.regime ?? ''
  validFrom.value = period?.valid_from ?? ''
  note.value = ''
  errors.value = {}
  failure.value = null
  open.value = true
}

async function submit() {
  errors.value = {}
  if (!regime.value) errors.value.regime = messageKey('form.required')
  if (!validFrom.value) errors.value.valid_from = messageKey('form.required')
  if (Object.keys(errors.value).length > 0) return
  const done = await run(() =>
    addVatPeriod(props.business.id!, {
      regime: regime.value as VatRegime,
      valid_from: validFrom.value,
      note: note.value.trim(),
      ...(replaces.value ? { supersedes_id: replaces.value.id } : {}),
    }),
  )
  if (done) {
    open.value = false
    notify.success(t('vat.added'))
  }
}
</script>

<template>
  <CustomSettingsCard :title="t('settings.tabs.vat')" :description="t('vat.text')">
    <section class="flex flex-col gap-4">
      <div v-if="manages" class="flex flex-wrap items-end justify-between gap-3">
        <UiButton class="max-md:h-11" @click="start(null)">
          <Plus aria-hidden="true" />
          {{ t('vat.add') }}
        </UiButton>
      </div>
      <SectionState
        :status="status"
        :error="query.error.value"
        :empty-title="t('vat.empty.title')"
        :empty-text="manages ? t('vat.empty.text') : t('states.ownerOnly')"
        @retry="query.refetch()"
      >
        <ul class="divide-y rounded-lg border bg-card">
          <li
            v-for="period in items"
            :key="period.id"
            class="flex flex-wrap items-start justify-between gap-3 p-4"
          >
            <div class="min-w-0">
              <p class="font-medium">{{ t(`vatRegime.${period.regime}`) }}</p>
              <p class="text-sm">{{ t('vat.from', { date: day(period.valid_from) }) }}</p>
              <p v-if="period.note" class="text-sm break-words text-muted-foreground">{{ period.note }}</p>
            </div>
            <UiBadge v-if="period.superseded" variant="secondary">{{ t('vat.superseded') }}</UiBadge>
            <UiButton v-else-if="manages" variant="outline" class="max-md:h-11" @click="start(period)">
              {{ t('vat.replace') }}
              <span class="sr-only">{{ t('vat.from', { date: day(period.valid_from) }) }}</span>
            </UiButton>
          </li>
        </ul>
      </SectionState>
      <FormDialog
        v-model:open="open"
        :title="replaces ? t('vat.replaceTitle', { date: day(replaces.valid_from) }) : t('vat.add')"
        :description="replaces ? t('vat.replaceText') : t('vat.addText')"
        :submit-label="replaces ? t('vat.replace') : t('vat.add')"
        :failure="failure"
        :busy="busy"
        @submit="submit"
      >
        <SelectField
          v-model="regime"
          :label="t('vat.regime')"
          :hint="t('vat.regimeHint')"
          :options="options"
          :error="errors.regime"
        />
        <TextField
          v-model="validFrom"
          type="date"
          :label="t('vat.validFrom')"
          :error="errors.valid_from"
          required
        />
        <TextField v-model="note" :label="t('vat.note')" :hint="t('vat.noteHint')" :maxlength="500" />
      </FormDialog>
    </section>
  </CustomSettingsCard>
</template>
