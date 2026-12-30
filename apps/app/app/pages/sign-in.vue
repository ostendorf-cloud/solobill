<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
definePageMeta({ layout: 'blank' })
const { t } = useI18n()
useHead({ title: () => t('signIn.title') })
</script>

<template>
  <CustomPageFrame kind="full">
    <AccountPanel mode="sign-in" />
    <div class="mt-6 flex justify-center"><LegalLinks /></div>
  </CustomPageFrame>
</template>
