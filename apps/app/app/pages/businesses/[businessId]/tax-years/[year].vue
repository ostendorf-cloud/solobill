<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
const businessId = useBusinessId().value

const thisYear = Number(todayInBerlin().slice(0, 4))
const year = computed(() => parseTaxYear(route.params.year) ?? thisYear - 1)
useHead({ title: () => t('taxYear.title', { year: String(year.value) }) })

const yearText = computed({
  get: () => String(year.value),
  set: (value) => void navigateTo(localePath(`/businesses/${businessId}/tax-years/${value}`)),
})
const yearOptions = computed(() => {
  const years = Array.from({ length: thisYear - 2019 }, (_, index) => thisYear - index)
  if (!years.includes(year.value)) years.push(year.value)
  return years.sort((a, b) => b - a).map((value) => ({ value: String(value), label: String(value) }))
})

const business = useBusinessQuery(businessId)
const statement = useStatementQuery(businessId, year)
const { status, error, retry } = useCombinedState(business, statement)
const role = computed(() => business.data.value?.role)
const closed = computed(() => statement.data.value?.closed ?? false)
</script>

<template>
  <ViewFrame
    :title="t('taxYear.title', { year: yearText })"
    :description="t('taxYear.text')"
    :status="status"
    :error="error"
    @retry="retry"
  >
    <template #actions>
      <UiBadge v-if="closed" variant="secondary">{{ t('taxYear.closedBadge') }}</UiBadge>
      <div class="w-32">
        <SelectField v-model="yearText" :label="t('taxYear.year')" :options="yearOptions" />
      </div>
    </template>

    <template v-if="statement.data.value">
      <TaxYearStatement :business-id="businessId" :year="year" :figures="statement.data.value.figures" />
      <TaxYearAssets :key="`assets-${year}`" :business-id="businessId" :year="year" />
      <TaxYearManual
        :key="`manual-${year}`"
        :business-id="businessId"
        :year="year"
        :writes="canWrite(role) && !closed"
      />
    </template>
    <template v-if="statement.data.value" #aside>
      <TaxYearTurn :key="`turn-${year}`" :business-id="businessId" :year="year" :writes="canWrite(role)" />
      <TaxYearFiled
        :key="`filed-${year}`"
        :business-id="businessId"
        :year="year"
        :writes="canWrite(role) && !closed"
      />
      <TaxYearClose :key="`close-${year}`" :business-id="businessId" :year="year" :owner="canManage(role)" />
    </template>
  </ViewFrame>
</template>
