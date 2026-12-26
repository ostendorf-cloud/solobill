// SPDX-License-Identifier: Elastic-2.0

import type { Language } from '@solobill/api-client'

/**
 * The switch "Notify me on this device". The browser asks for the permission only after the person
 * turned the switch on.
 */
export function usePush() {
  const { $api } = useNuxtApp()
  const { locale } = useI18n()
  const session = useSessionStore()
  const base = useRuntimeConfig().app.baseURL

  const state = ref<PushState>('loading')
  const busy = ref(false)
  const failed = ref(false)
  let key: string | null = null

  const environment = (): PushEnvironment => ({
    hasServiceWorker: 'serviceWorker' in navigator,
    hasPushManager: 'PushManager' in window,
    hasNotification: 'Notification' in window,
    permission: 'Notification' in window ? Notification.permission : 'unavailable',
    standalone: (navigator as Navigator & { standalone?: boolean }).standalone,
  })

  async function loadKey(): Promise<void> {
    const { data } = await $api.GET('/v1/push/config')
    key = data?.public_key ?? null
  }

  /** The subscription of this device when it is one of this person and of the key of the API. */
  async function own(): Promise<PushSubscription | null> {
    const subscription = await browserSubscription(base)
    if (!subscription || !key || !madeWithKey(subscription.options.applicationServerKey, key)) return null
    return readStored(deviceStorage())?.user === session.me?.id ? subscription : null
  }

  /** Reads what the browser and the API say. */
  async function refresh(): Promise<void> {
    const env = environment()
    if (!canPush(env)) {
      state.value = pushState(env, null, false)
      return
    }
    try {
      await loadKey()
    } catch {
      failed.value = true
      return
    }
    state.value = pushState(environment(), key, (await own()) !== null)
  }

  async function enable(): Promise<void> {
    // The question of the browser comes now, after the click, and not before.
    if ((await Notification.requestPermission()) !== 'granted') return
    // The worker sits at the root of the app, so its scope is the app, whatever the base path is.
    await navigator.serviceWorker.register(`${base}sw.js`)
    const registration = await navigator.serviceWorker.ready
    // A subscription with another key or of another person is ended first.
    await forgetSubscription($api, base)
    if (!key) return
    const subscription = await registration.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: keyToBytes(key),
    })
    try {
      await sendSubscription($api, subscription, session.me!.id, locale.value as Language)
    } catch (error) {
      await subscription.unsubscribe()
      throw error
    }
  }

  async function set(on: boolean): Promise<void> {
    busy.value = true
    failed.value = false
    try {
      if (on) await enable()
      else await forgetSubscription($api, base)
    } catch {
      failed.value = true
    }
    await refresh()
    busy.value = false
  }

  return { state, busy, failed, refresh, set }
}
