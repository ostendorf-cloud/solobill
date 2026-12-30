// SPDX-License-Identifier: Elastic-2.0

// Gives the local environment of Compose one address, like the ingress of an installation: the API
// below /v1, the sign-in stub below /local-provider and the web app for the rest.
import { readFileSync } from 'node:fs'
import { createServer as createSecureServer, get as secureGet } from 'node:https'
import { createServer, get, request } from 'node:http'
import { argv, env, exit } from 'node:process'

const port = Number(env.PROXY_PORT ?? 8080)

/** The server and the path for a request. */
export function target(path) {
  if (/^\/v1(\/|$)/.test(path)) return [env.PROXY_API, path]
  if (/^\/local-provider\//.test(path)) return [env.PROXY_PROVIDER, path.slice('/local-provider'.length)]
  return [env.PROXY_APP, path]
}

function forward(incoming, outgoing) {
  const [origin, path] = target(incoming.url)
  const { hostname, port: upstreamPort } = new URL(origin)
  const upstream = request(
    { hostname, port: upstreamPort, path, method: incoming.method, headers: incoming.headers },
    (reply) => {
      outgoing.writeHead(reply.statusCode, reply.headers)
      reply.pipe(outgoing)
    },
  )
  upstream.on('error', () => {
    if (!outgoing.headersSent) outgoing.writeHead(502)
    outgoing.end()
  })
  outgoing.on('close', () => upstream.destroy())
  incoming.pipe(upstream)
}

export const proxy = createServer(forward)

export function secureProxy(cert, key) {
  return createSecureServer({ cert, key }, forward)
}

if (argv[1]?.endsWith('local-proxy.mjs')) {
  if (env.PROXY_TLS) {
    const cert = readFileSync('/proxy.crt')
    if (argv[2] === 'healthcheck') {
      // The API needs discovery before it can serve requests.
      secureGet(
        { host: 'local-proxy', port, ca: cert, path: '/local-provider/.well-known/openid-configuration' },
        (reply) => exit(reply.statusCode === 200 ? 0 : 1),
      ).on('error', () => exit(1))
    } else {
      secureProxy(cert, readFileSync('/proxy.key')).listen(port)
    }
  } else if (argv[2] === 'healthcheck') {
    get({ port, path: '/healthz' }, (reply) => exit(reply.statusCode === 200 ? 0 : 1)).on('error', () =>
      exit(1),
    )
  } else {
    proxy.listen(port)
  }
}
