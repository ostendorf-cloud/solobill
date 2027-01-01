<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Building2, Check, ChevronDown, Plus } from '@lucide/vue'

// The business of the address, and the way to another one. A switch opens the overview there.
const { t } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
const businessId = useBusinessId()
const current = useBusinessQuery(businessId)
const businesses = useBusinessesQuery()
const name = computed(
  () =>
    current.data.value?.legal_name ??
    businesses.data.value?.find((item) => item.id === businessId.value)?.legal_name,
)
const to = (id: string) => localePath(`/businesses/${id}`)
</script>

<template>
  <UiDropdownMenu>
    <UiDropdownMenuTrigger as-child>
      <UiButton
        variant="ghost"
        class="h-auto min-h-9 w-full justify-between border px-2 font-normal has-[>svg]:px-2 whitespace-normal max-md:min-h-11"
      >
        <span class="sr-only">{{ t('nav.business') }}</span>
        <span class="min-w-0 text-left wrap-anywhere">{{ name ?? t('businesses.title') }}</span>
        <ChevronDown class="text-muted-foreground" aria-hidden="true" />
      </UiButton>
    </UiDropdownMenuTrigger>
    <UiDropdownMenuContent
      align="start"
      class="w-(--reka-dropdown-menu-trigger-width) max-w-(--reka-dropdown-menu-content-available-width)"
    >
      <UiDropdownMenuItem
        v-for="business in businesses.data.value"
        :key="business.id"
        as-child
        class="max-md:min-h-11"
      >
        <NuxtLink :to="to(business.id!)" :aria-current="business.id === businessId ? 'true' : undefined">
          <span class="min-w-0 flex-1 wrap-anywhere">{{ business.legal_name }}</span>
          <Check v-if="business.id === businessId" aria-hidden="true" />
        </NuxtLink>
      </UiDropdownMenuItem>
      <UiDropdownMenuSeparator v-if="businesses.data.value?.length" />
      <UiDropdownMenuItem as-child class="max-md:min-h-11">
        <NuxtLink :to="localePath('/')">
          <Building2 aria-hidden="true" />
          {{ t('nav.allBusinesses') }}
        </NuxtLink>
      </UiDropdownMenuItem>
      <UiDropdownMenuItem v-if="session.me?.can_create_businesses" as-child class="max-md:min-h-11">
        <NuxtLink :to="localePath({ path: '/', query: { create: null } })">
          <Plus aria-hidden="true" />
          {{ t('businesses.create') }}
        </NuxtLink>
      </UiDropdownMenuItem>
    </UiDropdownMenuContent>
  </UiDropdownMenu>
</template>
