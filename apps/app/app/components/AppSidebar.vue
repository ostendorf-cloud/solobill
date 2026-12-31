<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  ArrowLeftRight,
  Boxes,
  CalendarCheck,
  ClipboardList,
  Coins,
  FileText,
  Landmark,
  Receipt,
  Settings,
  Users,
} from '@lucide/vue'
import { useSidebar } from '#ui/components/ui/sidebar'

const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
const businessId = useBusinessId()
const { data: business } = useBusinessQuery(businessId)

const items = [
  { path: 'invoices', icon: FileText, labelKey: 'nav.invoices' },
  { path: 'quotes', icon: ClipboardList, labelKey: 'nav.quotes' },
  { path: 'other-income', icon: Coins, labelKey: 'nav.otherIncome' },
  { path: 'expenses', icon: Receipt, labelKey: 'nav.expenses' },
  { path: 'bank', icon: Landmark, labelKey: 'nav.bank' },
  { path: 'assets', icon: Boxes, labelKey: 'nav.assets' },
  { path: 'tax-years', icon: CalendarCheck, labelKey: 'nav.taxYears' },
  { path: 'customers', icon: Users, labelKey: 'nav.customers' },
  { path: 'settings', icon: Settings, labelKey: 'nav.settings' },
]
const to = (path: string) => localePath(`/businesses/${businessId.value}/${path}`)
// The sheet of a phone closes when the person has chosen a page.
const { setOpenMobile } = useSidebar()
watch(
  () => route.fullPath,
  () => setOpenMobile(false),
)
const active = (path: string) => route.path === to(path) || route.path.startsWith(`${to(path)}/`)
</script>

<template>
  <UiSidebar collapsible="offcanvas" role="complementary" :aria-label="t('nav.sidebar')">
    <UiSidebarHeader>
      <div class="flex items-center gap-2 px-2 py-1.5">
        <BrandMark />
        <span class="text-base font-semibold">{{ t('app.name') }}</span>
      </div>
      <p v-if="business" class="px-2 text-sm break-words text-muted-foreground">{{ business.legal_name }}</p>
    </UiSidebarHeader>
    <UiSidebarContent>
      <UiSidebarGroup>
        <UiSidebarGroupContent>
          <nav :aria-label="t('nav.label')">
            <UiSidebarMenu>
              <UiSidebarMenuItem v-for="item in items" :key="item.path">
                <UiSidebarMenuButton
                  as-child
                  :is-active="active(item.path)"
                  class="h-auto min-h-9 max-md:min-h-11"
                >
                  <NuxtLink :to="to(item.path)">
                    <component :is="item.icon" aria-hidden="true" />
                    <span>{{ t(item.labelKey) }}</span>
                  </NuxtLink>
                </UiSidebarMenuButton>
              </UiSidebarMenuItem>
              <UiSidebarMenuItem>
                <UiSidebarMenuButton as-child class="h-auto min-h-9 max-md:min-h-11">
                  <NuxtLink :to="localePath('/')">
                    <ArrowLeftRight aria-hidden="true" />
                    <span>{{ t('nav.businesses') }}</span>
                  </NuxtLink>
                </UiSidebarMenuButton>
              </UiSidebarMenuItem>
            </UiSidebarMenu>
          </nav>
        </UiSidebarGroupContent>
      </UiSidebarGroup>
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
