// SPDX-License-Identifier: Elastic-2.0

import { randomUUID } from 'node:crypto'
import { expect, type Page } from '@playwright/test'
import { test } from './fixture.ts'

const email = 'user@example.com'
const providerPaths = [
  '/v1/sessions/oidc/start',
  '/local-provider/authorize',
  '/v1/oidc/oidc/callback',
  '/account/return',
  '/account/return/',
  '/v1/oidc/results',
]

function observe(page: Page) {
  const requests: string[] = []
  const redirects: string[] = []
  const navigation: string[] = []
  page.on('request', (req) => requests.push(new URL(req.url()).pathname))
  page.on('response', (res) => {
    const path = new URL(res.url()).pathname
    if (res.request().isNavigationRequest() && providerPaths.includes(path))
      navigation.push(path + ' ' + res.status())
    if (res.status() === 301)
      redirects.push(path + ' -> ' + new URL(res.headers().location!, res.url()).pathname)
  })
  return { requests, redirects, navigation }
}

async function account(page: Page, suffix = '') {
  await page.goto('/en-US/account' + suffix)
  await expect(page.getByRole('heading', { name: 'Your account', exact: true })).toBeVisible()
  await expect(page.getByRole('main').getByText(email, { exact: true })).toBeVisible()
}

async function session(page: Page) {
  const landing = page.getByRole('heading', { name: 'Your businesses' })
  await test.step('Reach Your businesses and keep the session on reload', async () => {
    await expect(landing).toBeVisible()
    await page.reload()
    await expect(landing).toBeVisible()
  })
  await test.step('Open the account directly and verify the identity', () => account(page))
  await test.step('Sign out and reopen the protected link', async () => {
    await page.goto('/en-US/')
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(/\/en-US\/sign-in\/?$/)
    await page.goto('/en-US/account')
    await expect(page).toHaveURL(/\/en-US\/sign-in\/?$/)
    await expect(page.getByRole('button', { name: 'Sign in with Example ID' })).toBeVisible()
  })
}

test('provider and password sign-in through the built images', async ({ fresh }) => {
  const context = await fresh()
  const page = await context.newPage()
  const seen = observe(page)
  const provider = page.getByRole('button', { name: 'Sign in with Example ID' })
  await page.goto('/en-US/sign-in')
  await provider.click()
  await test.step('Callback 303, /account/return 301, /account/return/ 200', async () => {
    await expect
      .poll(() => seen.navigation.slice(-3))
      .toEqual(['/v1/oidc/oidc/callback 303', '/account/return 301', '/account/return/ 200'])
    expect(seen.redirects).toContain('/account/return -> /account/return/')
  })
  await session(page)
  expect(seen.requests.filter((path) => providerPaths.includes(path))).toEqual(providerPaths)

  // Setting a password ends the session, so use a separate login after testing explicit sign-out.
  const password = randomUUID()
  await test.step('Set a password in a new provider session', async () => {
    await provider.click()
    await expect(page.getByRole('heading', { name: 'Your businesses' })).toBeVisible()
    await account(page, '/')
    await page.getByRole('button', { name: 'Password', exact: true }).click()
    await page.getByRole('button', { name: 'Set password', exact: true }).click()
    const dialog = page.getByRole('dialog').last()
    await dialog.getByLabel(/^New password/).fill(password)
    await dialog.getByRole('button', { name: 'Set password', exact: true }).click()
    await expect(page).toHaveURL(/\/en-US\/sign-in\/?$/)
  })
  await context.close()

  const clean = await fresh()
  const login = await clean.newPage()
  const passwordFlow = observe(login)
  await test.step('Sign in with email and password in a clean browser context', async () => {
    await login.goto('/en-US/sign-in')
    await login.getByLabel('Email', { exact: true }).fill(email)
    await login.getByLabel('Password', { exact: true }).fill(password)
    await login.getByRole('button', { name: 'Sign in with password', exact: true }).click()
  })
  await session(login)
  expect(passwordFlow.requests.filter((path) => providerPaths.includes(path))).toEqual([])
})

test('the web image redirects account links with and without a slash', async ({ fresh }) => {
  for (const suffix of ['', '/']) {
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
