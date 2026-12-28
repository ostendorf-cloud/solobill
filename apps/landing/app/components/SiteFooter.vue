<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const { release } = useAppConfig()
const version = computed(() =>
  release.tag
    ? {
        kind: 'release' as const,
        value: release.tag,
        releaseNotesUrl: release.url,
        label: t('footer.release', { tag: release.tag }),
      }
    : { kind: 'build' as const, value: t('footer.build'), label: t('footer.build') },
)
const links = useSiteLinks()

const linkClass =
  'rounded-sm underline-offset-4 hover:underline focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none'

// Every link is one item of one list, and a link without an address is no item. The imprint and the
// privacy page show when the settings of the running image name them. The file server takes the
// item of an empty address out of the page (data-ss-any). One list keeps the page it sends and the
// page the browser renders alike, which a block of its own with a v-if would not.
const items = computed(() =>
  [
    { href: links.value.docs, label: t('footer.docs'), legal: false },
    { href: links.value.repository, label: t('footer.github'), legal: false },
    { href: links.value.license, label: t('footer.licenseLink'), legal: false },
    { href: links.value.imprint, label: t('footer.imprint'), legal: true },
    { href: links.value.privacy, label: t('footer.privacy'), legal: true },
  ].filter((item): item is { href: string; label: string; legal: boolean } => item.href !== null),
)
</script>

<template>
  <footer class="border-t px-4 py-10 sm:px-6">
    <div class="mx-auto flex max-w-6xl flex-col gap-6 sm:flex-row sm:items-start sm:justify-between">
      <div class="flex flex-col gap-2">
        <span class="flex items-center gap-2 font-semibold">
          <BrandMark />
          {{ t('app.name') }}
        </span>
        <p class="text-sm text-muted-foreground">{{ t('footer.text') }}</p>
      </div>
      <nav :aria-label="t('footer.label')">
        <ul class="flex flex-wrap gap-x-6 gap-y-2 text-sm">
          <li v-for="item in items" :key="item.label" :data-ss-any="item.href">
            <a :class="[linkClass, item.legal && 'text-muted-foreground']" :href="item.href">{{
              item.label
            }}</a>
          </li>
          <li><CustomAppVersion :version="version" /></li>
        </ul>
      </nav>
    </div>
  </footer>
</template>
