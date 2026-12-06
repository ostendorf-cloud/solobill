/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { ApiError, createClient, localizedPath, type ApiClient } from '@ostendorf-cloud/govue'
import type { LocaleCode } from '@ostendorf-cloud/govue'

/**
 * The client of the waitlist API of cmd/site-api (internal/siteapi). The API
 * lives under /api on the site's own host (ADR 0003), so the form and the
 * API share one origin. The client sends no cookie and no CSRF token: the
 * waitlist is cookie free.
 */
export function createWaitlistClient(): ApiClient {
  return createClient({ baseUrl: '/api/v1', credentials: 'omit' })
}

/** The routes of the result pages, language free. The mails link to the confirm and the unsubscribe page. */
export const WAITLIST_PATHS = {
  checkInbox: '/waitlist/check-inbox',
  confirm: '/waitlist/confirm',
  unsubscribe: '/waitlist/unsubscribe',
  expired: '/waitlist/expired',
} as const

/** The API routes behind the two token pages, relative to the client's base URL. */
const TOKEN_ROUTES = {
  confirm: '/waitlist/confirm',
  unsubscribe: '/waitlist/unsubscribe',
} as const

/** The code optin answers a token with that is unknown, used, expired or forged. */
export const TOKEN_INVALID = 'token_invalid'

/** How a token request ended. A failure is anything but a refused token. */
export type TokenOutcome = 'done' | 'invalid' | 'failed'

/**
 * Posts the token of a mail link to the API. The page of the link does this,
 * never a GET, so a mail scanner that follows the link changes nothing. A
 * missing token is an invalid link and sends nothing.
 */
export async function postToken(
  client: ApiClient,
  action: keyof typeof TOKEN_ROUTES,
  token: string | null,
): Promise<TokenOutcome> {
  if (token === null || token === '') {
    return 'invalid'
  }
  try {
    await client.post(TOKEN_ROUTES[action], { token }, { skipUnauthenticatedHook: true })
  } catch (caught) {
    if (caught instanceof ApiError && caught.code === TOKEN_INVALID) {
      return 'invalid'
    }
    return 'failed'
  }
  return 'done'
}

/** Sends the browser to a result page of the language. A function of its own so a test can replace it. */
export function goTo(path: string, locale: LocaleCode): void {
  window.location.assign(localizedPath(path, locale))
}
