# Contributing

## Set up

```sh
task setup
```

`task setup` installs the tools that `mise.toml` pins and sets `core.hooksPath` to `hooks/git`. The commit hook needs `python3` on the path. Turn on commit signing with `git config commit.gpgsign true`: the check `commit-signatures` fails for a commit that GitHub does not report as verified.

## Run it

`task dev` starts PostgreSQL, a sign-in stub and a bank stub through Compose. The bank stub listens on `http://localhost:8091` by default. The task runs the API on `http://localhost:8080` with reload. Start the web app beside it with `task dev:web`. `task dev:docs` serves the documentation site on `http://localhost:3100` and `task dev:landing` the landing page on `http://localhost:3200`. `task preview:web` builds the web app and shows it with invented data, without an API or a container engine: see [apps/app/e2e/README.md](apps/app/e2e/README.md). `task up` builds the images and runs the whole application on `http://localhost:3000`, with both sites on the same two ports. With Docker, add `COMPOSE="docker compose"`.

The Go tests use PostgreSQL through Compose, or a private server when there is no container engine. The checks `image-build` and `image-run` need a container engine, and `chart-install` needs one that may run a privileged container.

## Sign in through the built images

On Linux, run `task check:image-run COMPOSE="docker compose"` after `task setup`. Use Docker Compose 2.24.4 or newer, or Podman with a compatible Compose provider. Install OpenSSL and the system libraries for Chromium. The check installs the pinned workspace dependencies and Playwright Chromium.

The check tests the hardened API and builds the local images for a separate HTTPS project. Chromium follows the Example ID callback through the trailing slash redirect, sets a password and signs in with it in a fresh context. Both sessions must survive a reload and open the account directly. After sign-out the same link must lead to sign-in. The test also opens account mail links with and without a trailing slash.

CI first runs the quick start from a clean checkout. The browser check reuses those images and must finish in under five minutes, including dependency installation and cleanup.

## Checks

```sh
task check
```

`task --list` names every check. CI runs one job per check, named like the check, and each job runs the task of that name. A job is skipped when no changed file can affect it: the map is in `.github/affected-checks.json`. The release pull request, from the branch `release-me/main` of this repository, runs every check, and so does every run in which the job `affected` fails.

## Commits and pull requests

The rules are the skills `commit` and `pull-request`: Conventional Commit, signed, signed off, squash merge. The checks `commit-subjects`, `commit-signoff` and `commit-signatures` enforce the first three.
