/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { describe, expect, it } from 'vitest'

import { routeModules, routes } from '.'
import { navigationEntries } from './meta'

/** baseName turns './routes/assets.ts' into 'assets'. */
function baseName(path: string): string {
  return path.replace(/^.*\//, '').replace(/\.ts$/, '')
}

describe('routes', () => {
  it('keeps the existing named routes', () => {
    const names = routes.map((r) => r.name).filter(Boolean)
    expect(names).toEqual(expect.arrayContaining(['home', 'login', 'accept-invite']))
    expect(new Set(names).size).toBe(names.length)
  })

  // The frontend server (cmd/frontend, govue app mode) answers /assets and
  // /api itself, with the bundle and a JSON 404, and the Ingress sends /api
  // to the API. A route under either would never reach the app on a reload.
  it('keeps every route path off the prefixes the server owns', () => {
    const owned = ['/assets', '/api']
    const paths = Object.values(routeModules)
      .flat()
      .map((r) => r.path)
    expect(paths.length).toBeGreaterThan(0)
    for (const path of paths) {
      for (const prefix of owned) {
        expect(path === prefix || path.startsWith(`${prefix}/`), `${path} is under ${prefix}`).toBe(
          false,
        )
      }
    }
  })

  // The imprint, the privacy notice and the terms live on the marketing site.
  // The frontend server redirects their paths there before the router sees
  // them (internal/frontendserver), so a route here would be dead code.
  it('has no route for the legal pages, they live on the marketing site', () => {
    const legal = ['imprint', 'impressum', 'privacy', 'datenschutz', 'datenschutzerklaerung']
    const paths = Object.values(routeModules)
      .flat()
      .map((r) => r.path.replace(/^\//, ''))
    for (const page of [...legal, 'terms', 'agb']) {
      expect(paths, page).not.toContain(page)
    }
  })

  it('imports every route module file, and only those', () => {
    const files = Object.keys(import.meta.glob('./routes/*.ts'))
      .filter((p) => !p.endsWith('.test.ts'))
      .map(baseName)
      .sort()
    expect(Object.keys(routeModules).sort()).toEqual(files)
  })
})

describe('navigationEntries', () => {
  it('lists named routes with meta.nav by order', () => {
    const entries = navigationEntries([
      { path: '/b', name: 'b', component: {}, meta: { nav: { labelKey: 'b.nav', order: 20 } } },
      { path: '/x', name: 'x', component: {} },
      { path: '/a', name: 'a', component: {}, meta: { nav: { labelKey: 'a.nav', order: 10 } } },
    ])
    expect(entries.map((e) => e.name)).toEqual(['a', 'b'])
  })
})
