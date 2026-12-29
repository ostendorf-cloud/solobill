<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { SettingsLabels } from '#ui/settings'
defineProps<{ labels: SettingsLabels }>()
const { t } = useI18n()
const { state, busy, failed, refresh, set } = usePush()
onMounted(refresh)
</script>
<template>
  <CustomSettingsNotifications
    :labels="{
      ...labels,
      browser: t('settings.notifications.label'),
      denied: t('settings.notifications.denied'),
      unsupported: failed
        ? t('settings.notifications.failed')
        : state === 'install'
          ? t('settings.notifications.install')
          : t('settings.notifications.unsupported'),
    }"
    :available="
      !(failed && state === 'loading') && !['unsupported', 'install', 'unconfigured'].includes(state)
    "
    :permission="state === 'denied' ? 'denied' : 'default'"
    :model-value="state === 'on'"
    :pending="busy || (state === 'loading' && !failed)"
    :error="failed ? t('settings.notifications.failed') : undefined"
    :success="state === 'on' ? t('settings.notifications.on') : t('settings.notifications.off')"
    @update:model-value="set"
  />
</template>
