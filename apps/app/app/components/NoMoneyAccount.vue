<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// Says in a dialog that money needs an account first, and who creates one.
defineProps<{ businessId: string; manages: boolean }>()
const { t } = useI18n()
const localePath = useLocalePath()
</script>

<template>
  <p class="text-sm">
    {{ manages ? t('accounts.missingOwner') : t('accounts.missingMember') }}
    <NuxtLink
      v-if="manages"
      :to="localePath(`/businesses/${businessId}/settings?tab=accounts`)"
      class="inline-block py-1 underline"
    >
      {{ t('accounts.toSettings') }}
    </NuxtLink>
  </p>
</template>
