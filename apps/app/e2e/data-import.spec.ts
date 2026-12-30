// SPDX-License-Identifier: Elastic-2.0

import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

let business: string
test.beforeEach(async ({ page, context, request }) => {
  void page
  business = (await (await request.post(`${apiOrigin}/__mock/seed`)).json()).business
  await signIn(context)
})

const zip = (name: string) => ({ name, mimeType: 'application/zip', buffer: Buffer.from('PK') })

test('a ZIP is checked, corrected and imported', async ({ page }) => {
  await page.goto(`/en-US/businesses/${business}/settings?tab=import`)
  await expect(page.getByRole('main')).toContainText('Nothing imported yet')
  const run = page.getByRole('button', { name: 'Import', exact: true })
  await expect(run).toBeDisabled()
  await expectAccessible(page)

  await page.getByLabel('ZIP file').setInputFiles(zip('errors.zip'))
  await page.getByRole('button', { name: 'Check file' }).click()
  await expect(page.getByRole('main')).toContainText('1 error stands against the import.')
  await expect(page.getByRole('main')).toContainText('invoices.csv, row 3, column gross')
  await expect(page.getByRole('main')).toContainText('No row names this file: old.pdf')
  await expect(run).toBeDisabled()
  await expectAccessible(page)

  // Another file needs its own check.
  await page.getByLabel('ZIP file').setInputFiles(zip('books.zip'))
  await expect(page.getByRole('main')).not.toContainText('Check result')
  await page.getByRole('button', { name: 'Check file' }).click()
  await expect(page.getByRole('main')).toContainText('No errors. You can import this file.')
  await expect(
    page.getByRole('main').getByRole('listitem').filter({ hasText: 'Other income' }),
  ).toContainText('€119.00')
  await run.click()
  const confirm = page.getByRole('alertdialog')
  await expect(confirm).toContainText('can never be changed')
  await expectAccessible(page)
  await confirm.getByRole('button', { name: 'Import', exact: true }).click()
  await expect(page.getByRole('list', { name: 'Imports' })).toContainText('books.zip')
  await expectAccessible(page)
})

test('a member sees only what was imported', async ({ page, request }) => {
  await request.post(`${apiOrigin}/__mock/role?role=member`)
  await page.goto(`/de-DE/businesses/${business}/settings?tab=import`)
  await expect(page.getByRole('main')).toContainText('Nur ein Inhaber des Unternehmens kann importieren.')
  await expect(page.getByRole('button', { name: 'Datei prüfen' })).toHaveCount(0)
  await expectAccessible(page)
})

test('filed figures are entered, and a close with a difference needs a note', async ({ page }) => {
  await page.goto(`/en-US/businesses/${business}/tax-years/2025`)
  await expect(page.getByRole('main')).toContainText('No filed figures entered.')
  await page.getByRole('button', { name: 'Enter filed figures' }).click()
  await page.getByRole('textbox', { name: /Sum of income/ }).fill('12,00 and more')
  await page.getByRole('button', { name: 'Save filed figures' }).click()
  await page.getByRole('textbox', { name: /Sum of income/ }).fill('90.00')
  await page.getByRole('button', { name: 'Add another Kennzahl' }).click()
  await page.getByRole('textbox', { name: 'Kennzahl', exact: true }).fill('999')
  await page.getByRole('textbox', { name: 'Filed amount' }).fill('1.00')
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Save filed figures' }).click()
  await expect(page.getByRole('main')).toContainText('The filed figures differ from those of Solobill.')
  await expectAccessible(page)

  await page.getByRole('button', { name: 'Close 2025' }).click()
  const close = page.getByRole('dialog')
  await expect(close).toContainText('Say in the note why they differ.')
  await close.getByRole('button', { name: 'Close 2025' }).click()
  await expect(close.getByRole('textbox', { name: 'Note' })).toBeFocused()
  await close.getByRole('textbox', { name: 'Note' }).fill('A receipt was added after filing')
  await close.getByRole('button', { name: 'Close 2025' }).click()
  await expect(page.getByRole('main')).toContainText('Differed from the filed figures:')
  await expect(page.getByRole('button', { name: /filed figures/ })).toHaveCount(0)
  await expectAccessible(page)
})

for (const kind of ['invoices', 'quotes']) {
  test('review a PDF from ' + kind + ' and cancel without saving', async ({ page }) => {
    let saves = 0
    await page.route('**/data-imports/pdfs/*', async (route) => {
      if (route.request().url().endsWith('/preview')) {
        await route.fulfill({
          json: {
            documents: [
              {
                id: 'a'.repeat(64),
                kind: kind === 'quotes' ? 'quote' : 'invoice',
                fields: {
                  number: 'OLD-1',
                  issue_date: '2025-03-04',
                  valid_until: '2025-03-05',
                  gross: '100',
                  net_0: '100',
                  status: 'open',
                },
                customer: { name: 'Example' },
                confirmed: false,
                payments: [],
                sources: {},
                warnings: [],
              },
            ],
          },
        })
      } else {
        saves++
        await route.abort()
      }
    })
    await page.goto(`/en-US/businesses/${business}/${kind}`)
    await page.getByRole('link', { name: 'Import PDFs' }).click()
    await page
      .getByLabel('Original PDFs')
      .setInputFiles({ name: 'old.pdf', mimeType: 'application/pdf', buffer: await page.pdf() })
    await page.getByRole('button', { name: 'Review documents' }).press('Enter')
    const number = page.getByLabel('Document number')
    await number.clear()
    await page.getByRole('button', { name: 'Confirm document' }).click()
    await expect(number).toHaveAttribute('aria-invalid', 'true')
    await expect(number).toBeFocused()
    await number.fill('OLD-2')
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Confirm document' }).click()
    await page.getByRole('button', { name: /OLD-2/ }).click()
    await expect(page.getByLabel('Document number')).toHaveValue('OLD-2')
    await page.getByRole('link', { name: 'Cancel' }).click()
    await expect(page).toHaveURL(new RegExp('/' + kind + '$'))
    expect(saves).toBe(0)
  })
}
