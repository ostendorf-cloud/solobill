# Self registration

A visitor creates an account on `app.solobill.de/register`, and an operator can switch it off.
Issue #175. The app is described in [solobill.md](solobill.md), the site in [site.md](site.md).

## Problem

- solobill has no self registration. An account comes from an invite, a local account or OIDC.
- The app is meant to be open to everyone, each user with an own login. A tenant comes later.
- A public signup creates tenants and sends mail to addresses the app does not control.
- Without limits, the form floods third parties with mail and probes which addresses exist.
- An account belongs to exactly one tenant today. A person in two tenants needs two logins.

## Goals

- A visitor registers with an email address and proves it by mail.
- The link opens a page where the visitor sets a password and enrols TOTP, like the invite path.
- Confirming creates the account only. It creates no tenant and no membership.
- A signed in account creates a tenant from its tenant list, or joins one by an invite.
- No account exists before the address is proven.
- Confirming does not log in. The visitor logs in with the factors just set.
- An account can belong to several tenants and a tenant can have several accounts.
- After the login the account sees its tenant list and can switch tenants.
- `REGISTRATION_ENABLED` is off by default. Off means no route answers and the web shows no link.
- The request answers the same for a new and a known address.
- The acceptance of the terms is recorded on the tenant with versions and time.
- The login, invite and OIDC flows keep working for their users after the model change.

## Non goals

- The legal texts. Issues #164 and #165 write them. The default of the switch stays off meanwhile.
- A record of the data processing agreement. The owner's answer names none. Issue #165 may add it.
- Passkeys at registration. They come later in the account settings, issue #174.
- Deleting an account or a tenant, exporting a tenant, billing and plans.
- A password reset mail and a "send me my login" mail.
- Choosing the slug and an own domain. Both are later plan features and are not built now.
- The landing page buttons and their URL setting. The landing issues cover them.
- A tenant onboarding wizard. The seller profile stays the first step after the first login.

## Decisions of the owner

- 2026-11-25: the email address is verified by a mail link before the account is usable.
- 2026-11-25: an unverified entry is deleted after a period that this concept names.
- 2026-11-25: every user gets an own tenant at once and is its owner. Reversed on 2026-12-06,
  see below: confirming creates the account only.
- 2026-11-25: the factors at registration are password plus TOTP, like the invite path.
- 2026-11-25: `REGISTRATION_ENABLED` is off by default, not only until the terms exist.
- 2026-11-25: build order is after issues #149 and #174, all three touch the router and `App.vue`.
- 2026-12-03: a pending registration is a `registrations` row, no account. See ADR 0007.
- 2026-12-03: the confirmation link is valid 24 hours. An hourly purge deletes the rest.
- 2026-12-03: mails per address get no own numbers. They wait for the shared limit set of govue
  (govue#354).
- 2026-12-03: an account is independent of a tenant, many to many. See ADR 0006.
- 2026-12-03: after the login the account lands on its tenant list. With no tenant it is asked
  whether to create one. It can switch tenants like an account switcher.
- 2026-12-03: the server proposes the tenant slug. Higher plans may choose it or connect an own
  domain. That is a later plan feature.
- 2026-12-03: the terms record holds terms version, privacy notice version and time, on the
  tenant, with no IP address. A tenant is now created after registration, see 2026-12-06.
- 2026-12-03: confirming does not log the visitor in.
- 2026-12-03: proof of work on the request route.
- 2026-12-03, OIDC concept for every app with users: local registration is always available.
  OIDC logins are added per account from all configured providers. Registering through SSO
  creates a new local user with an OIDC link. The account view lists the identities and can
  unlink them. A link is added only by a signed in user, never by email alone.
- 2026-12-06, question 3: confirming the mail link creates the account only, no tenant. Owner:
  "nur account weil man könnte sich ja auch den account anlegen um nur einem bestehenden tenant
  zu joinen". The tenant list prompt covers every account with no membership.
- 2026-12-06, question 4: the first account in a tenant it creates is `owner`. A tenant always
  keeps at least one active owner, so the last owner can neither leave nor be downgraded.
- 2026-12-06, question 5: an invite stays its own table and no membership exists before it is
  accepted, so the tenant owner learns nothing about an address. An address with an account
  accepts only while signed in as the account with the same address. The accept adds a
  membership with the invite's role and sets no factor.
- 2026-12-06, question 6: an OIDC identity links only from a signed in session, through a login
  at the provider bound to the session, never by email. Registering through SSO follows
  `REGISTRATION_ENABLED` and the terms step, needs `email_verified`, and creates an account with
  no password. A known address is refused with a hint to log in and link there. The last sign in
  method of an account cannot be unlinked.
- 2026-12-06, question 7: one membership opens its tenant directly. Several show the list. None
  shows the prompt to create a tenant. A menu in the header lists the memberships, switches, and
  offers "create tenant".
- 2026-12-06, question 8: `Rotate` gives the browser a new session id with the new tenant and
  role, and other sessions of the account keep their own tenant. The membership is read once per
  request, so a disabled membership ends access at once. Disabling an account calls `EndAll`
  for its subject.
- 2026-12-06, question 9: the plan belongs to a tenant, not to an account. Owner: "jeder tenant
  braucht einen plan, auch wenn er gratis ist. Und da ist dann halt das limit drin. mehrere
  tenants überschneiden sich nie. Ist ja zB eine firma mit einem kollegen und eine eigene firma
  und so. da darf es nichts überschneidendes geben." So every tenant has a plan, also a free
  one, and its limits live in that plan. Tenants never overlap. No limit or data is shared
  across the tenants of an account, and no account level cap exists. This concept names no
  number.
- 2026-12-06, terms: the versions seen at registration stay on the `registrations` row. They
  are recorded durably on the tenant at tenant creation.
- 2026-12-06, question 10: the migration pre check fails and names the addresses when one address
  has accounts in two tenants. A person merges them by hand, since the data is small.

## Approach

### Flow

1. `GET /api/v1/register/challenge` returns a govue `pow` challenge.
2. `POST /api/v1/register` takes email, terms versions and the solved challenge.
3. The answer is `200 {"ok":true}` for every address. The mail goes out after the answer.
4. The mail links to `/register/confirm?token=...`, a page of the web app. A `GET` changes nothing.
5. The page calls `POST /api/v1/register/totp-secret` and shows the secret once.
6. `POST /api/v1/register/confirm` takes token, password and a TOTP code.
7. One transaction creates the account and consumes the registration. It creates no tenant.
8. The answer does not start a session. The page sends the visitor to the login.
9. The visitor logs in with email, password and code. With no membership the account sees the
   prompt to create a tenant. Otherwise it follows the rule of the tenant list.

- Steps 5 and 6 reuse `InviteManager`'s password hashing and TOTP enrolment, not a second copy.
- The manager checks the token before it hashes the password. `InviteManager.AcceptInvite`
  hashes first, and the new manager must not copy that order.
- The link starts with `PUBLIC_BASE_URL`, a scheme and a host with no path. No `Host`,
  `X-Forwarded-Host` or `Forwarded` header builds it. A request header would let a stranger put
  an own host into a mail that the real service sends to a victim.
- Replay and expiry: a token is single use, 256 random bits, only its SHA-256 hash is stored.
- A used, expired or unknown token gets one flat refusal, like `ErrInviteInvalid`.
- An address that already has an account gets a short notice mail instead of a link. The mail
  says to log in and create a tenant from the tenant list. The answer to the request stays the
  same.

### Pending registration, not a pending account

Decided in [ADR 0007](../adr/0007-pending-registrations.md).

- A new table `registrations` holds email, token hash, TOTP secret, terms versions,
  request time, expiry and used time.
- It has no `tenant_id` and no row level security, because no tenant exists yet.
- The app role gets grants on this table only, and the grants file says why.
- The expiry is 24 hours after the request. An hourly purge deletes rows past it.
- A refused expired token does not wait for the purge.
- One row per mailbox: the lower case address with a `+tag` removed, unique. `email` keeps the
  address as typed.
- A second request for a pending mailbox replaces the token hash and expiry and clears the TOTP
  secret. The first token stops working. A refused request leaves the row alone.
- A successful confirm deletes the row in its transaction, so the plain text secret leaves with it.
- The row has no `used_at` and no send counter. The limiters keep their counters in process
  memory, and a restart resets them. The expiry and the purge bound the rows regardless.
- govue `account.Service.SignUp` creates the account at once and answers a conflict. That is an
  existence oracle. Its own doc names deferred creation as the fix. This approach is that fix.

### Account model

Decided in [ADR 0006](../adr/0006-global-accounts-with-memberships.md). The target, as intent:

- Schema, `accounts`:
  - It is global: `id` stays, `email` is unique case insensitively, then the factors and `status`.
  - It loses `tenant_id`, `role` and `oidc_subject`.
- Schema, `memberships`:
  - It holds `tenant_id`, `account_id`, `role` (`owner` or `member`) and `status`.
  - A tenant keeps at least one active owner. One checked function enforces it, with a test.
  - Its key `(tenant_id, account_id)` replaces `accounts_tenant_id_id_unique` as the composite
    foreign key target.
- Schema, `account_identities`:
  - It holds `account_id`, `issuer` and `subject`, and `(issuer, subject)` is unique.
  - It replaces the `oidc_subject` column.
- Schema, other tables:
  - `invites.created_by`, `files.uploaded_by` and `euer_assignments.created_by` reference
    `memberships (tenant_id, account_id)`.
  - `passkey_user_handles` and `passkey_credentials` lose `tenant_id` and belong to the account.
  - `tenants` gains `terms_version`, `privacy_version` and `terms_accepted_at`.
- Row level security:
  - Every tenant table keeps its policy on `app.tenant_id`, unchanged.
  - `memberships` is visible for the active tenant and for the rows of the own account.
  - `accounts` and `account_identities` are visible for the own account, and `accounts` also for
    the members of the active tenant.
  - The own account comes from a new setting `app.account_id`. A login lookup, which runs before
    any account is known, reads one row by address through a narrow login scope.
  - The step that adds the policies settles their exact form. The isolation test covers each.
- Sessions:
  - The subject stays `accounts.id`. The session carries `tenant_id` and `role` of the active
    membership, and carries neither before a tenant is chosen.
  - A tenant route without an active tenant answers `403` with the code `no_active_tenant`.
  - `TenantFromSession` still reads the tenant from the session only, never from a request field.
- Login:
  - The password and passkey login lose the tenant segment of their path. They take the address.
  - An unknown address still runs the same lookup and answers like a wrong password.
  - The OIDC callback finds the account by `(issuer, subject)`. `OIDC_DEFAULT_TENANT_SLUG`
    is dropped, because a login no longer needs a tenant.
  - The tenant slug is no longer a login credential. A user has nothing to forget.
- Switch:
  - A route takes a tenant id and checks the membership under the own account scope.
  - Then it calls govue `session.Rotate` with the new tenant and role in the session data.
  - Read in govue v0.12.0, not run: `Rotate` names an account switch as a use case.
- Invites:
  - An invite still fixes tenant, role and address. A new address creates the account and the
    membership in one step, with both factors, as today.
  - An address that has an account accepts only while signed in as that account. The accept adds
    a membership with the invite's role and sets no factor.
  - No membership exists before the accept, so the owner learns nothing about the address.
- Tenant creation:
  - A signed in account creates a tenant from its tenant list, with no mail step.
  - One transaction creates the tenant, the `owner` membership and the terms record.
  - The server derives the slug, see "Tenant slug".
- Migration of existing data:
  - Expand: add `memberships`, `account_identities` and the tenant columns. Copy every account
    row into a membership, keeping `accounts.id`, so sessions and foreign keys keep their meaning.
  - A pre check stops when one address has accounts in two tenants. A person merges them.
  - A one off subcommand copies `oidc_subject` into `account_identities`. The issuer comes from
    `OIDC_ISSUER_URL`, which a migration file cannot read.
  - Contract: re-point the foreign keys, move the passkey tables, then drop the old columns.
    The drop fails while a subject is uncopied.

### Mail

- govue `mail` builds a plain text mail and sends it by SMTP. No queue, no retry.
- SMTP settings load through `mail.LoadConfig`. Enabling registration without them fails at startup.
- Sender `noreply@solobill.de` through the SMTP service of `ostendorf.tech`.
- A send failure is logged without address or token. The visitor retries.

### Abuse protection

- Proof of work on the request route, from govue `pow`. It is a speed bump, not the control.
- The limits are the control.
- A per client limit from govue `ratelimit` on the challenge and the request routes.
- The mails per address and the global mail ceiling use the shared limit set of govue
  (govue#354). This concept names no numbers. Registration is not built before it exists.
- Limiters and the `pow` replay set are per process.
- The API chart runs one replica today (`replicaCount: 1`), so this holds.
- Creating a tenant from the tenant list needs no mail. Limits live in the plan of each tenant,
  and no account level cap exists.

### Proof of work: govue has both halves

Verified by reading the module cache of govue v0.12.0, not by running it:

- Go: the package `pow` issues and verifies challenges. `MemorySeen` is the replay set.
- Web: `createChallengeSolver` and `solveInWorker` are exported from `web/src/index.ts`.
- The solver takes the challenge route as option `path`. Its default is `/contact/challenge`.
- The solver waits the server's minimum age before a solution may go out, 3 seconds by default.
- A govue issue is therefore not needed. The register view uses the solver with
  `path: '/register/challenge'`.

### Switch and configuration

- `REGISTRATION_ENABLED`, default `false`, lives in `internal/config/config_registration.go`.
- Off: the routes above answer `403` with the code `registration_disabled`.
- On: startup refuses when the terms versions, the mail settings or `PUBLIC_BASE_URL` are
  missing. The switch cannot open a registration that cannot send a link or record versions.
- `GET /api/v1/auth/methods` gains `registration: bool`. The web hides the link when it is false.
- Chart values, `README.md` and `docs/api.md` document the switch and the mail settings.

### Tenant slug

- The server derives the slug from the tenant name given at tenant creation: lower case ASCII,
  hyphens, a random suffix on a clash. The user does not choose it.
- The tenant creation answer shows the slug once. It names the tenant in URLs, not in the login.
- A later plan feature lets the user choose the slug or connect an own domain.

### Terms

- The request carries the versions of the terms and the privacy notice the visitor saw.
- The server refuses an unknown version.
- At registration the versions stay on the `registrations` row. The account has no tenant yet.
- Creating a tenant shows the terms step and records the two versions and the time on the
  tenant, not in a log.
- No IP address is stored.

## Alternatives

- Create the account at request time and delete it unverified: needs a half filled `accounts`
  row and gives an existence oracle. See ADR 0007.
- Keep `accounts` per tenant: a person in two tenants keeps two logins. See ADR 0006.
- Reuse govue `optin`: its store and texts are waitlist specific and cannot hold a tenant name.
- A new govue package for verified mail tokens: right if a second consumer appears, too early now.
- Passkey only at registration: the owner chose password plus TOTP, passkeys follow in issue #174.
- No proof of work, limits only: simpler, but one cheap script then fills the per client budget.
- Invite only, no registration: contradicts the owner's decision that the app is open to everyone.

## Open questions

Each question carries a recommendation. The owner decides. No code before the answers.
Every other question was decided on 2026-12-06, see "Decisions of the owner".

1. Who may register: only Kleinunternehmer or every sole trader?
   Not a registration question. It follows issue #28 and the VAT scope.
   Recommendation: no gate in code, the landing copy and the terms name the audience.
   Owner: owner.
2. Who sets SPF, DKIM and DMARC for `solobill.de`, and does the relay sign for it?
   Not verified. Recommendation: an issue in the infrastructure repository, DMARC at `p=none`
   first. Owner: owner. Next: name it there.

## Build order

1. Issues #149 and #174 merge first.
2. ADRs 0004 and 0005 are accepted. The shared govue limit set (govue#354) and the shared OIDC
   parts (govue#351, #352, #353) are released and pinned.
3. Account model, own issue: the expand migration, the data copy, the policies with their
   isolation test, then the contract migration.
4. Auth code: stores and scope, login without a tenant slug, session with an optional tenant,
   the switch route and the membership check, the create tenant route with the owner rule,
   invites for a known account, OIDC by identity.
5. Web: login without a slug, the tenant list, the create tenant prompt and the switcher.
6. Registration: migration, store and token code with tests, routes, mail, limits and the purge.
   Confirming creates the account only.
7. Web: the register views in German and English, with the `pow` solver of govue.
8. Docs, chart values and the switch in `auth/methods`. `solobill.md`, section "Login on govue",
   is updated by the issue that may edit it.

## Related

- [ADR 0006](../adr/0006-global-accounts-with-memberships.md): accounts and memberships.
- [ADR 0007](../adr/0007-pending-registrations.md): pending registrations.
