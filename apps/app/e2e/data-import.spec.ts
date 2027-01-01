// SPDX-License-Identifier: Elastic-2.0

import type { Page } from '@playwright/test'
import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

let business: string
test.beforeEach(async ({ page, context, request }) => {
  void page
  business = (await (await request.post(`${apiOrigin}/__mock/seed`)).json()).business
  await signIn(context)
})

/** The import stands beside the quotes, and behind the menu of the invoices. */
async function openImport(page: Page, kind: string, german = false) {
  const name = german ? 'PDFs importieren' : 'Import PDFs'
  if (kind === 'quotes') return page.getByRole('link', { name }).click()
  await page.getByRole('button', { name: german ? 'Weitere Aktionen' : 'More actions' }).click()
  await page.getByRole('menuitem', { name }).click()
}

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
    await openImport(page, kind)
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

for (const german of [false, true]) {
  const locale = german ? 'de-DE' : 'en-US'
  test('save two reviewed documents in ' + locale, async ({ page }) => {
    const documents = ['OLD-1', 'OLD-2'].map((number, i) => ({
      id: String(i).repeat(64),
      kind: 'invoice',
      fields: {
        number,
        issue_date: '2025-03-04',
        gross: '100',
        net_0: '100',
        sequence: String(i + 1),
        sequence_year: '2025',
      },
      customer: { name: 'Example' },
      confirmed: false,
      sources: {},
      warnings: [],
      payments: i ? [] : [{ reference: ' P1 ', date: '2025-03-04', amount: '100', account: 'Bank' }],
    }))
    let saved = false
    let checks = 0
    const choice = german ? 'distinct' : '0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e'
    await page.route(/\/invoices(\?.*)?$/, async (route) => {
      if (!saved || route.request().resourceType() === 'document') return route.continue()
      const response = await route.fetch()
      const json = await response.json()
      json.items = documents.map((d) => ({
        ...json.items[0],
        id: d.id,
        number: d.fields.number,
        issue_date: d.fields.issue_date,
        imported: true,
        state: 'issued',
        gross_cents: 10000,
      }))
      await route.fulfill({ response, json })
    })
    await page.route('**/data-imports/pdfs/*', async (route) => {
      const req = route.request()
      if (req.url().endsWith('/preview')) return route.fulfill({ json: { documents } })
      const form = req.postDataBuffer()!.toString()
      expect(form).toContain('"reference":"P1"')
      expect(form.match(/"confirmed":true/g)).toHaveLength(2)
      if (checks) expect(form).toContain('"replace_income":"' + choice + '"')
      if (req.url().endsWith('/check')) {
        checks++
        return route.fulfill({
          json: {
            tables: [{ table: 'invoices', rows: 2, new: 2, known: 0 }],
            problems: [],
            error_count: checks === 1 ? 1 : 0,
            income_matches:
              checks === 1
                ? [
                    {
                      payment: 'P1',
                      booking_id: '0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e',
                      eligible: true,
                      description: 'Workshop',
                    },
                  ]
                : [],
          },
        })
      }
      expect(checks).toBe(2)
      saved = true
      await route.fulfill({ status: 201, json: { added: 2 } })
    })
    const pdfs = []
    for (const d of documents) {
      await page.setContent(
        '<h1>Invoice ' + d.fields.number + '</h1><p>Example Studio · 2025-03-04 · EUR 100.00</p>',
      )
      pdfs.push({ name: d.fields.number + '.pdf', mimeType: 'application/pdf', buffer: await page.pdf() })
    }
    await page.goto('/' + locale + '/businesses/' + business + '/invoices')
    await openImport(page, 'invoices', german)
    await page.getByLabel(german ? 'Original-PDFs' : 'Original PDFs').setInputFiles(pdfs)
    const button = (name: string) => page.getByRole('button', { name, exact: true })
    await button(german ? 'Dokumente prüfen' : 'Review documents').click()
    for (const d of documents) {
      await expect(page.getByLabel(german ? 'Belegnummer' : 'Document number')).toHaveValue(d.fields.number)
      await button(german ? 'Dokument bestätigen' : 'Confirm document').click()
    }
    const check = button(german ? 'Auswahl prüfen' : 'Check selected documents')
    await check.click()
    await button(german ? 'Andere Zahlung' : 'Reverse matching other income').click()
    await check.click()
    const save = button(german ? 'Dauerhaft importieren' : 'Permanently import')
    await expect(save).toBeVisible()
    await expectAccessible(page)
    await save.click()
    await expect(page).toHaveURL(/\/invoices$/)
    for (const d of documents) await expect(page.getByRole('main')).toContainText(d.fields.number)
  })
}
