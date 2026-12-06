<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
import { GovueCard, GovueWaitlistForm, localizedPath, useLanguage } from '@ostendorf-cloud/govue'
import type { LocaleCode } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import { messagesFor } from '../locales'
import { createWaitlistClient, goTo, WAITLIST_PATHS } from '../waitlist'

// The waitlist: govue's form with the site's consent text, then the privacy
// facts next to it. The form talks to the waitlist API of cmd/site-api, sends
// no cookie and solves its proof of work in the browser, so a visitor without
// JavaScript gets the form's own notice. After the API accepted the request
// the visitor lands on the "check your inbox" page.
const { locale } = useLanguage()
const t = computed(() => messagesFor(locale.value as LocaleCode).waitlist)
const privacyHref = computed(() => localizedPath('/privacy', locale.value as LocaleCode))
const client = createWaitlistClient()

function onRequested(): void {
  goTo(WAITLIST_PATHS.checkInbox, locale.value as LocaleCode)
}
</script>

<template>
  <GovueCard id="waitlist" as="section" :title="t.heading">
    <div class="flex flex-col gap-4">
      <p class="text-base text-text">{{ t.text }}</p>
      <GovueWaitlistForm
        :client="client"
        :consent-label="t.consent.label"
        :heading-level="3"
        @requested="onRequested"
      >
        <template #title>{{ t.formTitle }}</template>
        <template #consent>
          {{ t.consent.label }}
          <a :href="privacyHref" class="text-accent-text underline">{{ t.consent.privacyLink }}</a>
        </template>
      </GovueWaitlistForm>
    </div>
  </GovueCard>

  <GovueCard id="waitlist-privacy" as="section" :title="t.privacy.heading">
    <dl class="flex flex-col gap-4 text-base text-text">
      <div v-for="item in t.privacy.items" :key="item.title" class="flex flex-col gap-1">
        <dt class="font-semibold">{{ item.title }}</dt>
        <dd>{{ item.text }}</dd>
      </div>
    </dl>
  </GovueCard>
</template>
