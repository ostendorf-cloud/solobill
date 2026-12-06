<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
import {
  GovueButton,
  GovuePage,
  GovueSkipLink,
  localizedPath,
  useLanguage,
} from '@ostendorf-cloud/govue'
import type { LocaleCode } from '@ostendorf-cloud/govue'
import { computed, onMounted, ref } from 'vue'

import { messagesFor } from '../locales'
import { createWaitlistClient, postToken, WAITLIST_PATHS } from '../waitlist'
import SiteFooter from './SiteFooter.vue'
import SiteHeader from './SiteHeader.vue'

// The result pages of the waitlist, reached from the mails and from the form.
// "check-inbox" and "expired" are texts. "confirm" and "unsubscribe" are the
// pages the mails link to: they read the token from the query and post it to
// the API, never a GET, so a mail scanner that opens the link changes
// nothing. Every outcome is a state of the same page.
const props = defineProps<{
  kind: 'check-inbox' | 'confirm' | 'unsubscribe' | 'expired'
}>()

type State = 'check-inbox' | 'working' | 'confirmed' | 'unsubscribed' | 'expired' | 'failed'

const { locale } = useLanguage()
const t = computed(() => messagesFor(locale.value as LocaleCode).waitlist.pages)
const home = computed(() => `${localizedPath('/', locale.value as LocaleCode)}#waitlist`)

const path = computed(() =>
  props.kind === 'check-inbox' ? WAITLIST_PATHS.checkInbox : `/waitlist/${props.kind}`,
)

const initial: Record<typeof props.kind, State> = {
  'check-inbox': 'check-inbox',
  confirm: 'working',
  unsubscribe: 'working',
  expired: 'expired',
}
const state = ref<State>(initial[props.kind])

async function run(): Promise<void> {
  if (props.kind !== 'confirm' && props.kind !== 'unsubscribe') {
    return
  }
  state.value = 'working'
  const token = new URLSearchParams(window.location.search).get('token')
  const outcome = await postToken(createWaitlistClient(), props.kind, token)
  if (outcome === 'done') {
    state.value = props.kind === 'confirm' ? 'confirmed' : 'unsubscribed'
  } else {
    state.value = outcome === 'invalid' ? 'expired' : 'failed'
  }
}

onMounted(run)

const text = computed(() => {
  switch (state.value) {
    case 'check-inbox':
      return t.value.checkInbox
    case 'working':
      return t.value.working
    case 'confirmed':
      return t.value.confirmed
    case 'unsubscribed':
      return t.value.unsubscribed
    case 'expired':
      return t.value.expired
    default:
      return t.value.failed
  }
})
const hint = computed(() => {
  if (state.value === 'check-inbox') return t.value.checkInbox.hint
  if (state.value === 'expired') return t.value.expired.hint
  return ''
})
</script>

<template>
  <GovueSkipLink />
  <SiteHeader :path="path" keep-query />
  <GovuePage :title="text.title" :lead="text.lead">
    <p v-if="hint" class="text-base text-text" data-testid="waitlist-hint">{{ hint }}</p>
    <noscript v-if="kind === 'confirm' || kind === 'unsubscribe'">
      <p class="text-base text-text">{{ t.noscript }}</p>
    </noscript>
    <div v-if="state === 'failed'">
      <GovueButton variant="secondary" @click="run">{{ t.failed.retry }}</GovueButton>
    </div>
    <p v-if="state !== 'working'" class="text-base text-text">
      <a :href="home" class="text-accent-text underline">{{ t.back }}</a>
    </p>
  </GovuePage>
  <SiteFooter />
</template>
