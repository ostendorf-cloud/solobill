<!--
 Copyright 2026 Simon Ostendorf
 SPDX-License-Identifier: Elastic-2.0
-->

<script setup lang="ts">
import { GovueBadge, GovueCard, useLanguage } from '@ostendorf-cloud/govue'
import type { LocaleCode } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import { messagesFor } from '../locales'
import { previewUrl } from '../previewAssets'
import { PREVIEW_HEIGHT, PREVIEW_VIEWS, PREVIEW_WIDTH, type PreviewLocale } from '../previews'

// The interface previews: screenshots of the real app with invented data,
// rendered by `task landing:previews`. Each one carries a visible badge and an
// alt text that says preview, because the product is in development
// (UWG paragraph 5). A view whose images were not rendered is left out, so the
// page never shows an empty frame. Both colour modes are in the markup, the
// styles pick one by the pinned mode or else by the system, see styles.css.
const { locale } = useLanguage()
const t = computed(() => messagesFor(locale.value as LocaleCode))
const lang = computed(() => locale.value as PreviewLocale)

const figures = computed(() =>
  PREVIEW_VIEWS.map((view, i) => ({
    id: view.id,
    text: t.value.previews.items[i],
    light: previewUrl(view.id, lang.value, 'light'),
    dark: previewUrl(view.id, lang.value, 'dark'),
  })).filter((f) => f.text !== undefined && f.light !== undefined && f.dark !== undefined),
)
</script>

<template>
  <GovueCard
    v-if="figures.length > 0"
    id="previews"
    as="section"
    :title="t.previews.heading"
    data-testid="previews"
  >
    <p class="mb-4 text-base text-text-muted">{{ t.previews.lead }}</p>
    <ul class="grid gap-6 md:grid-cols-2">
      <li v-for="f in figures" :key="f.id">
        <figure class="flex flex-col gap-2" :data-testid="`preview-${f.id}`">
          <div class="relative overflow-hidden rounded-lg border border-border">
            <img
              :src="f.light"
              :alt="f.text?.alt"
              :width="PREVIEW_WIDTH"
              :height="PREVIEW_HEIGHT"
              loading="lazy"
              decoding="async"
              class="preview-light h-auto w-full"
            />
            <img
              :src="f.dark"
              :alt="f.text?.alt"
              :width="PREVIEW_WIDTH"
              :height="PREVIEW_HEIGHT"
              loading="lazy"
              decoding="async"
              class="preview-dark h-auto w-full"
            />
            <GovueBadge kind="warning" class="absolute left-3 top-3" data-testid="preview-badge">
              {{ t.previews.badge }}
            </GovueBadge>
          </div>
          <figcaption class="text-base text-text">{{ f.text?.title }}</figcaption>
        </figure>
      </li>
    </ul>
  </GovueCard>
</template>
