<script setup lang="ts">
// LegalDocument renders one LegalText (src/legal) inside govue's legal page
// shell: the draft and binding notices, the sections, the visible notes and
// the date line, then the footer. The text is the site's own, written in
// src/legal/*.ts.
import { GovueLegalPage, useLanguage } from '@ostendorf-cloud/govue'
import type { LegalPage, LocaleCode } from '@ostendorf-cloud/govue'
import { computed } from 'vue'

import type { LegalSection, LegalText } from '../legal/document'
import { texts } from '../texts'
import LegalNote from './LegalNote.vue'
import SiteFooter from './SiteFooter.vue'

const props = defineProps<{
  text: LegalText
  /** The govue page the shell is built for. govue knows imprint, privacy and
   *  terms only, so the agreement borrows privacy and overrides the title. */
  page: LegalPage
  /** Goes to the page of another language. Defaults to govue's full page load. */
  navigate?: (path: string) => void
  testId: string
}>()

const { locale } = useLanguage()
const t = computed(() => texts[locale.value as LocaleCode].legalDocument)

// The intro has no heading, the sections have one.
const groups = computed<Array<{ title: string | undefined; blocks: LegalSection['blocks'] }>>(
  () => [
    { title: undefined, blocks: props.text.intro },
    ...props.text.sections.map((s) => ({ title: s.title, blocks: s.blocks })),
  ],
)
</script>

<template>
  <GovueLegalPage :page="page" :title="text.title" :navigate="navigate">
    <div class="flex flex-col gap-6 text-text" :data-testid="testId">
      <div class="flex flex-col gap-1 text-text-muted">
        <p data-testid="legal-draft-notice">{{ t.draftNotice }}</p>
        <p data-testid="legal-binding-notice">{{ t.bindingNotice }}</p>
      </div>

      <section v-for="(group, g) in groups" :key="g" class="flex flex-col gap-3">
        <h2 v-if="group.title" class="text-xl font-semibold">{{ group.title }}</h2>

        <template v-for="(block, b) in group.blocks" :key="b">
          <template v-if="block.type === 'p'">
            <p>{{ block.text }}</p>
            <LegalNote v-for="note in block.notes ?? []" :key="note.text" :note="note" />
          </template>

          <p v-else-if="block.type === 'lines'">
            <template v-for="(line, l) in block.lines" :key="l">
              {{ line }}<br v-if="l < block.lines.length - 1" />
            </template>
          </p>

          <h3 v-else-if="block.type === 'h3'" class="text-lg font-semibold">{{ block.text }}</h3>

          <LegalNote v-else-if="block.type === 'note'" :note="block.note" />

          <component
            :is="block.type"
            v-else-if="block.type === 'ul' || block.type === 'ol'"
            class="flex flex-col gap-3 pl-6"
            :class="block.type === 'ol' ? 'list-decimal' : 'list-disc'"
          >
            <li v-for="(item, i) in block.items" :key="i" class="pl-1">
              <p>{{ item.text }}</p>
              <div v-if="item.notes" class="mt-2 flex flex-col gap-2">
                <LegalNote v-for="note in item.notes" :key="note.text" :note="note" />
              </div>
            </li>
          </component>

          <template v-else-if="block.type === 'table'">
            <div class="overflow-x-auto">
              <table class="w-full border-collapse text-left text-sm" :aria-label="group.title">
                <thead>
                  <tr>
                    <th
                      v-for="cell in block.head"
                      :key="cell"
                      scope="col"
                      class="border border-border bg-surface px-3 py-2 font-semibold"
                    >
                      {{ cell }}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="(row, r) in block.rows" :key="r">
                    <td
                      v-for="(cell, c) in row"
                      :key="c"
                      class="border border-border px-3 py-2 align-top"
                    >
                      {{ cell }}
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <LegalNote v-for="note in block.notes ?? []" :key="note.text" :note="note" />
          </template>
        </template>
      </section>

      <p>{{ text.stand.text }}</p>
      <LegalNote v-for="note in text.stand.notes" :key="note.text" :note="note" />
    </div>
  </GovueLegalPage>
  <SiteFooter />
</template>
