<script setup lang="ts">
import { GovueCard, useLanguage } from '@ostendorf-cloud/govue'
import type { LocaleCode } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import { messagesFor } from '../locales'

// The place of the waitlist. It is a text only: the form, the consent text and
// the API come with the waitlist issue (#159), which replaces this component.
const { locale } = useLanguage()
const t = computed(() => messagesFor(locale.value as LocaleCode).waitlist)
</script>

<template>
  <GovueCard id="waitlist" as="section" :title="t.heading" data-placeholder="waitlist">
    <p class="text-base text-text">{{ t.text }}</p>
  </GovueCard>
</template>
