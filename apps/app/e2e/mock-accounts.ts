// SPDX-License-Identifier: Elastic-2.0

// The accounts part of the mock API: sign-in, the profile, the ways to sign in and the deletion, for
// one person. A password is `correct horse battery`, a code of the authenticator app `123456`.
// `POST /__mock/account` sets fields of the state below from its query, for example `?totp=1`.
import { randomUUID } from 'node:crypto'
import type { IncomingMessage, ServerResponse } from 'node:http'
import type { Schemas } from '../../../packages/api-client/src/index.ts'

type Person = Schemas['Me']

export const sessionCookie = 'mock_session'
export const csrfCookie = 'solobill_local_csrf'
const csrfValue = 'mock-csrf'
const password = 'correct horse battery'
const code = '123456'
const provider = { id: 'oidc', display_name: 'Example ID', kind: 'keycloak' }

interface Attempt {
  kind: 'login' | 'link' | 'credential' | 'deletion'
  operation?: string
  /** The browser came back from the provider. */
  done: boolean
}

const blank = () => ({
  name: null as string | null,
  picture: null as { version: string; data: Buffer } | null,
  slash: false,
  password: false,
  totp: false,
  codes: 0,
  linked: true,
  passkeys: [] as string[],
  deleted: false,
  otherPending: false,
  mail: false,
  unconfirmed: false,
  pending: false,
  solo: false,
  changed: false,
  /** What the provider makes of a sign-in. */
  provider: 'ok' as 'ok' | 'refused' | 'uninvited',
  /** The person is the only owner of a business. */
  soleOwner: false,
  attempts: new Map<string, Attempt>(),
})
let state = blank()

export const resetAccount = () => void (state = blank())

export function setAccount(query: URLSearchParams) {
  if (query.has('otherPending')) state.otherPending = true
  if (query.has('mail')) state.mail = true
  if (query.has('unconfirmed')) state.unconfirmed = true
  if (query.has('changed')) state.changed = true
  if (query.has('solo')) state.solo = true
  if (query.has('slash')) state.slash = true
  if (query.has('password')) state.password = true
  if (query.has('totp')) {
    state.totp = true
    state.codes = 10
  }
  if (query.has('unlinked')) state.linked = false
  if (query.has('soleOwner')) state.soleOwner = true
  if (query.has('passkey')) state.passkeys = ['AQID']
  const answer = query.get('provider')
  if (answer) state.provider = answer as typeof state.provider
}

export function hasSession(request: IncomingMessage): boolean {
  return !state.deleted && (request.headers.cookie ?? '').includes(`${sessionCookie}=1`)
}

/** A write of the browser repeats the token of the cookie. The calls of the tests have no Origin. */
export function lacksToken(request: IncomingMessage): boolean {
  if (request.method === 'GET' || !request.headers.origin) return false
  return request.headers['x-csrf-token'] !== csrfValue
}

const uuid7 = () => randomUUID().replace(/^(.{14})./, '$17')
const challenge = () => 'A'.repeat(43)
const inMinutes = (count: number) => new Date(Date.now() + count * 60_000).toISOString()

function json(
  response: ServerResponse,
  status: number,
  body?: unknown,
  headers: Record<string, unknown> = {},
) {
  response.writeHead(status, {
    'Content-Type': status >= 400 ? 'application/problem+json' : 'application/json',
    'Cache-Control': 'no-store',
    ...(headers as Record<string, string>),
  })
  response.end(body === undefined ? undefined : JSON.stringify(body))
}
const refuse = (response: ServerResponse, status: number, name: string) =>
  json(response, status, { status, code: name, detail: name })

const begin = {
  'Set-Cookie': [
    `${sessionCookie}=1; Path=/; HttpOnly; SameSite=Lax`,
    `${csrfCookie}=${csrfValue}; Path=/; SameSite=Lax`,
  ],
}
const end = { 'Set-Cookie': [`${sessionCookie}=; Path=/; Max-Age=0`, `${csrfCookie}=; Path=/; Max-Age=0`] }

async function body(request: IncomingMessage): Promise<Buffer> {
  const chunks: Buffer[] = []
  for await (const chunk of request) chunks.push(chunk as Buffer)
  return Buffer.concat(chunks)
}

/** Answers a call to the accounts. False leaves it to the rest of the mock. */
export async function accounts(
  request: IncomingMessage,
  response: ServerResponse,
  url: URL,
  me: Person,
): Promise<boolean> {
  const path = url.pathname
  const call = `${request.method} ${path}`
  const identity = { id: me.id, email: me.email }
  const profile = () => ({
    account_id: me.id,
    email: me.email,
    display_name: state.name,
    picture_version: state.picture?.version ?? null,
  })

  // The page of the provider, which agrees at once. It is on the origin of the app.
  if (path === '/local-provider') {
    const attempt = state.attempts.get(url.searchParams.get('attempt') ?? '')
    if (attempt) attempt.done = true
    response.writeHead(303, {
      Location: `/v1/oidc/oidc/callback?state=mock&attempt=${url.searchParams.get('attempt')}`,
    })
    response.end()
    return true
  }
  if (path === '/v1/oidc/oidc/callback') {
    const id = url.searchParams.get('attempt') ?? ''
    if (state.attempts.get(id)?.kind && url.searchParams.get('state')) {
      if (!request.headers['sec-fetch-dest'] || request.headers['sec-fetch-dest'] === 'empty')
        return (settle(response, id, identity), true)
      response.writeHead(303, { Location: state.slash ? '/account/return/' : '/account/return' }).end()
      return true
    }
    return (refuse(response, 410, 'oidc_stale'), true)
  }
  if (path === '/v1/oidc/results') {
    const input = JSON.parse((await body(request)).toString()) as { attempt_id: string }
    return (settle(response, input.attempt_id, identity), true)
  }
  if (call === 'GET /v1/sign-in-methods') {
    return (
      json(response, 200, {
        password: true,
        passkey: true,
        signup: false,
        signup_mode: 'closed',
        password_reset: false,
        email_sign_in: false,
        providers: [provider],
      }),
      true
    )
  }
  const start = (attempt: Omit<Attempt, 'done'>) => {
    const id = uuid7()
    state.attempts.set(id, { ...attempt, done: false })
    json(response, 200, {
      attempt_id: id,
      authorization_url: `https://${request.headers['x-app-host'] ?? request.headers.host}/local-provider?attempt=${id}`,
    })
    return true
  }
  if (call === 'POST /v1/sessions/oidc/start') return start({ kind: 'login' })
  if (call === 'POST /v1/sessions' || call === 'POST /v1/sessions/complete') {
    const input = JSON.parse((await body(request)).toString()) as Record<string, string>
    if (call === 'POST /v1/sessions') {
      if (!state.password || input.password !== password || input.email !== me.email)
        return (refuse(response, 401, 'unauthorized'), true)
      if (state.totp) return (json(response, 202, { challenge: challenge(), expires_at: inMinutes(5) }), true)
    } else if (input.totp_code !== code && !input.recovery_code) {
      return (refuse(response, 401, 'unauthorized'), true)
    }
    return (json(response, 200, identity, begin), true)
  }

  me.deletion_needs_confirmed_email = state.unconfirmed
  if (call === 'POST /v1/email-confirmations/confirm') {
    state.unconfirmed = false
    return (json(response, 204), true)
  }
  if (path.startsWith('/v1/account-deletions/')) {
    const input = JSON.parse((await body(request)).toString()) as { token: string }
    if ((!state.pending && !state.otherPending) || input.token !== challenge())
      return (refuse(response, 400, 'invalid'), true)
    if (path.endsWith('/preview'))
      return (
        json(response, 200, {
          email: state.otherPending ? 'other@example.com' : me.email,
          expires_at: inMinutes(30),
        }),
        true
      )
    if (state.otherPending) state.otherPending = false
    else {
      state.pending = false
      state.deleted = true
    }
    return (json(response, 202, { status: 'accepted' }), true)
  }
  const own = path.startsWith('/v1/accounts/') || path === '/v1/sessions/current'
  if (!own) return false
  if (!hasSession(request)) return (refuse(response, 401, 'unauthorized'), true)
  if (lacksToken(request)) return (refuse(response, 403, 'forbidden'), true)
  if (path === `/v1/accounts/${me.id}/pictures/${state.picture?.version}`) {
    response.writeHead(200, { 'Content-Type': 'image/jpeg' }).end(state.picture!.data)
    return true
  }
  const raw = await body(request)
  if (path === '/v1/accounts/current/profile/picture') {
    state.picture = call.startsWith('DELETE') ? null : { version: uuid7(), data: raw }
    return (json(response, 200, profile()), true)
  }
  const input = (raw.length > 0 ? JSON.parse(raw.toString()) : {}) as Record<string, string>
  const proven = () => {
    if (input.challenge) return !state.totp || input.totp_code === code
    if (input.current_password) return input.current_password === password
    return !state.deleted
  }
  switch (call) {
    case 'GET /v1/sessions/current':
      return (json(response, 200, identity), true)
    case 'DELETE /v1/sessions/current':
      return (json(response, 204, undefined, end), true)
    case 'GET /v1/accounts/current/profile':
      return (json(response, 200, profile()), true)
    case 'PUT /v1/accounts/current/profile':
      state.name = input.display_name ?? null
      return (json(response, 200, profile()), true)
    case 'GET /v1/accounts/current/export':
      response.writeHead(200, { 'Content-Type': 'application/zip' }).end('PK')
      return true
    case 'GET /v1/accounts/current/sign-in-methods':
      return (
        json(response, 200, {
          password_set: state.password,
          totp_enabled: state.totp,
          recovery_codes_remaining: state.codes,
          identities: {
            items: state.linked
              ? [{ provider, subject: 'mock-subject', email: me.email, removable: state.password }]
              : [],
            next_cursor: '',
          },
        }),
        true
      )
    case 'GET /v1/accounts/current/passkeys':
      return (
        json(response, 200, {
          items: state.passkeys.map((id) => ({ id, created_at: '2026-03-01T09:00:00Z' })),
          next_cursor: '',
        }),
        true
      )
    case 'POST /v1/accounts/current/oidc/start':
      return start({ kind: 'link' })
    case 'POST /v1/accounts/current/credential-changes/passkeys/begin':
      return (json(response, 200, { publicKey: { challenge: 'AQID' } }), true)
    case 'POST /v1/accounts/current/credential-changes/passkeys/finish':
      return (json(response, 200, { challenge: challenge(), expires_at: inMinutes(5) }), true)
    case 'POST /v1/accounts/current/credential-changes/oidc/start':
      return start({ kind: 'credential', operation: input.operation })
    case 'POST /v1/accounts/current/deletion/oidc/start':
      return start({ kind: 'deletion' })
  }
  if (!proven()) return (refuse(response, 401, 'unauthorized'), true)
  switch (call) {
    case 'POST /v1/accounts/current/oidc/unlink':
      state.linked = false
      return (json(response, 204), true)
    case 'POST /v1/accounts/current/password':
      state.password = true
      return (json(response, 204, undefined, end), true)
    case 'POST /v1/accounts/current/totp-enrollments':
      return (
        json(response, 200, {
          provisioning_uri: `otpauth://totp/Solobill:${me.email}?secret=JBSWY3DPEHPK3PXP&issuer=Solobill`,
        }),
        true
      )
    case 'POST /v1/accounts/current/totp-enrollments/confirm':
    case 'POST /v1/accounts/current/totp/recovery-codes':
      if (call.endsWith('confirm') && input.totp_code !== code)
        return (refuse(response, 400, 'invalid'), true)
      state.totp = true
      state.codes = 10
      return (json(response, 200, { recovery_codes: ['mock-code-0001', 'mock-code-0002'] }), true)
    case 'POST /v1/accounts/current/totp/disable':
      state.totp = false
      state.codes = 0
      return (json(response, 204), true)
    case 'DELETE /v1/accounts/current/passkeys/AQID':
      state.passkeys = []
      return (json(response, 204), true)
    case 'GET /v1/accounts/current/deletion-impact':
      return (
        json(response, 200, {
          businesses:
            state.soleOwner || state.solo
              ? [
                  {
                    id: me.id,
                    name: state.changed ? 'New Studio' : 'Example Studio',
                    effect: state.soleOwner ? 'blocked' : 'delete',
                  },
                ]
              : [],
        }),
        true
      )
    case 'GET /v1/accounts/current/deletion':
      return (
        json(response, 200, {
          pending: state.pending,
          email_confirmation_required: state.mail && !state.unconfirmed,
        }),
        true
      )
    case 'DELETE /v1/accounts/current/deletion':
      state.pending = false
      return (json(response, 204), true)
    case 'POST /v1/accounts/current/email-confirmation':
      return (json(response, 202), true)
    case 'POST /v1/accounts/current/deletion':
      if (state.changed && input.business_ids)
        return (json(response, 409, { code: 'deletion_refused', reason: 'businesses_changed' }), true)
      if (state.solo && !input.business_ids)
        return (json(response, 409, { code: 'deletion_refused', reason: 'businesses_unconfirmed' }), true)
      if (state.mail) {
        state.pending = true
        return (json(response, 202, { status: 'confirmation_pending' }), true)
      }
      state.deleted = true
      return (json(response, 202, { status: 'accepted' }, end), true)
  }
  return (refuse(response, 404, 'missing'), true)
}

/** What a trip to the provider comes to. Each one can be redeemed once. */
function settle(response: ServerResponse, id: string, identity: { id: string; email: string }) {
  const attempt = state.attempts.get(id)
  state.attempts.delete(id)
  if (!attempt?.done) return refuse(response, 410, 'oidc_stale')
  if (state.provider === 'refused') return refuse(response, 403, 'oidc_refused')
  if (state.provider === 'uninvited') return refuse(response, 403, 'forbidden')
  if (attempt.kind === 'link') return ((state.linked = true), json(response, 204))
  if (attempt.kind === 'login' && !state.totp) {
    state.deleted = false
    return json(response, 200, identity, begin)
  }
  json(response, 202, {
    kind: attempt.kind,
    operation: attempt.operation,
    challenge: challenge(),
    expires_at: inMinutes(5),
  })
}
