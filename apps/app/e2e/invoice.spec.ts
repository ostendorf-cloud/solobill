// SPDX-License-Identifier: Elastic-2.0

import { readFile } from 'node:fs/promises'
import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'
import type { Page } from '@playwright/test'

/** Opens a page of the business through the sidebar, which a phone hides behind a button. */
async function navigate(page: Page, name: string) {
  if (page.viewportSize()!.width < 768) await page.getByRole('button', { name: 'Toggle the sidebar' }).click()
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name }).click()
}

test.use({ allowStatuses: [401, 400] })
// The long path checks every view with axe in both color modes.
test.describe.configure({ timeout: 90_000 })

test('from a new business to the PDF of an issued invoice', async ({ page }) => {
  await page.goto('/en-US/')
  await expect(page).toHaveURL(/\/en-US\/sign-in$/)
  await expectAccessible(page)
  await page.getByRole('link', { name: 'Sign in' }).click()

  await expect(page.getByRole('heading', { level: 1, name: 'Your businesses' })).toBeVisible()
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Create business' }).click()
  await page.getByRole('textbox', { name: 'Legal name' }).fill('Erika Muster IT')
  await page.getByRole('combobox', { name: 'VAT regime' }).selectOption('standard')
  await page.getByLabel('Applies from').fill('2026-01-01')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Create business' }).click()

  await expect(page.getByRole('heading', { level: 1, name: 'Invoices' })).toBeVisible()
  await expectAccessible(page)
  await navigate(page, 'Customers')
  await expect(page.getByText('No customers yet')).toBeVisible()
  await page.getByRole('link', { name: 'Create customer' }).first().click()
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill('Beispiel GmbH')
  await page.getByRole('textbox', { name: 'City' }).fill('Hamburg')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Create customer' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Beispiel GmbH' })).toBeVisible()

  await navigate(page, 'Invoices')
  await page.getByRole('link', { name: 'New invoice' }).first().click()
  await page.getByRole('combobox', { name: 'Customer', exact: true }).selectOption({ label: 'Beispiel GmbH' })
  await page.getByRole('textbox', { name: 'Description' }).fill('Consulting')
  await page.getByRole('textbox', { name: 'Quantity' }).fill('2.5')
  await page.getByRole('textbox', { name: 'Unit price (EUR)' }).fill('90')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Save draft' }).click()

  await expect(page.getByRole('heading', { level: 1, name: 'Draft invoice' })).toBeVisible()
  await expect(page.getByRole('main')).toContainText('€267.75')
  await expectAccessible(page)

  // Issuing names what the invoice and the business still lack.
  await page.getByRole('button', { name: 'Issue invoice' }).click()
  await expectAccessible(page)
  await page.getByRole('alertdialog').getByRole('button', { name: 'Issue invoice' }).click()
  const alert = page.getByRole('alert').filter({ hasText: 'cannot be issued yet' })
  await expect(alert).toContainText('Your business: Tax number is missing.')
  await expect(alert).toContainText('Service period is missing.')
  await expectAccessible(page)
  await alert.getByRole('link', { name: 'Change it in the business settings' }).click()
  await page.getByRole('textbox', { name: 'Tax number' }).fill('12/345/67890')
  await page.getByRole('button', { name: 'Save business data' }).click()
  await expect(page.getByText('Business data saved')).toBeVisible()

  await navigate(page, 'Invoices')
  await page.getByRole('link', { name: /Draft without number/ }).click()
  await page.getByLabel('Service date from').fill('2026-03-01')

  // The preview saves the unsaved change first.
  const preview = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Preview PDF' }).click()
  expect((await preview).suggestedFilename()).toBe('entwurf.pdf')

  await page.getByRole('button', { name: 'Issue invoice' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Issue invoice' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Invoice RE-20260001' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Save draft' })).toHaveCount(0)
  await expectAccessible(page)

  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download PDF' }).click()
  const file = await download
  expect(file.suggestedFilename()).toBe('RE-20260001.pdf')
  expect(await readFile(await file.path(), 'utf8')).toMatch(/^%PDF/)
})

test('German input is read as German and unsaved input is not lost silently', async ({
  page,
  context,
  request,
}) => {
  const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  await signIn(context)
  await page.goto(`/de-DE/businesses/${ids.business}/invoices/${ids.invoice}`)
  await expect(page.getByRole('textbox', { name: 'Menge' })).toHaveValue('2,5')
  await page.getByRole('textbox', { name: 'Einzelpreis (EUR)' }).fill('1.5')
  await page.getByRole('button', { name: 'Entwurf speichern' }).click()
  await expect(page.getByRole('textbox', { name: 'Einzelpreis (EUR)' })).toBeFocused()
  await page.getByRole('textbox', { name: 'Einzelpreis (EUR)' }).fill('1.000,50')
  await page.getByRole('link', { name: 'Rechnungen' }).first().click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Abbrechen' }).click()
  await page.getByRole('button', { name: 'Entwurf speichern' }).click()
  await expect(page.getByRole('main')).toContainText('2.976,49 €')
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Entwurf löschen' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Entwurf löschen' }).click()
  await expect(page.getByText('Noch keine Rechnungen')).toBeVisible()
})
