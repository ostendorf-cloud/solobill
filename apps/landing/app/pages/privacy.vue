<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  cloudflarePlaceholder,
  hetznerDatabaseBackupDaysPlaceholder,
  hetznerFileLockDaysPlaceholder,
  hetznerHostingPlaceholder,
  hetznerMailPlaceholder,
  operatorPlaceholders,
  selfHostingPlaceholder,
} from '#ui/operator'
import { browserStorage, privacySections } from '../legal/text'

// The blocks of the UI library with the sections of solobill between them. The settings of the
// running image choose the blocks on hosting, Cloudflare and mail.
const { t, locale } = useI18n()
const switchLocalePath = useSwitchLocalePath()
const sections = privacySections(t('app.name'))
const storage = browserStorage(t('app.name'))
const language = computed(() => (locale.value === 'de-DE' ? 'de-DE' : 'en-US'))

useLegalHead('/privacy', () => ({ title: t('privacy.title'), description: t('privacy.description') }))
</script>

<template>
  <CustomLegalPage
    :title="t('privacy.title')"
    :locale="locale"
    :operator="operatorPlaceholders"
    :missing-label="t('legal.missing')"
    :german-to="switchLocalePath('de-DE')"
  >
    <LegalHosting
      :locale="locale"
      :self-hosting="selfHostingPlaceholder"
      :hetzner-hosting="hetznerHostingPlaceholder"
    />
    <LegalCloudflare :locale="locale" :cloudflare="cloudflarePlaceholder" />
    <LegalController :locale="locale" :operator="operatorPlaceholders" />
    <LegalRights :locale="locale" />
    <LegalEncryption :locale="locale" :cloudflare="cloudflarePlaceholder" />
    <div :lang="language" class="flex flex-col gap-8">
      <template v-for="section in sections[language]" :key="section.id">
        <section :id="section.id" class="flex flex-col gap-3">
          <h2 class="text-xl font-semibold">{{ section.title }}</h2>
          <p v-for="paragraph in section.paragraphs" :key="paragraph">{{ paragraph }}</p>
        </section>
        <template v-if="section.id === 'business'">
          <LegalCopies
            :locale="locale"
            :database-backup-days="hetznerDatabaseBackupDaysPlaceholder"
            :file-lock-days="hetznerFileLockDaysPlaceholder"
            :files="t('privacy.files')"
          />
          <PrivacyCopies
            :language="language"
            :database-days="hetznerDatabaseBackupDaysPlaceholder"
            :file-days="hetznerFileLockDaysPlaceholder"
          />
        </template>
      </template>
    </div>
    <LegalLocalStorage :locale="locale">
      <p v-for="paragraph in storage[language]" :key="paragraph">{{ paragraph }}</p>
    </LegalLocalStorage>
    <LegalServerLogs
      :locale="locale"
      :self-hosting="selfHostingPlaceholder"
      :hetzner-hosting="hetznerHostingPlaceholder"
    />
    <LegalContact :locale="locale" :hetzner-mail="hetznerMailPlaceholder" />
  </CustomLegalPage>
</template>
