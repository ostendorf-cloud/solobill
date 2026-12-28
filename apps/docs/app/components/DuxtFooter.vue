<!-- SPDX-License-Identifier: Elastic-2.0 -->
<!-- Adapted from @kirchdev/duxt. See NOTICE for the MIT license. -->
<script setup lang="ts">
// Duxt 0.25 has no slot for an unlinked build label beside its legal links.
const { release } = useAppConfig()
const duxt = useDuxtConfig()
const localeLink = useDuxtLink()
const { t } = useI18n()
const consent = useDuxtConsent()

const poweredBy = computed(() =>
  duxt.poweredBy !== false && duxt.layerVersion
    ? {
        version: duxt.layerVersion,
        to: duxt.layerHomepage ?? duxt.layerRepository,
      }
    : undefined,
)

const sidebarFoot = inject(duxtSidebarFootKey, undefined)

const legal = computed(() => duxtLegalLinks(duxt.legal, duxt.footer?.legal, (key) => t(key)))
</script>

<template>
  <footer class="mx-auto mt-16 w-full max-w-(--duxt-container-width) px-4 lg:px-8">
    <div
      class="flex flex-col items-center gap-2 border-t py-5 text-center text-sm text-muted-foreground sm:flex-row sm:justify-between sm:gap-3 sm:text-start"
    >
      <div
        class="flex flex-col items-center gap-2 sm:flex-1 sm:basis-0 sm:flex-row sm:flex-wrap sm:gap-x-4 sm:gap-y-1"
      >
        <NuxtLink
          :to="localeLink('/')"
          :aria-label="duxt.logo?.alt || duxt.title"
          class="inline-flex items-center gap-2 font-medium text-foreground"
        >
          <DuxtBrand size="sm" />
        </NuxtLink>
        <span v-if="duxt.footer?.copyright">{{ duxt.footer.copyright }}</span>
      </div>

      <p v-if="poweredBy" class="sm:flex-1 sm:basis-0 sm:text-center" :class="{ 'lg:hidden': sidebarFoot }">
        <a
          :href="poweredBy.to"
          target="_blank"
          rel="noopener"
          class="transition-colors hover:text-foreground"
        >
          {{ $t('duxt.footer.poweredBy') }}
          <span class="font-medium text-foreground">duxt</span>&nbsp;<span class="font-mono"
            >v{{ poweredBy.version }}</span
          >
        </a>
      </p>

      <div
        class="flex flex-wrap items-center justify-center gap-x-4 gap-y-1 sm:flex-1 sm:basis-0 sm:justify-end"
      >
        <NuxtLink
          v-for="link in legal"
          :key="link.to"
          :data-ss-any="link.to"
          :to="localeLink(link.to)"
          :target="link.external ? '_blank' : undefined"
          :rel="link.external ? 'noopener' : undefined"
          class="transition-colors hover:text-foreground"
        >
          {{ link.label }}
        </NuxtLink>
        <a
          v-if="release.tag"
          :href="release.url"
          :aria-label="t('solobill.release', { tag: release.tag })"
          class="underline underline-offset-4 focus-visible:outline-2"
          >{{ release.tag }}</a
        >
        <span v-else>{{ t('solobill.build') }}</span>
        <button
          v-if="consent.connected.value"
          type="button"
          class="cursor-pointer transition-colors hover:text-foreground"
          @click="consent.open()"
        >
          {{ $t('duxt.footer.consent') }}
        </button>
      </div>
    </div>
  </footer>
</template>
