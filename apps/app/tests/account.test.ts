// SPDX-License-Identifier: Elastic-2.0

import { computed, ref } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { useAccountLabels } from '../app/composables/useAccountLabels'
import { accountConfig } from '../app/utils/account-config'
import { guardTarget } from '../app/utils/session-guard'
import en from '../i18n/locales/en-US.json'
import de from '../i18n/locales/de-DE.json'

vi.mock('#ui/accounts', () => ({
  accountConfirmationLabels: { 'en-US': { text: 'Confirm' }, 'de-DE': { text: 'Bestätigen' } },
  accountDeletionLabels: { 'en-US': {}, 'de-DE': {} },
}))
afterEach(() => vi.unstubAllGlobals())

it('updates the recovery label with the language of the inline form', () => {
  const locale = ref('en-US')
  vi.stubGlobal('computed', computed)
  vi.stubGlobal('useI18n', () => ({
    locale,
    t: (key: string) => (key === 'signIn.forgot' ? (locale.value === 'en-US' ? en : de).signIn.forgot : key),
  }))
  const labels = useAccountLabels()
  expect(labels.value.resetRequest).toBe('Forgot password?')
  expect(labels.value.confirmation?.text).toBe('Confirm')
  locale.value = 'de-DE'
  expect(labels.value.resetRequest).toBe('Passwort vergessen?')
  expect(labels.value.confirmation?.text).toBe('Bestätigen')
})

it('leaves navigation to the browser on HTTPS and protects both account settings paths', () => {
  const config = accountConfig('https:')
  expect(config.authorize).toBeUndefined()
  expect(config.providerReturnPath).toBe('/account/return')
  for (const path of ['/de-DE/account', '/de-DE/account/']) {
    expect(guardTarget(path, 'de-DE', false)).toBe('/de-DE/sign-in')
    expect(guardTarget(path, 'de-DE', true)).toBeNull()
  }
})
