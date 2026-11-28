<script setup lang="ts">
// AvvView is the data processing agreement of the app (issue #165). govue's
// legal pages are the imprint, the privacy statement and the terms, and it
// has no page type for an agreement. The shell is built for "privacy" with
// the agreement's own title, and its language switch goes to the agreement
// instead of to /privacy. Replace this by a govue page type once one exists:
// https://github.com/ostendorf-cloud/govue/issues/293 tracks it.
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import LegalDocument from '../components/LegalDocument.vue'
import { avvDe } from '../legal/avv.de'
import { avvEn } from '../legal/avv.en'
import { homeLocation } from '../router/locale'

const route = useRoute()
const router = useRouter()

const text = computed(() => (route.params.locale === 'de' ? avvDe : avvEn))
const backHref = computed(() => router.resolve(homeLocation(route)).href)

// The shell passes /<code>/privacy. Only the code is read from it.
function navigate(path: string): void {
  const locale = path.split('/')[1]
  void router.push({ name: 'dpa', params: { locale } })
}
</script>

<template>
  <LegalDocument
    :text="text"
    page="privacy"
    :navigate="navigate"
    :back-href="backHref"
    test-id="dpa"
  />
</template>
