// SPDX-License-Identifier: Elastic-2.0

import { useQueryCache } from '@pinia/colada'
import { defineStore } from 'pinia'
import { ref } from 'vue'
import type { ProfileAccount } from '#ui/accounts'
import { ApiError, type Me } from '@solobill/api-client'
import { forgetSubscription } from '~/utils/push-device'

/** The name and the picture that the person gave. Only this person sees them. */
export type Identity = Pick<ProfileAccount, 'displayName' | 'pictureUrl'>

// The session of the person, filled from GET /v1/me and the profile.
export const useSessionStore = defineStore('session', () => {
  const me = ref<Me | null>(null)
  const identity = ref<Identity>({})
  const loaded = ref(false)
  let pending: Promise<Me | null> | null = null

  /** The name and the picture are decoration, so the app works without them. */
  async function readIdentity() {
    const { $api } = useNuxtApp()
    try {
      const { data } = await $api.GET('/v1/accounts/current/profile')
      if (!data || data.account_id !== me.value?.id) return
      identity.value = {
        displayName: data.display_name ?? undefined,
        pictureUrl: data.picture_version
          ? `/v1/accounts/${data.account_id}/pictures/${data.picture_version}`
          : undefined,
      }
    } catch {
      identity.value = {}
    }
  }

  async function read(): Promise<Me | null> {
    const { $api } = useNuxtApp()
    try {
      const { data } = await $api.GET('/v1/me')
      me.value = data ?? null
    } catch (error) {
      if (!(error instanceof ApiError && error.status === 401)) throw error
      me.value = null
    }
    loaded.value = true
    if (me.value) void readIdentity()
    return me.value
  }

  /** Returns the person. Asks the API once, then answers from memory. */
  function load(): Promise<Me | null> {
    if (loaded.value) return Promise.resolve(me.value)
    pending ??= read().finally(() => {
      pending = null
    })
    return pending
  }

  /** Takes over the name and the picture after a change on the account page. */
  function setIdentity(value: Identity) {
    identity.value = { displayName: value.displayName, pictureUrl: value.pictureUrl }
  }

  /** Forgets the session and the data that was read with it. The next page asks the API again. */
  function clear() {
    me.value = null
    identity.value = {}
    loaded.value = false
    const cache = useQueryCache()
    for (const entry of cache.getEntries()) cache.remove(entry)
  }

  /** Ends the notifications of this device. A failure does not stop what follows. */
  async function forgetDevice() {
    const { $api } = useNuxtApp()
    await forgetSubscription($api, useRuntimeConfig().app.baseURL).catch(() => {})
  }

  /**
   * Ends the session on the server, then forgets it. Throws when the server does not answer. The
   * notifications of this device end first, and a failure there does not stop the sign-out.
   */
  async function signOut() {
    const { $api } = useNuxtApp()
    await forgetDevice()
    await $api.DELETE('/v1/sessions/current', { params: { header: { Origin: location.origin } } })
    clear()
  }

  return { me, identity, load, setIdentity, clear, forgetDevice, signOut }
})
