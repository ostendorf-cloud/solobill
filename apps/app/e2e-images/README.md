# Sign in through the web image

Run `task check:image-run COMPOSE="docker compose"` from the repository root. See [Contributing](../../../CONTRIBUTING.md#sign-in-through-the-built-images) for prerequisites and coverage.

The proxy serves HTTPS on a free loopback port and handles internal provider discovery over TLS. Only the test browser and API trust the temporary certificate. The runner removes the containers, volumes and certificate on exit. The mail links contain synthetic proofs. No email account is needed.
