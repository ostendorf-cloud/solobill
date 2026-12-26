# solobill

The skills apply and are not repeated here.

Ask the user by the skill `ask-user`: through the question tool, not as text at the end of a message. A run without a person returns the question and does not guess.

solobill writes invoices for sole traders in Germany: a Go API and a Nuxt web app. `CONCEPT.md` says what it does and what it leaves out.

## Commands

- `task setup`: install the pinned tools and switch on the git hooks.
- `task check`: every check, in parallel. `task --list` names them.
- `task generate`: the server code, the queries and the web client.
- `task dev`: PostgreSQL and the sign-in stub from Compose, the API with reload. `task dev:web` starts the web app.
- `task up`: the whole application from its images.

## Components

A feature changes what it needs of:

- `api/openapi.yaml` and the code generated from it (`internal/api/gen`, `packages/api-client`).
- Migrations and queries in `internal/db`, and the generated `sqlcgen`.
- The server in `cmd/solobill` and `internal/`.
- The web app in `apps/app`, in both languages.
- The Helm chart in `charts/solobill`: a new setting is a value, its schema, its test and the `ci/` values.
- The documentation in `docs/` and `docs/de/`, with the same pages. `apps/docs` builds the public site from them and `api/openapi.yaml`.
- The landing page in `apps/landing`, in both languages: it changes when `CONCEPT.md` changes.
- Tests.

## Constraints

- An issued document never changes, and neither does its PDF.
- A stored file never changes, and the storage interface has no delete.
- Frozen payload versions 1 and 2 never change shape, and a stored XRechnung never changes.
- Every table with `business_id` has a row-level policy. Only `db.InBusinessTx` sets the business.
- Amounts are integers in cents, computed by `internal/money`.
- A template version that has shipped stays, with its limits.
- A legal row of `internal/depreciation` that has shipped never changes.
- The stored figures of a close (`euer.FiguresV1`) never change shape.
- A write that can change the figures of a year is refused for a closed year by a trigger.

## Rules

- `.claude/settings.json` enables two plugins: `ostendorf-cloud-skills` holds the general rules, `skills-ostendorf-cloud` the rules that need the owner's own tools and files.
- The repository was made from the template `scaffold`.
- Every script is Python, standard library only, with a test in `tests/`.
- CI runs one job per check on `ubuntu-latest`. A new check is a task, a job and an entry in `.github/affected-checks.json`.
- No `CHANGELOG.md`: release-me writes it.
