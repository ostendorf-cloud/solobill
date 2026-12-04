# 0004 Tenant mailbox: host protection, encrypted credentials and a minimal probe

- Status: proposed
- Decider: the owner, pending review of the pull request.
- Date: 2026-12-04
- Issues: #46

## Context

- A tenant gives solobill the address of its own IMAP and SMTP server.
  The process then connects to a host that a stranger chose.
- Such a connection can reach the cluster, the node or the cloud metadata service.
  This is server side request forgery.
- The process must use the mail passwords, so a hash is no option.
  A database dump must not reveal them.
- The Go module proxy is unreachable from the sandbox that built this change.
  No new module could be added.
- The owner has not yet decided the default for a processed mail, the polling interval,
  the AI data processing agreement and retention.

## Decision

- Every connection to a tenant's server goes through `internal/netguard`.
  The application encrypts the passwords with AES-256-GCM under a key from a `_FILE` secret.
- `netguard` refuses loopback, private, link local, shared and cloud metadata addresses.
  It checks every resolved answer and checks again at connect time.
- The operator may allow private addresses with `MAILBOX_ALLOW_PRIVATE_TARGETS`.
  The metadata addresses stay refused.
- A sealed value is a version byte, a key id, a nonce and the ciphertext.
  The tenant and the column are authenticated data, so a copied value does not open.
- One current key and one optional previous key give a key change.
  TLS is required, certificates are always verified, and there is no plain mode.
- The connection test is a small probe on the standard library: IMAP over `net`,
  SMTP over `net/smtp`.
  It returns a failure code and never the text of the server.
- A stored password follows only an unchanged host, port and username.
  A changed endpoint needs the password again, so a hijacked session cannot send it elsewhere.

## Consequences

- Mail passwords stay safe in a database dump, a backup and a read only SQL injection.
  They are not safe against an attacker who also holds the key.
- Losing the key loses every stored mail password.
  The tenants enter them again.
- The key lives in one Secret for all tenants.
  A key per tenant would need a key service this repository does not have.
- A key change needs the previous key until each password is saved again.
  A rewrite command is a follow up.
  Until then the old key stays, or the tenants enter their passwords again.
- The probe speaks only the commands it needs and reads or sends no mail.
  The receiving worker needs a real client library, chosen when the module proxy is reachable.
- The rate limit of connection tests is in memory per process.
  With several replicas a tenant gets a multiple of it.
- A name that answers a public address at the first check and a private one later
  is refused by the check at connect time.

## Alternatives

- Encryption in Postgres with `pgcrypto`.
  The key then travels in every query and appears in statement logs.
- A secret manager per tenant such as OpenBao.
  It adds a runtime dependency that every installation must run.
  The sealed format allows a later move.
- A prompt for the password on every use.
  The receiving worker could not run unattended.
- A deny list of host names instead of resolved addresses.
  A name can point anywhere.
- OAuth to the mail provider.
  Not every server offers it, and a small own server does not.
  It can be added beside passwords later.
- `go-imap` for the probe.
  The module proxy was unreachable, and a handshake needs far less than a full client.
  It is deferred to the receiving worker.

## Related

- Concept: [docs/concepts/solobill.md](../concepts/solobill.md).
  It is not updated here, since only the contract issue #67 edits it.
- Chart: [charts/solobill/README.md](../../charts/solobill/README.md), section "Tenant mailbox".
