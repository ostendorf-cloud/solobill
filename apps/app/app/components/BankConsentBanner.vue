<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { TriangleAlert } from '@lucide/vue'
import { useQueryCache } from '@pinia/colada'

// Sits above every page of a business. It names the connections that need a person, and it cannot be
// dismissed; the page of the connections says the same on its cards. While a sync waits or runs it
// asks again every 3 seconds, and reads the transactions again when it is done.
const props = defineProps<{ businessId: string }>()
const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
const { time } = useFormat()
const cache = useQueryCache()

const setup = useBankSetupQuery(props.businessId)
const connections = useBankConnectionsQuery(props.businessId, () => setup.data.value?.enabled === true)
const page = computed(() => localePath(`/businesses/${props.businessId}/bank/connection`))

const now = ref(Date.now())
watch(connections.data, () => (now.value = Date.now()))

const syncing = computed(() => (connections.data.value ?? []).some(isSyncing))
let timer: ReturnType<typeof setTimeout> | undefined
watch(
  [syncing, connections.asyncStatus],
  ([waits, loading]) => {
    clearTimeout(timer)
    if (waits && loading === 'idle') timer = setTimeout(() => void connections.refetch(), 3000)
  },
  { immediate: true },
)
watch(syncing, (waits, before) => {
  if (before && !waits)
    // New transactions may pay an invoice.
    for (const root of ['bank', 'invoices', 'overview']) void cache.invalidateQueries({ key: [root] })
})
onScopeDispose(() => clearTimeout(timer))

const notices = computed(() => {
  if (route.path.replace(/\/$/, '') === page.value) return []
  return (connections.data.value ?? []).flatMap((connection) => {
    const notice = consentNotice(connection, now.value)
    return notice ? [{ connection, notice }] : []
  })
})
</script>

<template>
  <section v-if="notices.length > 0" class="mb-6" :aria-label="t('bankConnection.notice.label')">
    <UiAlert role="note">
      <TriangleAlert aria-hidden="true" />
      <UiAlertDescription>
        <p v-for="{ connection, notice } in notices" :key="connection.id" class="break-words">
          {{
            t(`bankConnection.notice.${notice}`, {
              bank: connection.bank_name,
              time: connection.consent_expires_at ? time(connection.consent_expires_at) : '',
            })
          }}
        </p>
        <NuxtLink :to="page" class="inline-block py-1 underline underline-offset-4">
          {{ t('bankConnection.notice.action') }}
        </NuxtLink>
      </UiAlertDescription>
    </UiAlert>
  </section>
</template>
