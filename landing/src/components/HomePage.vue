<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
import {
  GovueBadge,
  GovueCard,
  GovuePage,
  GovueSkipLink,
  useLanguage,
} from '@ostendorf-cloud/govue'
import type { LocaleCode } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import { messagesFor } from '../locales'
import { siteConfig } from '../siteConfig'
import PreviewSection from './PreviewSection.vue'
import SiteFooter from './SiteFooter.vue'
import SiteHeader from './SiteHeader.vue'
import WaitlistSection from './WaitlistSection.vue'

// The start page: a product in development. Every capability is phrased as
// planned, see locales/wording.ts. The texts are the locale files, one per
// language. The hero's two buttons lead into the app, to the URLs of the
// runtime configuration, see siteConfig.ts.
const { locale } = useLanguage()
const t = computed(() => messagesFor(locale.value as LocaleCode))

// The same classes as GovueButton's primary and secondary variant, on a link:
// the buttons navigate, they submit nothing.
const buttonBase =
  'inline-flex min-h-11 items-center justify-center rounded-md px-4 text-base font-medium transition-colors'
const primary = `${buttonBase} bg-accent-strong text-accent-on hover:bg-accent-strong-hover`
const secondary = `${buttonBase} border border-border-strong bg-surface text-text hover:bg-surface-hover`
</script>

<template>
  <GovueSkipLink />
  <SiteHeader path="/" />
  <GovuePage :title="t.hero.title" :lead="t.hero.lead">
    <div>
      <GovueBadge kind="info" data-testid="status-badge">{{ t.hero.status }}</GovueBadge>
    </div>
    <div class="flex flex-wrap gap-3" data-testid="hero-actions">
      <a :href="siteConfig.loginUrl" :class="primary">{{ t.hero.login }}</a>
      <!-- Until the configuration is loaded, which is the prerendered markup,
           the register button keeps its place but is neither seen nor
           reachable. A load that fails removes it, so a site with
           registration off never shows it. -->
      <a
        v-if="siteConfig.registrationEnabled"
        :href="siteConfig.registerUrl"
        :class="[secondary, siteConfig.loaded ? '' : 'invisible']"
        :aria-hidden="siteConfig.loaded ? undefined : 'true'"
        :tabindex="siteConfig.loaded ? undefined : -1"
        >{{ t.hero.register }}</a
      >
    </div>

    <GovueCard id="problem" as="section" :title="t.problem.heading">
      <ul class="flex list-disc flex-col gap-3 pl-5 text-base text-text">
        <li v-for="item in t.problem.items" :key="item">{{ item }}</li>
      </ul>
    </GovueCard>

    <GovueCard id="capabilities" as="section" :title="t.capabilities.heading">
      <p class="mb-4 text-base text-text-muted">{{ t.capabilities.lead }}</p>
      <ul class="flex flex-col gap-5">
        <li v-for="item in t.capabilities.items" :key="item.title" class="flex flex-col gap-1">
          <div class="flex flex-wrap items-center gap-2">
            <h3 class="text-base font-semibold text-text">{{ item.title }}</h3>
            <GovueBadge kind="warning">{{ t.capabilities.badge }}</GovueBadge>
          </div>
          <p class="text-base text-text">{{ item.text }}</p>
        </li>
      </ul>
    </GovueCard>

    <PreviewSection />

    <GovueCard id="status" as="section" :title="t.status.heading">
      <div class="flex flex-col gap-3 text-base text-text">
        <p>{{ t.status.text }}</p>
        <p>{{ t.status.caution }}</p>
      </div>
    </GovueCard>

    <GovueCard id="pricing" as="section" :title="t.pricing.heading">
      <p class="text-base text-text">{{ t.pricing.text }}</p>
    </GovueCard>

    <WaitlistSection />
  </GovuePage>
  <SiteFooter />
</template>
