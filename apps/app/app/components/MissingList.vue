<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// What an e-invoice still lacks, each entry with the page where it is filled in.
const props = defineProps<{ missing: string[]; businessId: string; customerId: string }>()
const { t } = useI18n()
const localePath = useLocalePath()

const places = {
  seller: () => localePath(`/businesses/${props.businessId}/settings?tab=business`),
  customer: () => localePath(`/businesses/${props.businessId}/customers/${props.customerId}`),
}
const entries = computed(() => props.missing.map(missingEntry))
</script>

<template>
  <ul class="list-disc pl-5">
    <li v-for="entry in entries" :key="entry.path">
      <span v-if="entry.rule">{{ t('eInvoice.rule', { rule: entry.rule }) }}</span>
      <NuxtLink
        v-else-if="entry.place !== 'invoice'"
        :to="places[entry.place]()"
        class="underline underline-offset-4"
      >
        {{ t(`eInvoice.place.${entry.place}`, { field: t(entry.nameKey) }) }}
      </NuxtLink>
      <span v-else>{{ t(entry.nameKey) }}</span>
    </li>
  </ul>
</template>
