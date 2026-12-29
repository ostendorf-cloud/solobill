// SPDX-License-Identifier: Elastic-2.0

import type { Schemas } from '@solobill/api-client'
import { useAccounts, type Command, type ProviderReturn } from '#ui/accounts'
import { operations, type Values } from '#ui/accounts/operations'

export type AccountMode = 'sign-in' | 'account' | 'return'

/** A sign-in at the provider or with a passkey, which asks for nothing in the app. */
export const isDirect = (command?: Command) => command?.action === 'provider' || command?.action === 'passkey'

/**
 * The shared account state for one page of Solobill, with the session of the app behind it: a
 * sign-in leads into the app, and a session that ended leads to the sign-in page.
 */
export function useAccountPanel(mode: AccountMode, handoff?: ProviderReturn) {
  const { t } = useI18n()
  const { $accounts, $api } = useNuxtApp()
  const labels = useAccountLabels()
  const localePath = useLocalePath()
  const session = useSessionStore()
  const notify = useNotify()
  const start = localePath('/')
  const actions = { apiKeys: false, confirmationMail: false }
  const businesses = ref<Schemas['DeletionBusiness'][]>([])
  const confirmed = ref<string[]>()
  const needsEmail = ref(false)
  const ready = ref(false)
  const impact = useAction()
  let generation = 0

  async function refreshImpact() {
    if (impact.busy.value) return
    const current = ++generation
    let verified = false
    await impact.run(async () => {
      const [me, result] = await Promise.all([
        $api.GET('/v1/me'),
        $api.GET('/v1/accounts/current/deletion-impact'),
      ])
      if (current !== generation || !me.data || me.data.id !== state.snapshot?.account?.id || !result.data)
        return
      const next = result.data.businesses
      if (JSON.stringify(next) !== JSON.stringify(businesses.value)) confirmed.value = undefined
      businesses.value = next
      verified = needsEmail.value && !me.data.deletion_needs_confirmed_email
      needsEmail.value = me.data.deletion_needs_confirmed_email
      ready.value = !verified
    })
    // The account snapshot still describes deletion before the address was confirmed.
    if (verified) await state.reload()
  }

  async function accountFetch(request: Request) {
    if (request.method !== 'POST' || new URL(request.url).pathname !== '/v1/accounts/current/deletion')
      return fetch(request)
    const ids = confirmed.value
    const body = await request.json()
    const response = await fetch(
      new Request(request, { body: JSON.stringify({ ...body, business_ids: ids }) }),
    )
    if (response.status === 409) {
      const refusal = await response.clone().json()
      if (
        refusal.reason === 'businesses_changed' ||
        refusal.reason === 'last_owner' ||
        refusal.reason === 'email_unconfirmed'
      ) {
        confirmed.value = undefined
        await refreshImpact()
      }
    }
    if (response.status === 202 && (await response.clone().json()).status === 'accepted') {
      session.clear()
      await session.forgetDevice()
      notify.success(labels.value.accepted)
    }
    return response
  }
  const config = { ...$accounts, fetch: accountFetch }
  const state = useAccounts(
    mode === 'sign-in' ? { ...$accounts, returnTo: start } : config,
    () => labels.value,
    () => actions,
    undefined,
    handoff,
  )

  // The provider starts with a POST. Use the same redirect and return handling even
  // when the public list of sign-in methods could not be read.
  const signIn = computed(() => state.choices)
  const fallback = useAction()
  const controller = new AbortController()
  onScopeDispose(() => controller.abort())
  async function signInWithoutName() {
    const api = operations({ ...$accounts, returnTo: start }, controller.signal)
    if (await fallback.run(() => api.run({ action: 'provider', target: 'oidc' }, {}, {}, ''))) {
      session.clear()
      await navigateTo(start)
    }
  }
  const security = computed(() =>
    state.choices.filter(({ action }) => {
      if (action === 'logout' || action === 'deletion') return false
      return action !== 'setup_totp' || !state.snapshot?.methods?.totp_enabled
    }),
  )
  const deleting = computed(() => state.selected?.action === 'deletion')
  const blocked = computed(() => {
    const names = businesses.value.filter((b) => b.effect === 'blocked').map((b) => b.name)
    if (names.length) return names.join(', ') + ' · ' + t('account.deletion.lastOwner')
    if (needsEmail.value) return t('account.deletion.email')
    return undefined
  })
  watch(deleting, () => {
    confirmed.value = undefined
  })
  watch(
    () => state.snapshot?.account?.id,
    (id) => {
      ready.value = false
      confirmed.value = undefined
      if (id && mode !== 'sign-in') void refreshImpact()
    },
  )
  function focus() {
    if (mode !== 'sign-in' && state.snapshot?.account) void refreshImpact()
  }
  onMounted(() => window.addEventListener('focus', focus))
  onScopeDispose(() => window.removeEventListener('focus', focus))

  async function sendMail() {
    await $api.POST('/v1/accounts/current/email-confirmation', {
      params: { header: { Origin: location.origin } },
    })
    notify.success(labels.value.success)
  }
  const codes = computed(() => state.result.codes?.join('\n'))

  watch(
    () => state.snapshot,
    async (snapshot) => {
      // The way back finishes by itself, and the page it goes to asks for the session.
      if (!snapshot || mode === 'return') return
      if (snapshot.account && mode === 'sign-in') {
        session.clear()
        await navigateTo(start)
      } else if (snapshot.account) {
        session.setIdentity(snapshot.account)
      } else if (mode === 'account') {
        session.clear()
        await navigateTo(localePath('/sign-in'))
      }
    },
  )

  /** Starts an action. A sign-in without a form begins at once, everything else opens the dialog. */
  function choose(command: Command) {
    if (isDirect(state.selected)) state.dismiss()
    state.choose(command)
    if (isDirect(command)) void state.submit({})
  }

  /** Sends the open form and says what became of the account when that ended the session. */
  async function submit(values: Values, method: string) {
    const action = state.selected?.action
    await state.submit(values, method)
    if (!state.snapshot || state.snapshot.account) return
    if (action === 'change_password') notify.success(t('account.passwordChanged'))
  }

  return {
    labels,
    state,
    signIn,
    signInWithoutName,
    fallback,
    security,
    deleting,
    codes,
    choose,
    submit,
    blocked,
    businesses,
    confirmed,
    needsEmail,
    ready,
    impact,
    refreshImpact,
    sendMail,
  }
}
