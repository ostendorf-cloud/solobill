// SPDX-License-Identifier: Elastic-2.0

import type { AccountConfig } from '#ui/accounts'

/** Where the provider sends the browser back to. The server redirects to this address. */
export const returnPath = '/account/return'

/**
 * How the app reaches the accounts of the server. Over plain HTTP, which works on the own computer
 * only, the cookies have another name, and the sign-in at the stand-in provider needs no page: the
 * provider answers on the origin of the app, but its address always says https.
 */
export function accountConfig(protocol: string): AccountConfig & { csrfCookie: string } {
  if (protocol === 'https:') {
    return { mount: '/', csrfCookie: '__Host-solobill_csrf', providerReturnPath: returnPath }
  }
  return {
    mount: '/',
    csrfCookie: 'solobill_local_csrf',
    providerReturnPath: returnPath,
    authorize: (url) => fetch(url.replace(/^https:/, 'http:'), { credentials: 'same-origin' }),
  }
}
