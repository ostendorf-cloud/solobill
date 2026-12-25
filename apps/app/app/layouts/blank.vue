<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A page without a sidebar: sign-in and the choice of a business.
useFocusMainHeading()
const { t } = useI18n()
</script>

<template>
  <div class="min-h-dvh">
    <SkipLink />
    <HeaderControls />
    <main id="main" tabindex="-1" class="mx-auto w-full max-w-2xl p-4 pt-20 outline-none md:pt-28">
      <p class="mb-8 flex items-center gap-2 font-semibold">
        <BrandMark />
        {{ t('app.name') }}
      </p>
      <slot />
    </main>
    <!-- At the top, so that a message never covers the buttons below a form. -->
    <UiToaster position="top-center" />
  </div>
</template>
