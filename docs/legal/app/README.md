# Data processing agreement and privacy notice of the app (draft)

Drafts for issue 165. They are review material for the owner and a lawyer. They are not legal
advice.

## Files

The texts are typed modules under `landing/src/legal`. The pages of the marketing site render
them, so the draft and the page cannot drift.

The privacy notice of `privacy.{de,en}.ts` is the one text the site renders. It is shown at
solobill.de/{de,en}/privacy and covers the website and the app. The separate website draft of
issue 160, `docs/legal/landing/privacy.{de,en}.md`, is superseded by it. The owner checks during
review whether website facts from that draft are missing in the rendered text.

- `avv.de.ts`: the agreement under Art. 28 GDPR in formal German. It is binding. Annex 1 holds
  the data, annex 2 the measures, annex 3 the sub-processor list.
- `avv.en.ts`: English convenience translation.
- `privacy.de.ts`: the privacy notice of the app in German. It is binding.
- `privacy.en.ts`: English translation.
- `document.ts`: the shape of a text and the two note kinds.
- `document.test.ts`: fails when German and English differ in sections, blocks, table size or
  note kinds, or when a text holds a dispute resolution clause, a dash, a typographic quote or
  a leftover marker.

## Wiring

The pages live on the marketing site, not in the app (owner decision of 2026-11-29).

- `landing/src/components/PrivacyPage.vue` and `TermsPage.vue` render a text through
  `LegalDocument.vue` in govue's `GovueLegalPage`. `AvvPage.vue` renders the AVV in govue's
  `GovueAgreementPage`. All put the text in `LegalBody.vue`. The imprint is still
  `LegalPlaceholder.vue`.
- The routes are `/{de,en}/privacy`, `/{de,en}/imprint`, `/{de,en}/terms` and
  `/{de,en}/agreement`, prerendered, in `landing/src/pages.ts`. A visitor needs no session.
- `landing/src/components/SiteFooter.vue` renders govue's footer on every page of the site with
  the imprint, privacy, terms and agreement links. The app's `App.vue` links the imprint,
  privacy and terms.
- The app host redirects its legal paths to the site with a `302` and an absolute `Location`:
  `/imprint`, `/privacy`, `/terms`, `/impressum`, `/datenschutz`, `/datenschutzerklaerung`,
  `/agb` and `/{de,en}/{imprint,privacy,terms}`. `LegalConfig.Terms` switches the last
  two terms paths on. The origin is `SITE_URL` (`frontend.siteUrl` in the chart,
  default `https://solobill.de`). Code: `AppConfig.Legal` in `internal/frontendserver/server.go`.
  The redirects run inside govue's chain: security headers, access log and rate limit apply,
  and a path that is not clean gets govue's plain `404`.
- Every open point shows on the page as a note labelled `OWNER DECISION:` or `NOT VERIFIED:`,
  in both languages. Search the text modules for `decision(` and `unverified(` to list them.
  The owner removes a note when the point is resolved.
- [govue issue 293](https://github.com/ostendorf-cloud/govue/issues/293) is closed. It gave
  `GovueAgreementPage` and the `agreement` legal page (govue v0.13.0). The shell takes plain
  clauses. The AVV has tables and notes under a clause, so `AvvPage` passes no sections and puts
  the whole text in the shell's slot.
- [govue issue 290](https://github.com/ostendorf-cloud/govue/issues/290) is closed. It gave
  same-host aliases only. The redirect to another origin came with `AppConfig.Legal` and
  `LegalConfig.Origin` (govue v0.13.0), which the app host uses.
- govue has no Go side for the agreement. The app host does not redirect `/{de,en}/agreement`
  to the site, so the app's footer does not link it. This is a missing govue piece.
- An unprefixed `/agreement` and `/avv` are not served on either host.
- The acceptance of the agreement by click through in the app is not built. It stores the time
  and the document version and is its own issue.
- The link at registration needs the registration work of issue 175. It is not wired.
- The terms draft (issue 164) lives on the site too since issue 206, see
  `docs/legal/terms/README.md`. The app keeps no terms view.

## Statement to code checklist

| Statement | Document | Evidence | Result |
| --- | --- | --- | --- |
| Tenant separation by row level security, app role without `BYPASSRLS` | AVV annex 2 | `db/migrations`, `AGENTS.md`, `charts/solobill/README.md` | read, role in production not verified |
| Passwords as Argon2id hash | AVV annex 2, privacy 3 | `internal/auth/login.go`, `internal/httpapi/auth_handlers.go` | read, parameters not verified |
| TOTP secret in plain text, 32 characters | AVV annex 2, privacy 3 | `db/migrations/20261112233249_create_accounts.sql` | read |
| Passkeys stored with name, counter, data, and a user handle per account | privacy 3 | `db/migrations/20261120090000_create_passkey_credentials.sql` | read |
| OIDC subject stored | privacy 3 | `accounts.oidc_subject` | read |
| Invite stores email, role, token hash, expiry, redemption time, `created_by` and the pending TOTP secret in plain text (32 characters) | privacy 3, AVV annex 1 and 2 | `db/migrations/20261112233253_create_invites.sql`, `internal/config/config.go` (7 days) | read |
| Customer fields | AVV annex 1 | `db/migrations/20261113150832_create_customers.sql` | read |
| Free text and file fields (payments `method` and `note`, `description`, documents `notes`, `payment_terms`, `customer_reference`, files purposes and `uploaded_by`, tenants `name` and `slug`) | AVV annex 1 | migrations for payments, expenses, other income, documents, files, tenants | read |
| `tenants` has no row level security, every table with a tenant identifier has | AVV annex 2 | `db/migrations/20261112233244_create_tenants.sql` and the other migrations | read |
| Customers and catalogue items soft deleted only | AVV 9, privacy 7 | `DeleteCustomer`, `DeleteCatalogueItem` in `internal/storage/postgres/queries` | read |
| Hard delete of draft documents, expenses, other income and of passkeys | AVV 9, privacy 7 | `DeleteDraftDocument`, `DeleteDraftExpense`, `DeleteDraftOtherIncome`, `DeletePasskeyCredential`, routes in `internal/httpapi` | read |
| Issued documents, payments, booked expenses, booked other income, files immutable | AVV 9, annex 2 | triggers, `docs/concepts/solobill.md` | read, not run |
| No delete path for objects | AVV 9 | `docs/concepts/solobill.md`, `storage.ObjectStore` | read |
| SHA-256 on receipts | AVV annex 2 | `docs/concepts/solobill.md` | read |
| Object lock and versioning | AVV annex 2 | `docs/concepts/solobill.md` | not verified, operating requirement |
| Single instance, sessions in memory | AVV annex 2 | `charts/solobill/README.md`, `cmd/solobill/main.go` | read |
| Login rate limits per address and account | AVV annex 2, privacy 3 | `internal/httpapi/login_limits.go` | read |
| Cookie `solobill_invite_oidc` | privacy 4 | `internal/auth/oidc.go` | read |
| Cookie `__Host-solobill_invite` (`solobill_invite` without TLS), HttpOnly, Secure, SameSite Strict, one hour | privacy 4 | `internal/httpapi/auth_handlers.go` | read |
| Session cookie holds an opaque random id, state in a server side store | AVV annex 2 | govue `session` sources | read in govue |
| Cookies `__Host-session`, `__Host-login`, `__Host-govue-passkey` | privacy 4 | govue v0.15.0 sources, `internal/config/config.go` | read in govue, not in the running app |
| Cookie `solobill_invite_oidc`: HttpOnly, Secure, SameSite Lax, no `__Host-` prefix, no Max-Age, cleared at the callback, signed value valid 10 minutes | privacy 4 | `internal/auth/oidc.go`, govue `session.DefaultLoginLifetime` | read |
| Session lasts 2 hours idle and 12 hours at most, solobill passes no value of its own | privacy 4 | `cmd/solobill/main.go`, govue `session.DefaultIdle` and `session.DefaultLifetime` | read in govue v0.15.0 |
| CSRF without cookie | privacy 4 | govue `csrf`, `internal/httpapi` | read in an earlier pass, not re-run |
| Access log fields | privacy 3 | `internal/httpapi/httpapi.go` (`middleware.AccessLog`) | read, output not verified |
| No analytics in the app | privacy 1 | search of `web/src`, `internal`, `cmd`, `charts` for umami, analytics, gtag, plausible | no hit |
| No analytics on the pages | privacy 1 | `landing/src` loads no analytics script, the site's own analytics is still planned (`docs/concepts/site.md`) | read, owner to confirm before launch |
| No audit log | AVV annex 2 | search of `db/migrations`, `internal` | read |
| App sends no email | AVV annex 3, privacy 6 | `internal/config/config.go` has no SMTP setting | read |
| Backups, TLS, encryption at rest, incident process | AVV | none | not verified |
| A visitor reads both pages without a session | pages | prerendered files in `landing/dist`, `PrivacyPage.vue` and `AvvPage.vue` call no API | read, not run against the real server |

## Data flow to statement checklist

| Data flow | Statement in the drafts |
| --- | --- |
| Browser to ingress to frontend and API | logs and TLS, privacy 3 and 9, both marked not verified |
| API to PostgreSQL | AVV annex 1 and 2 |
| API to object store (receipts) | AVV annex 1, 2 and 9 |
| API to identity provider (OIDC) | privacy 6, open question on who runs it |
| API to SMTP | none yet, AVV annex 3 open |
| Backups | AVV 9 and annex 2, all not verified |
| Metrics endpoint | AVV annex 2, not public |
| Browser localStorage | privacy 4 |

## Discrepancies with the issue text

- The issue says the cookies are "session and CSRF only". The code derives the CSRF token from
  the session and sets no CSRF cookie. The real cookies are the session cookie, the OIDC login
  cookie, the OIDC invite cookie, the passkey ceremony cookie and the invite cookie of the local
  account invitation.
- The issue lists "audit data". The migrations hold no audit log table.
- The issue names the SMTP service as a sub-processor. The app has no mail code yet, so annex 3
  lists none and marks the mail service open.

## Open owner decisions

- Backups: schedule, location, retention, encryption, restore test.
- Retention: server logs, ingress logs, Umami (if used in the app), invites, backups.
- Deletion: how and when an account and its data are deleted after the contract ends, given
  that the application has no delete path for an account, a tenant or booked data.
- Export: a complete export of all data of an account, or on request.
- Sub-processors: SMTP service name and operator, backup storage, identity provider operator.
- Contact for data subjects, data protection officer, supervisory authority.
- Who may be a Customer (business only or consumers, issue 28).
- Separate acceptance of the AVV at registration.
- Breach notice period and incident process.
- Notice period for new sub-processors, audit mode.
- Encryption at rest and TOTP secret encryption.

## Lawyer questions

- The Art. 6(1)(c) basis in the privacy notice section 5.
- The cookie statement under Section 25(2) no. 2 TDDDG.
- The relation of the AVV liability clause to the terms of use.
- The general authorisation of sub-processors and the objection right.
