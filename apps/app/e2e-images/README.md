# Sign in through the web image

Use Linux with Docker Compose 2.24.4 or newer, OpenSSL and the pinned Node and pnpm versions. From the repository root run

```sh
pnpm install --frozen-lockfile
cd apps/app
pnpm exec playwright install chromium
pnpm exec playwright test --config playwright.images.config.ts
```

The test builds the images and starts a separate Compose project. The proxy serves HTTPS on a free loopback port and handles internal provider discovery over TLS. Only the test browser and API trust the temporary certificate. The fixture removes the containers, volumes and certificate on exit. The mail links contain synthetic proofs. No email account is needed.
