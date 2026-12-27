<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  cloudflarePlaceholder,
  hetznerHostingPlaceholder,
  hetznerMailPlaceholder,
  operatorPlaceholders,
  selfHostingPlaceholder,
} from '#ui/operator'
import {
  browserStorage,
  databaseBackupDaysPlaceholder,
  fileLockDaysPlaceholder,
  privacySections,
} from '../legal/text'

// The blocks of the UI library with the sections of solobill between them. The settings of the
// running image choose the blocks on hosting, Cloudflare and mail.
const { t, locale } = useI18n()
const switchLocalePath = useSwitchLocalePath()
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
      <template v-for="section in privacySections[language]" :key="section.id">
        <section :id="section.id" class="flex flex-col gap-3">
          <h2 class="text-xl font-semibold">{{ section.title }}</h2>
          <p v-for="paragraph in section.paragraphs" :key="paragraph">{{ paragraph }}</p>
        </section>
        <PrivacyCopies
          v-if="section.id === 'business'"
          :language="language"
          :database-days="databaseBackupDaysPlaceholder"
          :file-days="fileLockDaysPlaceholder"
        />
      </template>
    </div>
    <LegalLocalStorage :locale="locale">
      <p v-for="paragraph in browserStorage[language]" :key="paragraph">{{ paragraph }}</p>
    </LegalLocalStorage>
    <LegalServerLogs
      :locale="locale"
      :self-hosting="selfHostingPlaceholder"
      :hetzner-hosting="hetznerHostingPlaceholder"
    />
    <LegalContact :locale="locale" :hetzner-mail="hetznerMailPlaceholder" />
  </CustomLegalPage>
</template>
