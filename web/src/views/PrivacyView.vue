<script setup lang="ts">
// PrivacyView is the privacy notice of the app (issue #165) in govue's legal
// page shell. govue gives the shell, the path and the footer link, never the
// text: that is src/legal/privacy.de.ts and privacy.en.ts, the draft the owner
// and a lawyer review. A visitor needs no session to read it.
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import LegalDocument from '../components/LegalDocument.vue'
import { privacyDe } from '../legal/privacy.de'
import { privacyEn } from '../legal/privacy.en'
import { homeLocation } from '../router/locale'

const route = useRoute()
const router = useRouter()

const text = computed(() => (route.params.locale === 'de' ? privacyDe : privacyEn))
const backHref = computed(() => router.resolve(homeLocation(route)).href)

// A language switch of the shell goes to the same page in the other language
// through the router, so the app does not reload.
function navigate(path: string): void {
  void router.push(path)
}
</script>

<template>
  <LegalDocument
    :text="text"
    page="privacy"
    :navigate="navigate"
    :back-href="backHref"
    test-id="privacy"
  />
</template>
