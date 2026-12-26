// SPDX-License-Identifier: Elastic-2.0

// The subscription of this device, apart from any component. It belongs to the person who made it:
// when somebody else is signed in, or the person signs out, it must not stay.

import { ApiError, type ApiClient, type Language } from '@solobill/api-client'
import { readStored, subscriptionBody, writeStored } from './push'

/** The storage of the browser, or undefined when it is blocked. */
export function deviceStorage(): Storage | undefined {
  try {
    return globalThis.localStorage
  } catch {
    return undefined
  }
}

/** The subscription of the browser, or null. */
export async function browserSubscription(base: string): Promise<PushSubscription | null> {
  try {
    const registration = await navigator.serviceWorker.getRegistration(base)
    return (await registration?.pushManager.getSubscription()) ?? null
  } catch {
    return null
  }
}

/**
 * Removes the subscription of this device on the server and in the browser. The stored id stays until
 * the server deleted it or does not know it, so a later call can try again. The browser subscription
 * ends in any case, and the push service then refuses to deliver to it.
 */
export async function forgetSubscription(api: ApiClient, base: string): Promise<void> {
  const storage = deviceStorage()
  const stored = readStored(storage)
  if (stored) {
    try {
      await api.DELETE('/v1/push/subscriptions/{subscription_id}', {
        params: { path: { subscription_id: stored.id } },
      })
      writeStored(storage, null)
    } catch (error) {
      // 404: the server does not have it, or it belongs to somebody else.
      if (error instanceof ApiError && error.status === 404) writeStored(storage, null)
    }
  }
  try {
    await (await browserSubscription(base))?.unsubscribe()
  } catch {
    // The browser keeps it until the next try.
  }
}

/** Sends the subscription to the server and remembers it. The same address is the same device. */
export async function sendSubscription(
  api: ApiClient,
  subscription: PushSubscription,
  user: string,
  locale: Language,
): Promise<void> {
  const body = subscriptionBody(subscription.toJSON(), locale)
  if (!body) throw new Error('The subscription is incomplete')
  const { data } = await api.POST('/v1/push/subscriptions', { body })
  if (data) writeStored(deviceStorage(), { id: data.id, user, locale })
}

/**
 * Checks the device for the person who is signed in. A subscription of somebody else is removed, and
 * one of this person gets the language of the app.
 */
export async function reconcileSubscription(
  api: ApiClient,
  base: string,
  user: string,
  locale: Language,
): Promise<void> {
  const stored = readStored(deviceStorage())
  const subscription = await browserSubscription(base)
  if (!stored && !subscription) return
  if (!stored || !subscription || stored.user !== user) {
    await forgetSubscription(api, base)
    return
  }
  if (stored.locale === locale) return
  try {
    await sendSubscription(api, subscription, user, locale)
  } catch {
    // The message comes in the old language until the next try.
  }
}
