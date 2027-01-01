<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Ellipsis, FileUp, Plus, Search } from '@lucide/vue'

// Every invoice by month. The filters and the open invoice are in the address, so that a reload,
// the way back and a shared link show the same.
const { t, locale } = useI18n()
const localePath = useLocalePath()
const { money } = useFormat()
const route = useRoute()
const router = useRouter()
const businessId = useBusinessId().value
useHead({ title: () => t('invoices.title') })

const business = useBusinessQuery(businessId)
const query = useInvoicesQuery(businessId)
const items = computed(() => query.data.value ?? [])
const writes = computed(() => canWrite(business.data.value?.role))
const manages = computed(() => canManage(business.data.value?.role))
const combined = useCombinedState(query, business)
const status = computed<ViewStatus>(() => {
  if (combined.status.value === 'loading') return 'loading'
  if (items.value.length) return 'content'
  return combined.status.value === 'error' ? 'error' : 'empty'
})

const years = computed(() => issueYears(items.value))
const view = computed(() => readListQuery(route.query, years.value))
const change = (values: Record<string, string | undefined>) =>
  router.replace({ path: route.path, query: { ...route.query, ...values } })

// The field follows each key. The address follows the field.
const search = ref(view.value.search)
watch(search, (value) => {
  if (value !== view.value.search) void change({ q: value || undefined })
})
watch(
  () => view.value.search,
  (value) => (search.value = value),
)
function choose(value: unknown) {
  // A second press on the chosen filter keeps it.
  if (typeof value === 'string' && value) void change({ state: value === 'all' ? undefined : value })
}
const year = computed({
  get: () => String(view.value.year),
  set: (value) => void change({ year: value === String(years.value[0]) ? undefined : value }),
})
const reset = () => change({ q: undefined, state: undefined, year: 'all' })

const found = computed(() =>
  items.value.filter((item) => inYear(item, view.value.year) && matchesSearch(item, view.value.search)),
)
const counts = computed(() => ({
  draft: found.value.filter((item) => matchesFilter(item, 'draft')).length,
  open: found.value.filter((item) => matchesFilter(item, 'open')).length,
}))
const groups = computed(() =>
  groupInvoices(found.value.filter((item) => matchesFilter(item, view.value.filter))).map((group) => ({
    ...group,
    title:
      group.key === 'drafts'
        ? t('invoiceList.drafts')
        : formatMonth(group.key, locale.value, view.value.year === 'all'),
  })),
)
const summary = computed(() => {
  if (status.value !== 'content') return undefined
  const totals = openTotals(items.value, todayInBerlin())
  if (!totals.open) return t('invoiceList.summaryNone')
  const amounts = { open: money(totals.open), overdue: money(totals.overdue) }
  return totals.overdue ? t('invoiceList.summary', amounts) : t('invoiceList.summaryOpen', amounts)
})

const create = computed(() => localePath(`/businesses/${businessId}/invoices/new`))
const importPdfs = computed(() => localePath(`/businesses/${businessId}/import-pdfs?from=invoices`))

// The panel keeps its content while it closes.
const shown = ref(view.value.selected)
const open = (id: string) => ({
  path: route.path,
  query: { ...route.query, invoice: id },
  // The panel goes back to this entry when it closes.
  state: { uiDetailPanelFrom: route.fullPath },
})
watch(
  () => view.value.selected,
  (now, before) => {
    if (now) shown.value = now
    else if (before) focusRow(before)
  },
)
// The focus goes back to the row, also after the address opened the panel. The row can take it only
// when the panel is gone.
function focusRow(id: string) {
  const { path } = route
  const until = performance.now() + 2000
  function attempt() {
    if (route.path !== path || view.value.selected || performance.now() > until) return
    const target =
      document.querySelector<HTMLElement>(`[data-invoice="${CSS.escape(id)}"]`) ??
      document.querySelector<HTMLElement>('main h1')
    if (!target || target.closest('[inert]')) requestAnimationFrame(attempt)
    else target.focus()
  }
  requestAnimationFrame(attempt)
}
</script>

<template>
  <ViewFrame
    one-action
    :title="t('invoices.title')"
    :description="summary"
    :status="status"
    :error="combined.error.value"
    :empty-title="t('invoices.empty.title')"
    :empty-text="writes ? t('invoices.empty.text') : t('invoices.empty.readOnly')"
    @retry="combined.retry"
  >
    <template v-if="writes" #actions>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="create">
          <Plus aria-hidden="true" />
          {{ t('invoices.create') }}
        </NuxtLink>
      </UiButton>
    </template>
    <template v-if="manages" #empty-action>
      <UiButton as-child variant="outline" class="max-md:h-11">
        <NuxtLink :to="importPdfs">{{ t('pdfImport.title') }}</NuxtLink>
      </UiButton>
    </template>

    <div class="flex flex-wrap items-center gap-2.5">
      <UiInputGroup
        class="w-full bg-transparent! max-md:h-11 @3xl/page-frame:max-w-[32.5rem] @3xl/page-frame:flex-1"
      >
        <UiInputGroupAddon><Search aria-hidden="true" /></UiInputGroupAddon>
        <UiInputGroupInput
          v-model="search"
          type="search"
          :aria-label="t('invoiceList.search')"
          :placeholder="t('invoiceList.search')"
        />
      </UiInputGroup>
      <UiToggleGroup
        type="single"
        class="flex-wrap overflow-hidden rounded-lg border"
        :aria-label="t('invoiceList.filter')"
        :model-value="view.filter"
        @update:model-value="choose"
      >
        <UiToggleGroupItem
          v-for="filter in invoiceFilters"
          :key="filter"
          :value="filter"
          class="px-3.5 font-normal text-foreground hover:text-foreground data-[state=on]:font-semibold max-md:h-11"
        >
          {{ t(`invoiceList.filters.${filter}`) }}
          <template v-if="(filter === 'draft' || filter === 'open') && counts[filter]">
            {{ counts[filter] }}
          </template>
        </UiToggleGroupItem>
      </UiToggleGroup>
      <UiNativeSelect
        v-if="years.length"
        v-model="year"
        class="field-sizing-content bg-transparent! max-md:h-11"
        :aria-label="t('invoiceList.year')"
      >
        <UiNativeSelectOption v-for="item in years" :key="item" :value="String(item)">{{
          item
        }}</UiNativeSelectOption>
        <UiNativeSelectOption value="all">{{ t('invoiceList.allYears') }}</UiNativeSelectOption>
      </UiNativeSelect>
      <UiDropdownMenu v-if="manages">
        <UiDropdownMenuTrigger as-child>
          <UiButton variant="ghost" size="icon" class="max-md:size-11" :aria-label="t('invoiceList.more')">
            <Ellipsis aria-hidden="true" />
          </UiButton>
        </UiDropdownMenuTrigger>
        <UiDropdownMenuContent align="end">
          <UiDropdownMenuItem as-child class="max-md:min-h-11">
            <NuxtLink :to="importPdfs"><FileUp aria-hidden="true" />{{ t('pdfImport.title') }}</NuxtLink>
          </UiDropdownMenuItem>
        </UiDropdownMenuContent>
      </UiDropdownMenu>
    </div>

    <section v-for="group in groups" :key="group.key" :aria-labelledby="`group-${group.key}`">
      <h2 :id="`group-${group.key}`" class="mb-2 px-0.5 text-sm font-semibold">{{ group.title }}</h2>
      <ul class="divide-y overflow-hidden rounded-xl border bg-card">
        <li v-for="invoice in group.items" :key="invoice.id">
          <InvoiceRow :invoice="invoice" :to="open(invoice.id)" :selected="invoice.id === view.selected" />
        </li>
      </ul>
    </section>
    <UiEmpty v-if="!groups.length" class="border border-dashed">
      <UiEmptyHeader>
        <UiEmptyTitle>{{ t('invoiceList.none.title') }}</UiEmptyTitle>
        <UiEmptyDescription>{{ t('invoiceList.none.text') }}</UiEmptyDescription>
      </UiEmptyHeader>
      <UiEmptyContent>
        <UiButton variant="outline" class="max-md:h-11" @click="reset">{{
          t('invoiceList.none.reset')
        }}</UiButton>
      </UiEmptyContent>
    </UiEmpty>

    <template #dialogs>
      <InvoicePanel
        v-if="shown"
        :key="shown"
        :business-id="businessId"
        :invoice-id="shown"
        :summary="items.find((item) => item.id === shown)"
      />
    </template>
  </ViewFrame>
</template>
