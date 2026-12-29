# Contributing

## Set up

```sh
task setup
```

`task setup` installs the tools that `mise.toml` pins and sets `core.hooksPath` to `hooks/git`. The commit hook needs `python3` on the path. Turn on commit signing with `git config commit.gpgsign true`: the check `commit-signatures` fails for a commit that GitHub does not report as verified.

## Run it

`task dev` starts PostgreSQL, a sign-in stub and a bank stub through Compose. The bank stub listens on `http://localhost:8091` by default. The task runs the API on `http://localhost:8080` with reload. Start the web app beside it with `task dev:web`. `task dev:docs` serves the documentation site on `http://localhost:3100` and `task dev:landing` the landing page on `http://localhost:3200`. `task up` builds the images and runs the whole application on `http://localhost:3000`, with both sites on the same two ports. With Docker, add `COMPOSE="docker compose"`.

The Go tests use PostgreSQL through Compose, or a private server when there is no container engine. The checks `image-build` and `image-run` need a container engine, and `chart-install` needs one that may run a privileged container.

## Checks

```sh
task check
```

`task --list` names every check. CI runs one job per check, named like the check, and each job runs the task of that name. A job is skipped when no changed file can affect it: the map is in `.github/affected-checks.json`. The release pull request, from the branch `release-me/main` of this repository, runs every check, and so does every run in which the job `affected` fails.

## Commits and pull requests

The rules are the skills `commit` and `pull-request`: Conventional Commit, signed, signed off, squash merge. The checks `commit-subjects`, `commit-signoff` and `commit-signatures` enforce the first three.
