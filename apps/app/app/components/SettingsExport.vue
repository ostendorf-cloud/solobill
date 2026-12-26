<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Download } from '@lucide/vue'
import type { Business } from '@solobill/api-client'

// Every role may export. The browser downloads by a plain link: the file is too large for memory.
const props = defineProps<{ business: Business }>()
const { t } = useI18n()
const { $settings } = useNuxtApp()
const href = computed(() => `${$settings.api_url}/v1/businesses/${props.business.id}/export`)
</script>

<template>
  <section class="flex max-w-2xl flex-col gap-3" aria-labelledby="export">
    <h2 id="export" class="font-semibold">{{ t('export.title') }}</h2>
    <p class="text-sm">{{ t('export.text') }}</p>
    <p class="text-sm text-muted-foreground">{{ t('export.formulas') }}</p>
    <UiButton as-child class="self-start max-md:h-11">
      <a :href="href" download>
        <Download aria-hidden="true" />
        {{ t('export.download') }}
      </a>
    </UiButton>
  </section>
</template>
