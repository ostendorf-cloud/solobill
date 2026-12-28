<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { copiesText } from '../legal/text'

// What only solobill says on the copies at Hetzner, next to the block LegalCopies. The placeholders
// come in as props: a build could fold a condition on a constant, and an empty setting would then no
// longer remove its paragraph in the browser.
const props = defineProps<{
  language: 'de-DE' | 'en-US'
  /** The setting privacy_hetzner_database_backup_days of the deployment. */
  databaseDays: string
  /** The setting privacy_hetzner_file_lock_days of the deployment. */
  fileDays: string
}>()

const { t } = useI18n()
const copies = copiesText(t('app.name'))
const text = computed(() => copies[props.language])
const database = computed(() => (props.databaseDays ? [props.databaseDays] : []))
const files = computed(() => (props.fileDays ? [props.fileDays] : []))
// Both values in one attribute keep the section while one of them is set.
const either = computed(() =>
  props.databaseDays || props.fileDays ? [`${props.databaseDays} ${props.fileDays}`] : [],
)
</script>

<template>
  <section v-for="value in either" id="copies" :key="value" :data-ss-any="value" class="flex flex-col gap-3">
    <h2 class="text-xl font-semibold">{{ text.title }}</h2>
    <p v-for="days in database" :key="days" :data-ss-any="days">{{ text.database }}</p>
    <p v-for="days in files" :key="days" :data-ss-any="days">{{ text.files }}</p>
  </section>
</template>
