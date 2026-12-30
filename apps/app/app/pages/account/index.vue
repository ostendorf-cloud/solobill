<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'

// The account of the person, apart from any business.
definePageMeta({ layout: 'blank' })
const { t } = useI18n()
const localePath = useLocalePath()
useHead({ title: () => t('account.title') })
</script>

<template>
  <CustomPageFrame kind="full">
    <div class="flex flex-col gap-6">
      <NuxtLink :to="localePath('/')" class="flex items-center gap-2 self-start py-1 underline">
        <ArrowLeft class="size-4" aria-hidden="true" />
        {{ t('account.back') }}
      </NuxtLink>
      <h1 tabindex="-1" class="text-xl font-semibold outline-none">{{ t('account.title') }}</h1>
      <AccountPanel mode="account" />
      <LegalLinks />
    </div>
  </CustomPageFrame>
</template>
