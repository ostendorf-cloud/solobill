<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  Boxes,
  CalendarCheck,
  ClipboardList,
  Coins,
  FileText,
  House,
  Landmark,
  ReceiptText,
  Users,
} from '@lucide/vue'
import type { Component } from 'vue'
import { useSidebar } from '#ui/components/ui/sidebar'

const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
const businessId = useBusinessId()
const overview = useOverviewQuery(businessId)

const root = computed(() => localePath(`/businesses/${businessId.value}`))
const entry = (path: string, icon: Component, label: string) => {
  const to = path ? `${root.value}/${path}` : root.value
  const here = route.path.replace(/\/$/, '')
  return {
    id: path || 'overview',
    to,
    icon,
    label,
    active: here === to || (!!path && here.startsWith(`${to}/`)),
  }
}
const groups = computed(() => [
  { id: 'start', entries: [entry('', House, t('nav.overview'))] },
  {
    id: 'sales',
    label: t('nav.sales'),
    entries: [
      entry('invoices', FileText, t('nav.invoices')),
      entry('quotes', ClipboardList, t('nav.quotes')),
      entry('customers', Users, t('nav.customers')),
    ],
  },
  {
    id: 'bookkeeping',
    label: t('nav.bookkeeping'),
    entries: [
      entry('bank', Landmark, t('nav.bank')),
      entry('expenses', ReceiptText, t('nav.expenses')),
      entry('other-income', Coins, t('nav.otherIncome')),
      entry('assets', Boxes, t('nav.assets')),
    ],
  },
  {
    id: 'closing',
    label: t('nav.closing'),
    entries: [entry('tax-years', CalendarCheck, t('nav.taxYears'))],
  },
])
// What waits: the tasks of the overview and the transactions that are not settled.
const counts = computed<Record<string, { count: number; text: string } | undefined>>(() => {
  const data = overview.data.value?.pages[0]
  if (!data) return {}
  const [tasks, open] = [data.task_count, data.open_bank_transaction_count]
  return {
    overview: tasks ? { count: tasks, text: t('nav.tasks', { count: tasks }, tasks) } : undefined,
    bank: open ? { count: open, text: t('nav.transactions', { count: open }, open) } : undefined,
  }
})

// The sheet of a phone closes when the person has chosen a page, also the one that is open.
const { setOpenMobile } = useSidebar()
watch(
  () => route.fullPath,
  () => setOpenMobile(false),
)
</script>

<template>
  <UiSidebar collapsible="offcanvas" role="complementary" :aria-label="t('nav.sidebar')">
    <UiSidebarHeader class="gap-3">
      <div class="flex items-center gap-2 px-2 pt-2">
        <BrandMark />
        <span class="text-base font-semibold">{{ t('app.name') }}</span>
      </div>
      <BusinessSwitcher />
    </UiSidebarHeader>
    <UiSidebarContent>
      <CustomSidebarNavigation
        :label="t('nav.label')"
        :groups="groups"
        class="[&_[data-sidebar=group]:not(:first-child)]:pt-4 [&_[data-sidebar=group]]:py-0 [&_[data-sidebar=menu]]:gap-0 [&_[data-sidebar=menu-button]]:h-auto [&_[data-sidebar=menu-button]]:min-h-[2.125rem] [&_[data-sidebar=menu-button]]:max-md:min-h-11"
        @click="setOpenMobile(false)"
      >
        <template #trailing="{ entry: item }">
          <template v-if="counts[item.id]">
            <span
              class="ml-auto rounded-full bg-primary/15 dark:bg-primary/10 px-2 text-xs font-semibold text-primary tabular-nums"
              aria-hidden="true"
              >{{ counts[item.id]!.count }}</span
            >
            <span class="sr-only">{{ counts[item.id]!.text }}</span>
          </template>
        </template>
      </CustomSidebarNavigation>
    </UiSidebarContent>
    <UiSidebarFooter>
      <div class="px-2">
        <LegalLinks />
      </div>
      <UserMenu />
    </UiSidebarFooter>
    <CustomSidebarRail :label="t('nav.toggle')" />
  </UiSidebar>
</template>
