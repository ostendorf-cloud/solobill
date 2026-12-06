# 0005 A pending registration is a row of its own, not a pending account

- Status: proposed
- Decider: the owner, decision of 2026-12-03 on issue #175.
- Date: 2026-12-03
- Issues: #175

## Context

- Registration is a public route. The request must answer the same for a known and an unknown
  address.
- The mail goes to an address the app does not control. Nothing durable may exist for it before
  the link is used.
- Under [ADR 0004](0004-global-accounts-with-memberships.md) the address is unique across all
  accounts. A pending account row would claim it and show it as taken.
- govue `account.Service.SignUp` creates the account at once and answers a conflict for a
  known login. That answer is an existence oracle.
- The owner decided on 2026-11-25 that an unverified entry is deleted after a period. On
  2026-12-03 the period is 24 hours with an hourly purge.

## Decision

- A pending registration is a row in `registrations`, with no account, and the confirm
  transaction creates the account. Confirming creates no tenant and no membership.
- The row holds the address, token hash, TOTP secret, terms versions and times.
- It has no `tenant_id` and no row level security. The grants of the app role name this table
  only, and the grants file says why.
- The confirm transaction consumes the row, so a token works once, also under two concurrent
  confirms.
- An hourly purge deletes rows past their expiry. A refused expired token does not wait for it.

## Consequences

- Negative: the table sits outside tenant isolation. It needs an entry in
  `tablesWithoutTenantID` with a reason.
- Negative: the TOTP secret is plain text on the row for up to 24 hours, as on `invites`.
- Negative: the route stays an abuse target. It needs proof of work, per client limits and the
  shared mail limit of govue (govue#354).
- Negative: the confirm transaction writes the account and consumes the row. A failure must
  leave no half made account and no usable token.
- Positive: an address that has an account cannot be told from a new one by the request answer.
- Positive: the purge touches one table and never an account.

## Alternatives

- A pending account row with a status: it claims the address, shows it as taken, and a purge
  has to delete the account with it.
- govue `account.Service.SignUp` with deferred confirm: it answers a conflict for a known login.
- govue `optin`: its store and texts are waitlist specific and cannot hold a tenant name.
- A signed token that carries the data and keeps no row: it cannot be consumed once and it
  cannot hold a server owned TOTP secret.

## Related

- Concept: [docs/concepts/registration.md](../concepts/registration.md).
- [ADR 0004](0004-global-accounts-with-memberships.md): accounts are global.
