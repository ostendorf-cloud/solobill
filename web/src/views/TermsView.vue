<script setup lang="ts">
// TermsView is the terms of use of the service (issue #164) in govue's legal
// page shell. govue gives the shell, the path and the footer link, never the
// text: that is src/legal/terms.de.ts and terms.en.ts, the draft the owner and
// a lawyer review. A visitor needs no session to read it.
//
// The draft marks every sentence that needs the owner or a lawyer with a
// visible note, "OWNER DECISION:" or "NOT VERIFIED:" (TermsNote). The notes
// leave the text together with the draft notice, once the owner has reviewed
// both languages.
import { GovueLegalPage } from '@ostendorf-cloud/govue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'

import TermsNote from '../components/TermsNote.vue'
import { termsDe } from '../legal/terms.de'
import { termsEn } from '../legal/terms.en'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const text = computed(() => (route.params.locale === 'de' ? termsDe : termsEn))

// A language switch of the shell goes to the same page in the other language
// through the router, so the app does not reload.
function navigate(path: string): void {
  void router.push(path)
}
</script>

<template>
  <!-- The app shell (App.vue) renders the skip link. -->
  <GovueLegalPage page="terms" :skip-link="false" :navigate="navigate">
    <div class="flex flex-col gap-6 text-text" data-testid="terms">
      <div class="flex flex-col gap-1 text-text-muted">
        <p data-testid="terms-draft-notice">{{ t('legal.draftNotice') }}</p>
        <p data-testid="terms-binding-notice">{{ t('legal.bindingNotice') }}</p>
      </div>

      <section v-for="section in text.sections" :key="section.title" class="flex flex-col gap-3">
        <h2 class="text-xl font-semibold">{{ section.title }}</h2>

        <TermsNote v-for="note in section.notes ?? []" :key="note.text" :note="note" />

        <ol v-if="section.items.length > 0" class="flex list-decimal flex-col gap-3 pl-6">
          <li v-for="item in section.items" :key="item.text" class="pl-1">
            <p>{{ item.text }}</p>
            <ul v-if="item.bullets" class="mt-2 list-disc pl-6">
              <li v-for="bullet in item.bullets" :key="bullet">{{ bullet }}</li>
            </ul>
            <div v-if="item.notes" class="mt-2 flex flex-col gap-2">
              <TermsNote v-for="note in item.notes" :key="note.text" :note="note" />
            </div>
          </li>
        </ol>
      </section>

      <p>{{ text.stand.text }}</p>
      <TermsNote v-for="note in text.stand.notes" :key="note.text" :note="note" />
    </div>
  </GovueLegalPage>
</template>
