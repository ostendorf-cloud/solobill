// SPDX-License-Identifier: Elastic-2.0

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
  const { $accounts } = useNuxtApp()
  const labels = useAccountLabels()
  const localePath = useLocalePath()
  const session = useSessionStore()
  const notify = useNotify()
  const start = localePath('/')
  const actions = { apiKeys: false, confirmationMail: false }
  const state = useAccounts(
    mode === 'sign-in' ? { ...$accounts, returnTo: start } : $accounts,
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
  const deletion = computed(() => state.choices.filter(({ action }) => action === 'deletion'))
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
    if (action !== 'deletion') return
    notify.success(t('account.deletion.done'))
    await session.forgetDevice()
  }

  return { labels, state, signIn, signInWithoutName, fallback, security, deletion, codes, choose, submit }
}
