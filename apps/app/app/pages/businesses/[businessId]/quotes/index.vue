<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Plus } from '@lucide/vue'

const { t } = useI18n()
const localePath = useLocalePath()
const { money, day } = useFormat()
const businessId = useBusinessId().value
useHead({ title: () => t('quotes.title') })

const business = useBusinessQuery(businessId)
const query = useQuotesQuery(businessId)
const items = computed(() => query.data.value ?? [])
const writes = computed(() => canWrite(business.data.value?.role))
const combined = useCombinedState(query, business)
const status = computed<ViewStatus>(() => {
  if (combined.status.value === 'loading') return 'loading'
  if (items.value.length) return 'content'
  return combined.status.value === 'error' ? 'error' : 'empty'
})
const create = computed(() => localePath(`/businesses/${businessId}/quotes/new`))
</script>

<template>
  <ViewFrame
    :title="t('quotes.title')"
    :status="status"
    :error="combined.error.value"
    :empty-title="t('quotes.empty.title')"
    :empty-text="writes ? t('quotes.empty.text') : t('quotes.empty.readOnly')"
    @retry="combined.retry"
  >
    <template v-if="writes" #actions>
      <UiButton v-if="canManage(business.data.value?.role)" variant="outline" as-child class="max-md:h-11">
        <NuxtLink :to="localePath(`/businesses/${businessId}/import-pdfs?from=quotes`)">{{
          t('pdfImport.title')
        }}</NuxtLink>
      </UiButton>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="create">
          <Plus aria-hidden="true" />
          {{ t('quotes.create') }}
        </NuxtLink>
      </UiButton>
    </template>
    <template v-if="writes" #empty-action>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="create">{{ t('quotes.create') }}</NuxtLink>
      </UiButton>
    </template>

    <ul class="divide-y rounded-lg border bg-card">
      <li v-for="quote in items" :key="quote.id">
        <NuxtLink
          :to="localePath(`/businesses/${businessId}/quotes/${quote.id}`)"
          class="flex flex-wrap items-center justify-between gap-3 p-4 hover:bg-accent"
        >
          <span class="flex min-w-0 flex-col">
            <span class="font-semibold break-words">{{ quote.number || t('invoices.draftNoNumber') }}</span>
            <span class="text-sm break-words">{{ quote.customer_name }}</span>
            <span v-if="quote.issue_date" class="text-sm text-muted-foreground">
              {{ t('invoices.issuedOn', { date: day(quote.issue_date) }) }}
            </span>
          </span>
          <span class="flex flex-wrap items-center gap-3">
            <UiBadge v-if="quote.imported" variant="outline">{{ t('badge.imported') }}</UiBadge>
            <UiBadge v-if="quote.imported_quote_status" variant="outline">{{
              t(`pdfImport.${quote.imported_quote_status}`)
            }}</UiBadge>
            <UiBadge :variant="quote.state === 'issued' ? 'default' : 'secondary'">
              {{ t(`invoiceState.${quote.state}`) }}
            </UiBadge>
            <span class="font-medium tabular-nums">{{ money(quote.gross_cents) }}</span>
          </span>
        </NuxtLink>
      </li>
    </ul>
  </ViewFrame>
</template>
