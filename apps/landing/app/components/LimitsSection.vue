<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleMinus, Scale } from '@lucide/vue'

// What the product leaves out, from CONCEPT.md, and what a person has to check before relying on
// it. The keys are written out, so the check for unused keys sees them.
const { t } = useI18n()
const links = useSiteLinks()
const limits = ['limits.hosted', 'limits.bookkeeping', 'limits.corrections', 'limits.currency', 'limits.mail']
</script>

<template>
  <section aria-labelledby="limits" class="section-edge px-4 py-20 sm:px-6 sm:py-28">
    <SectionHeading id="limits" :eyebrow="t('limits.eyebrow')" :icon="Scale" :title="t('limits.title')" />
    <ul class="mx-auto mt-10 flex max-w-xl flex-col gap-3">
      <li v-for="limit in limits" :key="limit" class="flex gap-3">
        <CircleMinus class="mt-1 size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        <span>{{ t(limit) }}</span>
      </li>
    </ul>
    <p class="mx-auto mt-10 max-w-2xl text-center text-muted-foreground text-pretty">
      {{ t('limits.advice') }}
      <a v-if="links.taxAdvisor" :href="links.taxAdvisor" class="underline underline-offset-4">{{
        t('limits.adviceLink')
      }}</a>
    </p>
  </section>
</template>
