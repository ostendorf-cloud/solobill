<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// Notifications: the switch of this device with one line that says what its state means.
const { t } = useI18n()
const { state, busy, failed, refresh, set } = usePush()

const texts: Record<PushState, string | null> = {
  loading: null,
  unsupported: 'settings.notifications.unsupported',
  install: 'settings.notifications.install',
  // The tab is not offered without a key of the server.
  unconfigured: null,
  denied: 'settings.notifications.denied',
  off: 'settings.notifications.off',
  on: 'settings.notifications.on',
}
const line = computed(() => (failed.value ? 'settings.notifications.failed' : texts[state.value]))

onMounted(refresh)
</script>

<template>
  <UiCard class="max-w-2xl">
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('settings.notifications.title') }}</h2>
    </UiCardHeader>
    <UiCardContent class="flex flex-col gap-3">
      <div class="flex min-h-11 items-center gap-3">
        <UiSwitch
          id="notifications"
          :model-value="state === 'on'"
          :disabled="busy || (state !== 'on' && state !== 'off')"
          aria-describedby="notifications-state"
          @update:model-value="set"
        />
        <UiLabel for="notifications" class="font-normal">{{ t('settings.notifications.label') }}</UiLabel>
      </div>
      <p id="notifications-state" role="status" class="text-muted-foreground text-sm">
        {{ line ? t(line) : '' }}
      </p>
    </UiCardContent>
  </UiCard>
</template>
