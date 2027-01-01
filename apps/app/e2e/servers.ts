// SPDX-License-Identifier: Elastic-2.0

// Starts the mock API and the server of the static build, for the scripts that run without the test
// runner.
import { spawn } from 'node:child_process'
import { createServer } from 'node:net'
import { fileURLToPath } from 'node:url'

/** A port that is free now, so a run does not collide with another one. */
export function freePort(): Promise<string> {
  return new Promise((resolve, reject) => {
    const server = createServer().on('error', reject)
    server.listen(0, '127.0.0.1', () => {
      const address = server.address()
      server.close(() => resolve(String(typeof address === 'object' && address ? address.port : 0)))
    })
  })
}

/** Starts both servers and waits until they answer. `stop` ends them. */
export async function startServers(ports: { api: string; app: string }, env: Record<string, string> = {}) {
  const api = `http://127.0.0.1:${ports.api}`
  const app = `http://127.0.0.1:${ports.app}`
  let ended: string | undefined
  const servers = ['mock-api.ts', 'static-server.ts'].map((file) => {
    const server = spawn(process.execPath, [fileURLToPath(new URL(file, import.meta.url))], {
      stdio: ['ignore', 'ignore', 'inherit'],
      env: { ...process.env, ...env, E2E_API_PORT: ports.api, E2E_APP_PORT: ports.app },
    })
    server.on('exit', () => (ended ??= file))
    return server
  })
  const stop = () => servers.forEach((server) => server.kill())
  for (const url of [`${api}/health`, `${app}/config.json`]) {
    for (let attempt = 0; ; attempt++) {
      if (ended || attempt === 50) {
        stop()
        throw new Error(ended ? `${ended} ended. Is its port in use?` : `${url} does not answer`)
      }
      if (
        await fetch(url).then(
          (answer) => answer.ok,
          () => false,
        )
      )
        break
      await new Promise((resolve) => setTimeout(resolve, 100))
    }
  }
  return { api, app, stop }
}
