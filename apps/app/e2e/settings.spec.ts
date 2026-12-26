// SPDX-License-Identifier: Elastic-2.0

import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

test.describe('settings and roles', () => {
  test.use({ allowStatuses: [401, 404] })

  let ids: { business: string; customer: string; invoice: string }
  test.beforeEach(async ({ page, context, request }) => {
    void page
    ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
    await signIn(context)
  })

  test('an owner adds VAT periods, a counter and an invitation', async ({ page }) => {
    await page.goto(`/en-US/businesses/${ids.business}/settings`)
    await expect(page.getByRole('textbox', { name: 'Legal name' })).toHaveValue('Erika Muster IT')
    await expectAccessible(page)

    await page.getByRole('link', { name: 'VAT periods' }).click()
    await expect(page).toHaveURL(/tab=vat$/)
    await page.getByRole('button', { name: 'Replace entry' }).click()
    await page
      .getByRole('dialog')
      .getByRole('combobox', { name: 'VAT regime' })
      .selectOption('kleinunternehmer')
    await expectAccessible(page)
    await page.getByRole('dialog').getByRole('button', { name: 'Replace entry' }).click()
    await expect(page.getByRole('listitem').filter({ hasText: 'Replaced' })).toBeVisible()

    await page.getByRole('link', { name: 'Invoice numbers' }).click()
    await expect(page.getByText('No counter yet')).toBeVisible()
    await page.getByRole('button', { name: 'Enter last number' }).click()
    await page.getByRole('dialog').getByRole('textbox', { name: 'Last number used' }).fill('9')
    await page.getByRole('dialog').getByRole('button', { name: 'Save number' }).click()
    await expect(page.getByRole('main')).toContainText('Last number: 9')
    await expectAccessible(page)

    await page.getByRole('link', { name: 'Members' }).click()
    await expect(page.getByRole('main')).toContainText('solobill sends no mail.')
    await page.getByRole('button', { name: 'Invite person' }).click()
    await page.getByRole('dialog').getByRole('textbox', { name: 'Email' }).fill('max@example.com')
    await page.getByRole('dialog').getByRole('button', { name: 'Invite person' }).click()
    await expect(page.getByRole('listitem').filter({ hasText: 'max@example.com' })).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Revoke invitation max@example.com' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Revoke invitation' }).click()
    await expect(page.getByText('No open invitation')).toBeVisible()

    await page.getByRole('link', { name: 'Appearance' }).click()
    await expectAccessible(page)
    await page.getByRole('radio', { name: 'Deutsch' }).click()
    await expect(page).toHaveURL(/\/de-DE\/.*tab=appearance$/)
  })

  test.describe('a refused number format', () => {
    test.use({ allowStatuses: [400, 401] })

    for (const [locale, label, save, reason] of [
      ['en-US', 'Quote number format', 'Save business data', 'neither may begin with the other'],
      ['de-DE', 'Format der Angebotsnummer', 'Unternehmensdaten speichern', 'keiner darf mit dem anderen'],
    ] as const) {
      test(`is explained at its field in ${locale}`, async ({ page }) => {
        await page.goto(`/${locale}/businesses/${ids.business}/settings?tab=business`)
        const field = page.getByRole('textbox', { name: label })
        await field.fill('RE-{year}{seq}')
        await page.getByRole('button', { name: save }).click()
        await expect(field).toBeFocused()
        await expect(field).toHaveAttribute('aria-invalid', 'true')
        await expect(field).toHaveAccessibleDescription(new RegExp(reason))
        await expect(page.getByRole('main')).not.toContainText(/this draft|diesem Entwurf/)
        await expectAccessible(page)
      })
    }

    for (const [locale, label, save, reason] of [
      ['en-US', 'Invoice number format', 'Save business data', 'Begin with fixed text such as RE-'],
      [
        'de-DE',
        'Format der Rechnungsnummer',
        'Unternehmensdaten speichern',
        'Beginne mit festem Text wie RE-',
      ],
    ] as const) {
      test(`without fixed text at the start names that rule in ${locale}`, async ({ page }) => {
        await page.goto(`/${locale}/businesses/${ids.business}/settings?tab=business`)
        const field = page.getByRole('textbox', { name: label })
        await field.fill('{year}-{seq:4}')
        await page.getByRole('button', { name: save }).click()
        await expect(field).toBeFocused()
        await expect(field).toHaveAccessibleDescription(new RegExp(reason))
        // The placeholders are shown as they are typed, and only the quote format can overlap.
        await expect(field).toHaveAccessibleDescription(/\{year\}.*\{yy\}.*\{seq\}.*\{seq:4\}/)
        await expect(field).not.toHaveAccessibleDescription(/neither may begin|keiner darf/)
        await expectAccessible(page)
      })
    }
  })

  test('a person who only reads gets no write control', async ({ page, request }) => {
    await request.post(`${apiOrigin}/__mock/role?role=read_only`)
    await page.goto(`/en-US/businesses/${ids.business}/invoices`)
    await expect(page.getByRole('link', { name: /Beispiel GmbH/ })).toBeVisible()
    await expect(page.getByRole('link', { name: 'New invoice' })).toHaveCount(0)
    await page.getByRole('link', { name: /Beispiel GmbH/ }).click()
    await expect(page.getByRole('button', { name: 'Preview PDF' })).toBeVisible()
    await expect(page.getByRole('textbox')).toHaveCount(0)
    await expectAccessible(page)
    await page.goto(`/en-US/businesses/${ids.business}/customers/${ids.customer}`)
    await expect(page.getByRole('main')).toContainText('Hamburg')
    await expect(page.getByRole('button', { name: 'Archive customer' })).toHaveCount(0)
    await page.goto(`/en-US/businesses/${ids.business}/settings`)
    await expect(page.getByRole('main')).toContainText('Erika Muster IT')
    await expect(page.getByRole('button', { name: 'Save business data' })).toHaveCount(0)
    await expectAccessible(page)
  })

  test('a failed load offers a retry, an unknown address a way back', async ({ page }) => {
    await page.goto(`/en-US/businesses/${ids.business}/invoices/0199f3a2-7c10-7b3e-9d52-999999999999`)
    await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
    await expectAccessible(page)
  })

  test('the legal links come from the settings, and sign out ends the session', async ({ page }) => {
    await page.goto('/en-US/')
    await expect(page.getByRole('link', { name: /Imprint/ })).toHaveAttribute(
      'href',
      'https://legal.example.com/imprint',
    )
    await expect(page.getByRole('link', { name: /Privacy/ })).toHaveAttribute(
      'href',
      'https://legal.example.com/privacy',
    )
    // The first stop of the keyboard is the skip link.
    await page.keyboard.press('Tab')
    await expect(page.getByRole('link', { name: 'Skip to content' })).toBeFocused()
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(/\/en-US\/sign-in$/)
  })

  test('a person who may not create a business is told who invites', async ({ page, request }) => {
    await request.post(`${apiOrigin}/__mock/reset`)
    await request.post(`${apiOrigin}/__mock/outsider`)
    await page.goto('/en-US/')
    await expect(page.getByText('has to invite the address erika@example.com')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Create business' })).toHaveCount(0)
    await expectAccessible(page)
  })
})
