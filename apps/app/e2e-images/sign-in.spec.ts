// SPDX-License-Identifier: Elastic-2.0

import { expect, type Page } from '@playwright/test'
import { test } from './fixture.ts'

function observe(page: Page) {
  const requests: string[] = []
  const redirects: string[] = []
  page.on('request', (req) => requests.push(new URL(req.url()).pathname))
  page.on('response', (res) => {
    if (res.status() === 301) redirects.push(new URL(res.url()).pathname + ' -> ' + res.headers().location)
  })
  return { requests, redirects }
}

test('the web image redirects provider and mail links without losing the handoff', async ({ fresh }) => {
  const context = await fresh()
  const page = await context.newPage()
  const { requests, redirects } = observe(page)
  await page.goto('/en-US/sign-in')
  await page.getByRole('button', { name: 'Sign in with Example ID' }).click()
  const landing = page.getByRole('heading', { name: 'Your businesses' })
  await expect(landing).toBeVisible()
  await page.reload()
  await expect(landing).toBeVisible()
  expect(redirects).toContain('/account/return -> /account/return/')
  expect(
    requests.filter((path) =>
      [
        '/v1/sessions/oidc/start',
        '/local-provider/authorize',
        '/v1/oidc/oidc/callback',
        '/account/return',
        '/account/return/',
        '/v1/oidc/results',
      ].includes(path),
    ),
  ).toEqual([
    '/v1/sessions/oidc/start',
    '/local-provider/authorize',
    '/v1/oidc/oidc/callback',
    '/account/return',
    '/account/return/',
    '/v1/oidc/results',
  ])
  for (const suffix of ['', '/']) {
    await page.goto('/en-US/account' + suffix)
    await expect(page.getByRole('heading', { name: 'Your account', exact: true })).toBeVisible()
    for (const path of ['/account/return', '/account/confirm-email', '/account/delete']) {
      const clean = await fresh()
      const visit = await clean.newPage()
      const seen = observe(visit)
      const response = await visit.goto(path + suffix + (path.endsWith('return') ? '' : '#' + 'A'.repeat(43)))
      expect(response?.status()).toBe(200)
      expect(new URL(response!.url()).pathname).toBe(path + '/')
      expect(seen.redirects.filter((item) => item.startsWith(path + ' '))).toEqual(
        suffix ? [] : [path + ' -> ' + path + '/'],
      )
      if (path.endsWith('return')) {
        await expect(visit.getByRole('button', { name: 'Sign in with Example ID' })).toBeVisible()
      } else {
        await expect(visit).toHaveURL(new RegExp(path + '/$'))
        if (path.endsWith('delete')) {
          await expect(visit.getByRole('heading', { name: 'Delete this account?' })).toBeVisible()
          await expect(
            visit.getByRole('status').filter({ hasText: 'This link no longer works' }),
          ).toBeVisible()
          expect(seen.requests).toContain('/v1/account-deletions/preview')
        } else await expect(visit.getByRole('button', { name: 'Confirm email address' })).toBeVisible()
      }
      expect(
        seen.requests.filter(
          (url) => url.endsWith('/confirm') || url.endsWith('/oidc/results') || url.endsWith('/oidc/start'),
        ),
      ).toEqual([])
      await clean.close()
    }
  }
})
