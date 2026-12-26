<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The figures of Anlage AVEÜR of a year, by line of the form.
const props = defineProps<{ businessId: string; year: number }>()
const { t } = useI18n()
const localePath = useLocalePath()
const { money } = useFormat()

const schedule = useAssetScheduleQuery(props.businessId, () => props.year)
// An empty schedule keeps its notices, so the empty state is part of the content.
const status = useViewState(schedule, 1)
const figures = computed(() => schedule.data.value?.figures)
const sections = computed(() => assetSections(figures.value?.rows ?? []))
const notFilled = computed(() => assetLinesNotFilled(props.year))
const place = (line: number, code: string) =>
  `${t('taxYear.line', { line })} · ${t('taxYear.code', { code })}`
</script>

<template>
  <section class="flex flex-col gap-3" aria-labelledby="asset-schedule">
    <h2 id="asset-schedule" class="font-semibold">{{ t('assetSchedule.title') }}</h2>
    <SectionState
      :status="status"
      :error="schedule.error.value"
      empty-title=""
      empty-text=""
      @retry="schedule.refetch()"
    >
      <div v-if="figures && schedule.data.value" class="flex flex-col gap-3">
        <UiAlert role="note">
          <UiAlertTitle>{{ t('assetSchedule.notices.title') }}</UiAlertTitle>
          <UiAlertDescription>
            <ul class="flex list-disc flex-col gap-1 pl-4 wrap-anywhere">
              <li v-if="figures.checked">
                {{ t('assetSchedule.notices.checked', { source: figures.source }) }}
              </li>
              <template v-else-if="figures.source">
                <li>{{ t('assetSchedule.notices.copy', { source: figures.source }) }}</li>
                <li>{{ t('assetSchedule.notices.copyReason') }}</li>
              </template>
              <li v-else>{{ t('assetSchedule.notices.noForm') }}</li>
              <li v-if="schedule.data.value.closed && !schedule.data.value.stored">
                {{ t('assetSchedule.notices.computed') }}
              </li>
              <template v-if="figures.source">
                <li>{{ t('assetSchedule.notices.notFilled', { lines: notFilled.lines }) }}</li>
                <li v-if="notFilled.vehicleQuestion">
                  {{ t('assetSchedule.notices.vehicleQuestion', { line: notFilled.vehicleQuestion }) }}
                </li>
              </template>
              <li>{{ t('assetSchedule.notices.lowValue') }}</li>
            </ul>
          </UiAlertDescription>
        </UiAlert>

        <UiEmpty v-if="sections.length === 0" class="border border-dashed">
          <UiEmptyHeader>
            <UiEmptyTitle>{{ t('assetSchedule.empty.title') }}</UiEmptyTitle>
            <UiEmptyDescription>{{ t('assetSchedule.empty.text') }}</UiEmptyDescription>
          </UiEmptyHeader>
          <UiButton as-child variant="outline" class="max-md:h-11">
            <NuxtLink :to="localePath(`/businesses/${businessId}/assets`)">
              {{ t('assetSchedule.empty.action') }}
            </NuxtLink>
          </UiButton>
        </UiEmpty>

        <div v-for="section in sections" :key="section.id" class="flex flex-col gap-2">
          <h3 :id="`assets-${section.id}`" class="text-sm font-semibold">
            {{ t(assetSectionKey(section.section), { year: String(section.poolYear) }) }}
          </h3>
          <ul class="divide-y rounded-lg border bg-card" :aria-labelledby="`assets-${section.id}`">
            <li
              v-for="row in section.rows"
              :key="row.item"
              class="flex flex-wrap items-start justify-between gap-3 p-4"
            >
              <div class="flex min-w-0 flex-col">
                <span class="font-medium break-words">{{ t(assetItemKey(row)) }}</span>
                <span v-if="row.line" class="text-sm">{{ place(row.line, row.code) }}</span>
                <span v-if="row.label" lang="de" class="text-sm break-words text-muted-foreground">
                  {{ row.label }}
                </span>
              </div>
              <span class="ml-auto font-medium tabular-nums">{{ money(row.amount_cents) }}</span>
            </li>
          </ul>
        </div>
      </div>
    </SectionState>
  </section>
</template>
