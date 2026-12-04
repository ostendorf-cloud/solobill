# solobill

Accounting for a sole trader: offers, invoices, expenses, EÜR and the numbers for Elster.

## What it does

Commercial accounting tools start around 20 EUR per month, more than a sole trader's turnover
can carry. solobill is a Go API and Vue single page application on `govue`, backed by Postgres,
built to replace hand-written offers and invoices with gapless numbering, both VAT regimes, and
reports that cite the Elster form field for every figure. See `docs/concepts/solobill.md` for the
full design.

The foundation is in place: local and OIDC login, sessions, the invite flow, row level security,
and a Vue shell that proves login and the token contract work end to end. No accounting feature
exists yet.

Login runs on `govue`'s `account`, `session` and `passkey` packages: password and TOTP in one
step, passkeys next to them, an invite that sets the password and confirms the TOTP code
together, and OIDC bound to the same account. solobill keeps the tenancy rules on top. See the
section "Login on govue" in `docs/concepts/solobill.md` and `charts/solobill/README.md` for
the cookie, proxy, replica and passkey settings a deployment needs.

OIDC login is optional and starts at `GET /api/v1/auth/oidc/login`. The identity provider
redirects back to `GET /api/v1/auth/oidc/callback`, and `OIDC_REDIRECT_URL` must name that URL,
for example `https://solobill.example.com/api/v1/auth/oidc/callback`. solobill refuses to start
when that URL names another path or is not `https`. The old `/auth/oidc/...` paths answer a JSON
`404`.

A tenant's own mailbox (issue #46) is optional. `MAILBOX_CREDENTIAL_KEY_FILE` names a file with
the key that encrypts the stored mail passwords, and without it the mailbox is off. Hosts of
private networks are refused unless `MAILBOX_ALLOW_PRIVATE_TARGETS` is `true`. The settings and
the connection test exist as a package so far, with no route. See `docs/adr/0004-tenant-mailbox.md`
and the section "Tenant mailbox" in `charts/solobill/README.md`.

## Install

```sh
task setup
```

Installs the pinned toolchain (Go, Node, pnpm, and the lint and release tooling) through `mise`.

## Use

```sh
task build       # builds web/ and compiles the solobill binary into bin/solobill
bin/solobill
```

The binary serves the HTTP API and the built Vue shell behind it; see `internal/config`'s package
doc for the environment variables it reads on startup, `DATABASE_URL` and the session signing key
included.

## Run it locally with Docker

```sh
cp .env.example .env
# fill in .env: openssl rand -hex 24 for the two database passwords,
# openssl rand -hex 32 for SESSION_CODEC_KEY and CSRF_KEY
docker compose up --build
```

This builds the two images of `Dockerfile`, the API (`api`) and the frontend (`frontend`), and
starts `postgres`, a one-shot `migrate` service that applies `db/migrations` and exits, the
`api`, which waits for `migrate` to finish, and the `frontend`. The database comes up with a
seeded `demo` tenant (`SEED_TENANT_SLUG`/`SEED_TENANT_NAME` in `.env.example`), so there is a
tenant to use right away. Open `http://localhost:8080`, not `127.0.0.1`: compose configures
passkeys for the relying party `localhost`, the one host WebAuthn allows over plain HTTP.

The browser only talks to the frontend. It serves the Vue app and forwards `/api/` to the API
container, so cookies and the CSRF check see one origin, as the Ingress gives in the cluster.
That development proxy forwards request bodies up to 1 MiB, so a larger receipt upload answers
`413` under compose only.

The `api` never connects to Postgres as the bootstrap superuser `migrate` uses to run the
migrations: see the comment on `docker-compose.yaml`'s `postgres` service for why there are two
separate database roles, and `AGENTS.md` for the one-line summary.

The published images `ghcr.io/ostendorf-cloud/solobill-api` and
`ghcr.io/ostendorf-cloud/solobill-frontend` are each one manifest list for `linux/amd64` and
`linux/arm64`.

`task dev:up` and `task dev:down` wrap `docker compose up --build -d` and `docker compose down`.
`task test:e2e` starts the stack and proves login, `GET /api/v1/me` and a CSRF protected `POST`
through the frontend.

## Development

```sh
task setup
task check
```

`task check` runs every lint, build and test target one after another; `task --list` shows them
individually. The Go targets do not need the frontend build: no Go package embeds it. Only the
frontend image does, and its `Dockerfile` stage builds it.

`task check` never needs a database: `task generate:check` parses `db/migrations` statically, with
no connection, to confirm the sqlc-generated query code in `internal/storage/postgres/sqlcgen` is
up to date. The row level security isolation test needs a real Postgres 18, so it runs separately:

```sh
dbmate up
task test:integration
```

`DATABASE_URL` points at that Postgres; `dbmate up` applies `db/migrations`, and
`task test:integration` runs against the same database.

Releases are driven by [release-me](https://github.com/ostendorf-cloud/release-me): Conventional
Commits decide the version, and merging the release pull request it maintains cuts the release.
`CHANGELOG.md` is generated, never hand edited.
