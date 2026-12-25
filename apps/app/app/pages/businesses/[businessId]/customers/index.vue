<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Plus } from '@lucide/vue'

const { t } = useI18n()
const localePath = useLocalePath()
const businessId = useBusinessId().value
useHead({ title: () => t('customers.title') })

const business = useBusinessQuery(businessId)
const query = useCustomersQuery(businessId)
const items = computed(() => query.data.value ?? [])
const writes = computed(() => canWrite(business.data.value?.role))
const listStatus = useViewState(query, () => items.value.length)
const status = computed(() => (business.status.value === 'pending' ? 'loading' : listStatus.value))
const create = computed(() => localePath(`/businesses/${businessId}/customers/new`))
</script>

<template>
  <ViewFrame
    :title="t('customers.title')"
    :status="status"
    :error="query.error.value ?? business.error.value"
    :empty-title="t('customers.empty.title')"
    :empty-text="writes ? t('customers.empty.text') : t('customers.empty.readOnly')"
    @retry="query.refetch()"
  >
    <template v-if="writes" #actions>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="create">
          <Plus aria-hidden="true" />
          {{ t('customers.create') }}
        </NuxtLink>
      </UiButton>
    </template>
    <template v-if="writes" #empty-action>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="create">{{ t('customers.create') }}</NuxtLink>
      </UiButton>
    </template>

    <ul class="divide-y rounded-lg border bg-card">
      <li v-for="customer in items" :key="customer.id">
        <NuxtLink
          :to="localePath(`/businesses/${businessId}/customers/${customer.id}`)"
          class="flex flex-wrap items-center justify-between gap-3 p-4 hover:bg-accent"
        >
          <span class="flex min-w-0 flex-col">
            <span class="font-semibold break-words">{{ customer.name }}</span>
            <span class="text-sm text-muted-foreground">{{ customer.city }}</span>
          </span>
          <UiBadge v-if="customer.archived" variant="secondary">{{ t('customers.archived') }}</UiBadge>
        </NuxtLink>
      </li>
    </ul>
  </ViewFrame>
</template>
