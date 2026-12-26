<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { disposalKinds, type Asset, type DisposalKind } from '@solobill/api-client'

// Records that an asset left the business. The money of a sale is booked as other income.
const props = defineProps<{ businessId: string; asset: Asset }>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const notify = useNotify()
const { disposeAsset } = useMutations()
const { busy, failure, run } = useAction()

const kind = ref<string>('sale')
const date = ref('')
const value = ref('')
const errors = ref<Record<string, string>>({})
const kindOptions = computed(() => disposalKinds.map((v) => ({ value: v, label: t(`disposalKind.${v}`) })))

watch(open, (opened) => {
  if (!opened) return
  kind.value = 'sale'
  date.value = todayInBerlin()
  value.value = ''
  errors.value = {}
  failure.value = null
})

async function submit() {
  const found: Record<string, string> = {}
  const cents = parseDecimal(value.value, locale.value, 2)
  if (!date.value) found.date = messageKey('form.required')
  if (kind.value === 'withdrawal' && cents === null) found.value = messageKey('assets.valueOff')
  errors.value = found
  if (Object.keys(found).length > 0) return
  const done = await run(() =>
    disposeAsset(props.businessId, props.asset.id, {
      kind: kind.value as DisposalKind,
      disposed_on: date.value,
      ...(kind.value === 'withdrawal' ? { value_cents: cents! } : {}),
    }),
  )
  if (!done) return
  open.value = false
  notify.success(t('assets.disposed'))
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('assets.dispose')"
    :description="t('assets.disposeText')"
    :submit-label="t('assets.dispose')"
    :failure="failure"
    :busy="busy"
    @submit="submit"
  >
    <SelectField v-model="kind" :label="t('fields.disposalKind')" :options="kindOptions" />
    <p v-if="kind === 'sale'" class="text-sm">{{ t('assets.saleHint') }}</p>
    <p v-if="asset.method === 'pool'" class="text-sm">{{ t('assets.poolStays') }}</p>
    <TextField v-model="date" type="date" :label="t('fields.disposedOn')" :error="errors.date" required />
    <TextField
      v-if="kind === 'withdrawal'"
      v-model="value"
      inputmode="decimal"
      :label="t('fields.value')"
      :hint="t('assets.withdrawalHint')"
      :error="errors.value"
      required
    />
  </FormDialog>
</template>
