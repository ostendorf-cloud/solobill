# 0006 Accounts are global identities with tenant memberships

- Status: proposed
- Decider: the owner, decisions of 2026-12-03 and 2026-12-06 on issue #175.
- Date: 2026-12-03
- Issues: #175

## Context

- `accounts` carries `tenant_id` and is unique per tenant on `(tenant_id, lower(email))`.
- A login names the tenant slug in its path. A person in two tenants has two accounts and two
  sets of factors.
- Row level security on every tenant table reads `app.tenant_id`. It is the isolation guarantee.
- `invites`, `files`, `euer_assignments` and both passkey tables reference `accounts (tenant_id,
  id)`, so a row cannot point at an account of another tenant.
- `accounts.oidc_subject` holds one subject with no issuer. The OIDC concept of the owner needs
  several providers and identities added per account.
- The owner decided: an account is independent of a tenant, many accounts per tenant and many
  tenants per account.

## Decision

- Accounts become global identities, a membership links an account to a tenant with a role,
  and row level security of the tenant tables stays on the active tenant.
- One person has one account, one set of factors and one login without a tenant slug.
- The policies of the tenant tables stay unchanged, so their isolation test keeps proving the
  guarantee.
- The active tenant comes only from a membership the server checked, never from client input.
- Composite foreign keys point at `memberships (tenant_id, account_id)`, so a row still cannot
  name a member of another tenant.
- `account_identities (issuer, subject, account_id)` replaces `accounts.oidc_subject`.
- Passkeys belong to the account and work for every tenant of it.
- The first account in a tenant it creates is `owner`. A tenant always keeps at least one active
  owner.
- An invite stays its own table and gives no membership before it is accepted. An address with
  an account accepts only while signed in as that account, and the accept sets no factor.
- An OIDC identity links only from a signed in session, never by email.

## Consequences

- Negative: `accounts`, `memberships` and `account_identities` are scoped by account, not by
  tenant. They are new policy surface and new entries in `tablesWithoutTenantID`.
- Negative: no database policy ties the active tenant to a membership. One checked function
  and its tests carry that, so a flaw there reaches another tenant's data.
- Negative: two accounts with one address in two tenants have different factors. The data
  migration cannot merge them by itself and stops for a person to decide.
- Negative: login, session, invite, OIDC and passkey code change together, and the web login
  loses its tenant slug.
- Negative: an owner inviting a known address must not learn that the account exists.
- Positive: the address is unique, a person keeps one password, one TOTP secret and one passkey
  set, and the slug is no longer something to remember.

## Alternatives

- Keep accounts per tenant and link them by email: email is no identity key, and it repeats
  the link by email alone that the OIDC concept forbids.
- Keep accounts per tenant and add a `persons` table above them: the session then carries two
  ids and every login resolves two layers, for no gain over a membership.
- One tenant per account, a column on `accounts`: the owner decided on many to many.
- Scope the new tables in the application only: the guarantee sits below the application, so
  the new tables get policies too.

## Related

- Concept: [docs/concepts/registration.md](../concepts/registration.md), section "Account model".
- [ADR 0007](0007-pending-registrations.md): a pending registration is no account.
