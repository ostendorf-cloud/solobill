# Self registration

A visitor creates an account on `app.solobill.de/register`, and an operator can switch it off.
Issue #175. The app itself is described in [solobill.md](solobill.md), the site in [site.md](site.md).

## Problem

- solobill has no self registration. An account comes from an invite, a local account or OIDC.
- The app is meant to be open to everyone, each user with an own login and an own tenant.
- A public signup creates tenants and sends mail to addresses the app does not control.
- Without limits, the form floods third parties with mail and probes which addresses exist.

## Goals

- A visitor registers with an email address and a tenant name, and proves the address by a mail link.
- The link opens a page where the visitor sets a password and enrols TOTP, like the invite path.
- Confirming creates the tenant and its owner account in one transaction.
- No tenant and no account exists before the address is proven.
- `REGISTRATION_ENABLED` is off by default. Off means no route answers and the web shows no link.
- The request answers the same for a new and a known address.
- One address gets a bounded number of mails, so the form cannot flood a third party.
- The acceptance of the terms is recorded with version and time.
- The login, invite and OIDC flows keep working unchanged.

## Non goals

- The legal texts. Issues #164 and #165 write them. The default of the switch stays off meanwhile.
- Passkeys at registration. They come later in the account settings, issue #174.
- Social login linking, deleting an account, billing and plans.
- The landing page buttons and their URL setting. The landing issues cover them.
- A tenant onboarding wizard. The seller profile stays the first step after the first login.

## Decisions of the owner

- 2026-11-25: the email address is verified by a mail link before the account is usable.
- 2026-11-25: an unverified account is deleted after a period that this concept names.
- 2026-11-25: every user gets an own tenant at once and is its owner.
- 2026-11-25: the factors at registration are password plus TOTP, like the invite path.
- 2026-11-25: `REGISTRATION_ENABLED` is off by default, not only until the terms exist.
- 2026-11-25: build order is after issues #149 and #174, all three touch the router and `App.vue`.

## Approach

### Flow

1. `GET /api/v1/register/challenge` returns a govue `pow` challenge.
2. `POST /api/v1/register` takes email, tenant name, terms version and the solved challenge.
3. The answer is `200 {"ok":true}` for every address. The mail goes out after the answer.
4. The mail links to `/register/confirm?token=...`, a page of the web app. A `GET` changes nothing.
5. The page calls `POST /api/v1/register/totp-secret` and shows the secret once.
6. `POST /api/v1/register/confirm` takes token, password and a TOTP code.
7. The server creates the tenant and the owner account, marks the token used, and answers.
8. The visitor then logs in with tenant slug, email, password and code.

- Steps 5 and 6 reuse `InviteManager`'s password hashing and TOTP enrolment, not a second copy.
- Replay and expiry: a token is single use, 256 random bits, only its SHA-256 hash is stored.
- A used, expired or unknown token gets one flat refusal, like `ErrInviteInvalid`.

### Pending registration, not a pending account

- A new table `registrations` holds email, tenant name, token hash, TOTP secret, terms version,
  request time, expiry and used time.
- It has no `tenant_id` and no row level security, because no tenant exists yet.
- The app role gets grants on this table only, and the grants file says why.
- govue `account.Service.SignUp` creates the account at once and answers a conflict. That is an
  existence oracle. Its own doc names deferred creation as the fix. This approach is that fix.
- A purge deletes registrations past their expiry on a fixed interval. A refused expired token
  does not wait for the purge.

### Mail

- govue `mail` builds a plain text mail and sends it by SMTP. No queue, no retry.
- SMTP settings load through `mail.LoadConfig`. Enabling registration without them fails at startup.
- Sender `noreply@solobill.de` through the SMTP service of `ostendorf.tech`.
- A send failure is logged without address or token. The visitor retries after the spacing below.
- An address that already has an account gets a short notice mail instead of a link, within the
  same budget. The answer to the request stays identical.

### Abuse protection

- A per client limit from govue `ratelimit` on the challenge and the request routes.
- A global ceiling of mails per hour per process, so a botnet cannot flood the SMTP relay.
- A per mailbox budget in the database: 3 mails per 24 hours, at least 10 minutes apart.
- The mailbox is the lower case address without a `+tag`. The counter key is an HMAC of it.
- A counter row holds no address and is purged when its period ends.
- govue `pow` is a speed bump. The limits are the control, as the `pow` doc says.
- Limiters and the `pow` replay set are per process.
- The API chart runs one replica today (`replicaCount: 1`), so this holds.

### Switch and configuration

- `REGISTRATION_ENABLED`, default `false`, lives in `internal/config/config_registration.go`.
- Off: the routes above answer `403` with the code `registration_disabled`.
- `GET /api/v1/auth/methods` gains `registration: bool`. The web hides the link when it is false.
- Chart values, `README.md` and `docs/api.md` document the switch and the mail settings.

### Tenant slug

- Login needs a tenant slug in the path, so a new tenant needs a slug.
- The server derives it from the tenant name: lower case ASCII, hyphens, a random suffix on a clash.
- The confirmation page and a welcome mail show the slug once.

### Terms

- The request carries the version of the terms the visitor saw. The server refuses an unknown one.
- The version and the time of acceptance are kept on the tenant, not in a log.
- No IP address is stored. The record is version and time.

## Alternatives

- Create the account at request time and delete it unverified: matches the owner's wording, but
  needs a half filled `accounts` row under row level security and gives an existence oracle.
- Reuse govue `optin`: its store and its texts are waitlist specific, so it cannot hold a tenant name.
- A new govue package for verified mail tokens: right if a second consumer appears, too early now.
- Passkey only at registration: the owner chose password plus TOTP, passkeys follow in issue #174.
- No proof of work, limits only: simpler, but one cheap script then fills the per client budget.
- Invite only, no registration: contradicts the owner's decision that the app is open to everyone.

## Open questions

Each question carries a recommendation. The owner decides. No code before the answers.

1. Pending registration or pending account?
   The owner wrote "an unverified account is deleted". Recommendation: a pending `registrations`
   row, no account, because an account row cannot hide that an address exists.
2. How long is a confirmation link valid?
   Options: 24 hours, 48 hours as on the waitlist. Recommendation: 24 hours, hourly purge.
3. How many mails per address?
   Recommendation: 3 per 24 hours, 10 minutes apart, 50 per hour per process.
4. May one address own several tenants?
   `accounts` is unique per tenant, so the schema allows it. Recommendation: no, one tenant per
   address at registration, a known address gets the notice mail.
5. Who chooses the tenant slug?
   Options: derived by the server, chosen by the visitor. Recommendation: derived, a clash gets a suffix.
6. What does the terms acceptance record?
   Recommendation: terms version, privacy notice version and time, on the tenant, no IP address.
   The data processing agreement (issue #165) is a tenant level act: does it need its own record?
7. Does confirming log the visitor in?
   Recommendation: no, the visitor logs in with the factors just set, which proves the TOTP once more.
8. Proof of work on the request route: yes or no?
   Recommendation: yes. A `pow` solver in govue's web package is not verified for v0.12.0.
   If none exists, a govue issue comes first, as issue #175 requires.
9. Who may register: only Kleinunternehmer or every sole trader?
   Not a registration question. It follows issue #28 and the VAT scope. Owner: owner.
10. Who sets SPF, DKIM and DMARC for the sender, and does the relay sign for `solobill.de`?
    Not verified. Owner: owner. Next: name it in the infrastructure repository.

## Build order

1. Issues #149 and #174 merge first.
2. Migration, store and token code with tests.
3. Routes, mail, limits and the purge.
4. Web views in German and English.
5. Docs, chart values and the switch in `auth/methods`.

## ADR candidate

- Question 1 becomes an ADR once decided, because it fixes the data model of a public route.
