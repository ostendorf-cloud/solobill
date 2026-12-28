// SPDX-License-Identifier: Elastic-2.0

import { expect, test, type Page } from '@playwright/test'

const run = 'getting-started/run-solobill/'
const helm = 'getting-started/install-with-helm/'

function adjacent(page: Page, german: boolean) {
  return page.getByRole('navigation', { name: german ? 'Seitennavigation' : 'Page navigation', exact: true })
}

async function checkPage(page: Page, base: string, german: boolean) {
  const section = german ? 'Erste Schritte' : 'Getting started'
  const title = german ? 'Solobill starten' : 'Run Solobill'
  const folder = base + (german ? 'de-DE/' : '')
  await expect(page).toHaveURL(folder + run)
  const sidebar = page.getByRole('navigation', {
    name: german ? 'Dokumentation' : 'Documentation',
    exact: true,
  })
  await expect(sidebar.getByText(section, { exact: true })).toBeVisible()
  await expect(sidebar.getByRole('link', { name: title, exact: true })).toBeVisible()
  const breadcrumb = page.getByRole('navigation', { name: german ? 'Navigationspfad' : 'Breadcrumb' })
  await expect(breadcrumb.getByText(section, { exact: true })).toBeVisible()
  await expect(breadcrumb.getByText(title, { exact: true })).toBeVisible()
  const next = adjacent(page, german).getByRole('link', {
    name: german ? 'Mit Helm installieren' : 'Install with Helm',
  })
  await expect(next).toBeVisible()
  await expect(next).toHaveAttribute('href', new URL(folder + helm).pathname)
}

async function switchLanguage(page: Page, german: boolean) {
  await page.getByRole('button', { name: german ? 'Change language' : 'Sprache wechseln' }).click()
  await page.getByRole('menuitem', { name: german ? 'Deutsch' : 'English' }).click()
}

for (const entry of [run, 'en-US/' + run, 'en-US/' + run.slice(0, -1)]) {
  test(`switch twice from ${entry}`, async ({ page, baseURL }) => {
    // Give the navigation fetch room to finish before the next page mounts, as over a real
    // network, so a handler that reads the previous locale poisons the new cache key reliably.
    await page.route('**/_payload.json*', async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 150))
      await route.continue()
    })
    await page.goto(entry)
    await expect(page).toHaveURL(baseURL! + run)
    await page.waitForFunction(() => {
      const root = document.querySelector('#__nuxt') as Element & {
        __vue_app__?: { $nuxt: { isHydrating: boolean } }
      }
      return root.__vue_app__?.$nuxt.isHydrating === false
    })
    await checkPage(page, baseURL!, false)
    const documents: string[] = []
    page.on('request', (request) => {
      if (request.isNavigationRequest() && request.frame() === page.mainFrame()) documents.push(request.url())
    })
    for (const german of [true, false, true, false]) {
      await switchLanguage(page, german)
      await checkPage(page, baseURL!, german)
      expect(documents).toEqual([])
    }
  })
}

for (const prefix of ['', 'de-DE/', 'en-US/']) {
  test(`follow adjacent links from /${prefix}`, async ({ page, baseURL }) => {
    const german = prefix === 'de-DE/'
    const canonical = german ? prefix : ''
    await page.goto('./' + prefix)
    await checkPage(page, baseURL!, german)
    const footer = page.getByRole('contentinfo')
    for (const name of ['imprint', 'privacy']) {
      await expect(footer.locator(`a[href="https://example.com/${name}"]`)).toBeVisible()
    }
    await adjacent(page, german)
      .getByRole('link', { name: german ? 'Mit Helm installieren' : 'Install with Helm' })
      .click()
    await expect(page).toHaveURL(baseURL! + canonical + helm)
    const previous = adjacent(page, german).getByRole('link', {
      name: german ? 'Solobill starten' : 'Run Solobill',
    })
    await expect(previous).toHaveAttribute('href', new URL(baseURL! + canonical + run).pathname)
    await previous.click()
    await checkPage(page, baseURL!, german)
  })
}

test('English folder entry stays under the mount', async ({ page, baseURL }) => {
  await page.goto('en-US/getting-started/')
  await checkPage(page, baseURL!, false)
})

test('English API entry opens the generated operation', async ({ page, baseURL }) => {
  const operation = 'api/businesses/createbusiness/'
  await page.goto('en-US/' + operation)
  await expect(page).toHaveURL(baseURL! + operation)
  await expect(page.getByRole('heading', { level: 1, name: 'Create a business' })).toBeVisible()
})
