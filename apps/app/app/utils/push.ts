// SPDX-License-Identifier: Elastic-2.0

// The pure parts of web push: the key, the body of a subscription, the state of the switch and what
// this device stored.

import type { Language, Schemas } from '@solobill/api-client'

/** The VAPID key of the API, base64url, as the bytes the browser wants. */
export function keyToBytes(key: string): Uint8Array<ArrayBuffer> {
  const padded = key
    .replace(/-/g, '+')
    .replace(/_/g, '/')
    .padEnd(Math.ceil(key.length / 4) * 4, '=')
  const binary = atob(padded)
  const bytes = new Uint8Array(new ArrayBuffer(binary.length))
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i)
  return bytes
}

/** Whether a subscription was made with this key. One made with another key delivers nothing. */
export function madeWithKey(applicationServerKey: ArrayBuffer | null | undefined, key: string): boolean {
  if (!applicationServerKey) return false
  const made = new Uint8Array(applicationServerKey)
  const wanted = keyToBytes(key)
  return made.length === wanted.length && made.every((byte, i) => byte === wanted[i])
}

/** The body of `POST /v1/push/subscriptions`, or null when the subscription lacks a part. */
export function subscriptionBody(
  subscription: PushSubscriptionJSON,
  locale: Language,
): Schemas['PushSubscriptionCreate'] | null {
  const { endpoint, keys } = subscription
  if (!endpoint || !keys?.p256dh || !keys.auth) return null
  return { endpoint, keys: { p256dh: keys.p256dh, auth: keys.auth }, locale }
}

export type PushState =
  /** Not read yet. */
  | 'loading'
  /** This browser cannot do web push. */
  | 'unsupported'
  /** An iPhone or iPad gives web push only to an app on the Home Screen, and this one is not. */
  | 'install'
  /** The API has no key, so the server sends no push. */
  | 'unconfigured'
  /** The person said no to notifications in the browser. */
  | 'denied'
  | 'off'
  | 'on'

export interface PushEnvironment {
  hasServiceWorker: boolean
  hasPushManager: boolean
  hasNotification: boolean
  permission: NotificationPermission | 'unavailable'
  /** `navigator.standalone`, which only Safari on an iPhone or iPad has. */
  standalone?: boolean
}

export function canPush(env: PushEnvironment): boolean {
  return env.hasServiceWorker && env.hasPushManager && env.hasNotification
}

/** What the switch shows, from what the browser can do, what the API offers and what is subscribed. */
export function pushState(env: PushEnvironment, key: string | null, subscribed: boolean): PushState {
  if (!canPush(env)) return env.standalone === false ? 'install' : 'unsupported'
  if (!key) return 'unconfigured'
  if (env.permission === 'denied') return 'denied'
  return subscribed ? 'on' : 'off'
}

export const storageKey = 'solobill-push-subscription'

/** The subscription of this device: its id on the server, the person and the language it has. */
export interface StoredSubscription {
  id: string
  user: string
  locale: Language
}

/** What this device stored. Storage may be blocked, then it is gone. */
export function readStored(storage: Pick<Storage, 'getItem'> | undefined): StoredSubscription | null {
  try {
    const value = JSON.parse(storage?.getItem(storageKey) ?? 'null') as Partial<StoredSubscription> | null
    if (typeof value?.id !== 'string' || typeof value.user !== 'string') return null
    return { id: value.id, user: value.user, locale: value.locale === 'de-DE' ? 'de-DE' : 'en-US' }
  } catch {
    return null
  }
}

export function writeStored(
  storage: Pick<Storage, 'setItem' | 'removeItem'> | undefined,
  value: StoredSubscription | null,
) {
  try {
    if (value === null) storage?.removeItem(storageKey)
    else storage?.setItem(storageKey, JSON.stringify(value))
  } catch {
    // Without storage the switch still works, only the server keeps a subscription that ended.
  }
}
