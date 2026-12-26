<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import { ApiError } from '@solobill/api-client'

// What went wrong with a request: the text of its code and, when the API named fields, each field
// with the place to fix it. The form of a draft says which kind of draft it is.
const props = defineProps<{
  error: unknown
  businessId?: string
  customerId?: string
  draft?: 'invoices' | 'quotes'
}>()
const { t } = useI18n()
const localePath = useLocalePath()

const fields = computed(() =>
  props.error instanceof ApiError && namesFields(props.error)
    ? props.error.fields.map((field) => describeField(field, props.draft))
    : [],
)
const sellerLink = computed(() => localePath(`/businesses/${props.businessId}/settings?tab=business`))
const customerLink = computed(() =>
  localePath(`/businesses/${props.businessId}/customers/${props.customerId}`),
)
</script>

<template>
  <UiAlert v-if="error" variant="destructive" role="alert" tabindex="-1">
    <CircleAlert />
    <UiAlertDescription>
      <p>{{ t(errorMessageKey(error), errorMessageParams(error)) }}</p>
      <ul v-if="fields.length > 0" class="mt-2 flex list-disc flex-col gap-1 pl-4">
        <li v-for="field in fields" :key="field.path">
          <span class="font-medium">
            <template v-if="field.line">{{ t('fieldPlace.line', { number: field.line }) }}: </template>
            <template v-else-if="field.place === 'seller'">{{ t('fieldPlace.seller') }}: </template>
            <template v-else-if="field.place === 'customer'">{{ t('fieldPlace.customer') }}: </template>
            {{ t(field.nameKey, { path: field.path }) }}
          </span>
          {{ t(field.codeKey) }}
          <template v-if="businessId && field.place === 'seller'">
            <NuxtLink :to="sellerLink" class="inline-block py-1 underline">{{
              t('fieldHint.seller')
            }}</NuxtLink>
          </template>
          <template v-else-if="businessId && customerId && field.place === 'customer'">
            <NuxtLink :to="customerLink" class="inline-block py-1 underline">{{
              t('fieldHint.customer')
            }}</NuxtLink>
          </template>
          <template v-else-if="draft && field.place === 'invoice'">{{ t('fieldHint.invoice') }}</template>
        </li>
      </ul>
    </UiAlertDescription>
  </UiAlert>
</template>
