<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
definePageMeta({ layout: 'blank' })
const { t } = useI18n()
useHead({ title: () => t('signIn.title') })
</script>

<template>
  <section class="flex flex-col gap-6">
    <h1 tabindex="-1" class="text-xl font-semibold outline-none">{{ t('signIn.title') }}</h1>
    <p class="text-muted-foreground">{{ t('signIn.text') }}</p>
    <AccountPanel mode="sign-in" />
    <LegalLinks />
  </section>
</template>
