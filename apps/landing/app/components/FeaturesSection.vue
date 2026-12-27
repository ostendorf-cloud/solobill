<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  ArchiveRestore,
  Banknote,
  Building2,
  Calculator,
  CalendarCheck,
  ClipboardList,
  FileCode,
  FileInput,
  Globe,
  Landmark,
  Languages,
  Layers,
  ListOrdered,
  Lock,
  PencilLine,
  Percent,
} from '@lucide/vue'

// What the product does. The keys are written out, so the check for unused keys sees them.
const { t } = useI18n()
const features = [
  { icon: ListOrdered, title: 'features.numbers.title', text: 'features.numbers.text' },
  { icon: Lock, title: 'features.frozen.title', text: 'features.frozen.text' },
  { icon: ClipboardList, title: 'features.quotes.title', text: 'features.quotes.text' },
  { icon: PencilLine, title: 'features.corrections.title', text: 'features.corrections.text' },
  { icon: Banknote, title: 'features.payments.title', text: 'features.payments.text' },
  { icon: Landmark, title: 'features.bank.title', text: 'features.bank.text' },
  { icon: Percent, title: 'features.vat.title', text: 'features.vat.text' },
  { icon: CalendarCheck, title: 'features.taxYears.title', text: 'features.taxYears.text' },
  { icon: ArchiveRestore, title: 'features.import.title', text: 'features.import.text' },
  { icon: FileCode, title: 'features.eInvoices.title', text: 'features.eInvoices.text' },
  { icon: FileInput, title: 'features.received.title', text: 'features.received.text' },
  { icon: Globe, title: 'features.taxCases.title', text: 'features.taxCases.text' },
  { icon: Languages, title: 'features.languages.title', text: 'features.languages.text' },
  { icon: Building2, title: 'features.businesses.title', text: 'features.businesses.text' },
  { icon: Calculator, title: 'features.cents.title', text: 'features.cents.text' },
]
</script>

<template>
  <section aria-labelledby="features" class="section-edge px-4 py-20 sm:px-6 sm:py-28">
    <SectionHeading
      id="features"
      :eyebrow="t('features.eyebrow')"
      :icon="Layers"
      :title="t('features.title')"
      :intro="t('features.intro')"
    />
    <ul class="mx-auto mt-14 grid max-w-6xl gap-6 sm:grid-cols-2 lg:grid-cols-3">
      <li v-for="feature in features" :key="feature.title">
        <UiCard class="h-full gap-4 shadow-none">
          <UiCardHeader class="gap-4">
            <span class="flex size-10 items-center justify-center rounded-md bg-muted text-primary">
              <component :is="feature.icon" class="size-5" aria-hidden="true" />
            </span>
            <h3 class="text-lg leading-snug font-semibold">{{ t(feature.title) }}</h3>
          </UiCardHeader>
          <UiCardContent class="text-muted-foreground">{{ t(feature.text) }}</UiCardContent>
        </UiCard>
      </li>
    </ul>
  </section>
</template>
