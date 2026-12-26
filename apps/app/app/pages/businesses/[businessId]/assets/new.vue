<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The line of the purchase is in the address, so that a reload keeps it. Without one the form takes
// an asset that was bought before the books.
const { t } = useI18n()
const localePath = useLocalePath()
const route = useRoute()
const businessId = useBusinessId().value

const bookingId = String(route.query.booking ?? '')
const position = Number(route.query.position ?? 1)
const title = bookingId ? t('assets.register') : t('assets.addOlder')
useHead({ title })

const business = useBusinessQuery(businessId)
const purchases = useAssetPurchasesQuery(businessId, bookingId)
const { status, error, retry } = useCombinedState(business, purchases)
const writes = computed(() => canWrite(business.data.value?.role))
const purchase = computed(() =>
  bookingId ? purchases.data.value?.find((line) => line.position === position) : undefined,
)
// Kept, so that the form stays while the list refreshes after the last entry of the line.
const shown = shallowRef(purchase.value)
watchEffect(() => (shown.value ||= purchase.value))
</script>

<template>
  <ViewFrame
    :title="title"
    :status="status"
    :error="error"
    :back="{ to: localePath(`/businesses/${businessId}/assets`), label: t('nav.assets') }"
    @retry="retry"
  >
    <p v-if="!writes" class="text-muted-foreground">{{ t('states.readOnly') }}</p>
    <p v-else-if="bookingId && !shown" class="text-muted-foreground">{{ t('assets.purchaseGone') }}</p>
    <AssetForm v-else :business-id="businessId" :purchase="shown" />
  </ViewFrame>
</template>
