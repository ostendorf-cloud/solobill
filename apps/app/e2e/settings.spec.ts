// SPDX-License-Identifier: Elastic-2.0

import { secureApp } from './https.ts'
import { expectVersion } from './version.ts'
import type { Page } from '@playwright/test'
import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'

test.describe('settings and roles', () => {
  test.use({ allowStatuses: [401, 404] })

  let ids: { business: string; customer: string; invoice: string }
  test.beforeEach(async ({ page, context, request }) => {
    void page
    ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
    await signIn(context)
  })

  test('queues a second edit behind a slow reply and retries a refusal', async ({ page }) => {
    const gate = Promise.withResolvers<boolean>()
    const writes: string[] = []
    await page.route('**/v1/businesses/' + ids.business, async (route) => {
      const req = route.request()
      if (req.method() !== 'PUT') return route.continue()
      writes.push(req.postDataJSON().legal_name)
      if (writes.length === 1) await gate.promise
      if (writes.length === 2)
        return route.fulfill({
          status: 404,
          contentType: 'application/problem+json',
          json: { status: 404, code: 'not_found', detail: 'Not found' },
        })
      return route.continue()
    })
    await page.goto(`/en-US/businesses/${ids.business}/settings?tab=business`)
    const name = page.getByLabel('Legal name')
    await name.fill('First')
    expect(writes).toEqual([])
    await name.blur()
    await expect.poll(() => writes).toEqual(['First'])
    await name.fill('Second')
    await name.blur()
    expect(writes).toEqual(['First'])
    gate.resolve(true)
    const retry = page.getByRole('button', { name: 'Try again' })
    await expect(retry).toBeVisible()
    await expect(name).toHaveValue('Second')
    await retry.click()
    await expect(page.getByText('Business data saved').first()).toBeVisible()
    expect(writes).toEqual(['First', 'Second', 'Second'])
    await page.reload()
    await expect(name).toHaveValue('Second')
  })

  test('only the creator sees the one-time token', async ({ page, request }) => {
    const scope = 'business-draft:' + ids.business
    const metadata = {
      id: crypto.randomUUID(),
      scope,
      name: 'Casecount',
      created_at: '2026-03-01T10:00:00Z',
      updated_at: '2026-03-01T10:00:00Z',
    }
    let active = false
    await page.route('**/v1/accounts/current/api-keys**', async (route) => {
      const req = route.request()
      if (req.method() === 'POST') {
        expect(req.postDataJSON()).toEqual({ scope, name: 'Casecount' })
        active = true
        return route.fulfill({ status: 201, json: { key: metadata, secret: 'demo value' } })
      }
      if (req.method() === 'DELETE') {
        expect(req.url()).toContain(metadata.id)
        active = false
        return route.fulfill({ status: 204 })
      }
      return route.fulfill({
        json: {
          items: [
            ...(active ? [metadata] : []),
            {
              ...metadata,
              id: crypto.randomUUID(),
              name: 'Elsewhere',
              scope: 'quote-handover:' + crypto.randomUUID(),
            },
          ],
          next_cursor: '',
        },
      })
    })
    const path = `/en-US/businesses/${ids.business}/settings?tab=handover`
    await page.goto(path)
    await expect(page.getByText('No tokens yet')).toBeVisible()
    await expect(page.getByText('Elsewhere')).toHaveCount(0)
    const create = page.getByRole('button', { name: 'Create token' })
    await create.press('Enter')
    // The panel covers a phone, so only a wide screen has a place beside it.
    if (page.viewportSize()!.width > 640) {
      await page.mouse.click(1, 1)
      await expect(page.getByRole('dialog')).toHaveCount(0)
      await create.press('Enter')
    }
    await expect(page.getByRole('radio', { name: /Read and create drafts/ })).toBeChecked()
    await page.getByLabel('Name', { exact: true }).fill('Casecount')
    await expectAccessible(page)
    await page.getByRole('dialog').getByRole('button', { name: 'Create token' }).click()
    await expect(page.getByText('demo value')).toBeVisible()
    await page.mouse.click(1, 1)
    await page.evaluate(() =>
      Object.defineProperty(navigator, 'clipboard', {
        value: { writeText: () => Promise.reject(new Error('denied')) },
      }),
    )
    await page.getByRole('button', { name: 'Copy token' }).click()
    await expect(page.getByText('Select the token and copy it manually.')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByText('demo value')).toHaveCount(0)
    await page.reload()
    await expect(page.getByText('demo value')).toHaveCount(0)
    await page.getByRole('button', { name: /Casecount/ }).click()
    await page.getByRole('button', { name: 'Revoke', exact: true }).click()
    await expectAccessible(page)
    await page.getByRole('alertdialog').getByRole('button', { name: 'Revoke' }).click()
    await expect(page.getByText('No tokens yet')).toBeVisible()
    await request.post(`${apiOrigin}/__mock/role?role=read_only`)
    await page.reload()
    await expect(page.getByRole('link', { name: 'API tokens' })).toHaveCount(0)
  })

  test('searches eleven handover keys within the current business', async ({ page }) => {
    const items = Array.from({ length: 12 }, (_, i) => ({
      id: crypto.randomUUID(),
      expires_at: i === 0 ? '2024-01-01T10:00:00Z' : undefined,
      last_used_at: [undefined, '2027-01-02T23:12:00Z', '2027-01-02T22:59:00Z', '2027-01-01T22:59:00Z'][i],
      scope:
        ['quote-handover', 'business-read', 'business-draft', 'business-full'][i % 4] +
        ':' +
        (i === 11 ? crypto.randomUUID() : ids.business),
      name: i === 11 ? 'Other business' : 'Office ' + i,
      created_at: '2026-03-01T10:00:00Z',
    }))
    await page.route('**/v1/accounts/current/api-keys**', (route) =>
      route.fulfill({ json: { items, next_cursor: '' } }),
    )
    // In Berlin the third of January has begun.
    await page.clock.setFixedTime('2027-01-02T23:30:00Z')
    await page.goto(`/en-US/businesses/${ids.business}/settings?tab=handover`)
    const revoke = page.getByRole('button', { name: /Office / })
    await expect(revoke).toHaveCount(11)
    await expect(revoke.first()).toContainText(
      'Read customers and create quote drafts · never used · expired',
    )
    await expect(revoke.nth(1)).toContainText('Read only · last used today, 12:12 AM')
    await expect(revoke.nth(2)).toContainText('Read and create drafts · last used yesterday')
    await expect(revoke.nth(3)).toContainText('Full access · last used on 01/01/2027')
    const search = page.getByLabel('Search tokens by name')
    await search.fill('office 10')
    await expect(revoke).toHaveCount(1)
    await expect(revoke).toHaveAccessibleName(/Office 10/)
    await expect(page).toHaveURL((url) => url.searchParams.get('keyName') === 'office 10')
    await page.reload()
    await expect(search).toHaveValue('office 10')
    await expect(revoke).toHaveCount(1)
    await expect(revoke).toHaveAccessibleName(/Office 10/)
    await search.fill('Other business')
    await expect(page.getByText('No matching tokens.')).toBeVisible()
    await expect(revoke).toHaveCount(0)
    await search.clear()
    await expect(page).toHaveURL(/settings\?tab=tokens$/)
    await expect(revoke).toHaveCount(11)
  })

  test.describe('token confirmation', () => {
    test.use({ allowStatuses: [401, 403, 404] })
    for (const method of ['provider', 'passkey', 'password']) {
      test('confirms with ' + method, async ({ page: original, request, baseURL }) => {
        async function check(page: Page) {
          if (method === 'provider') {
            await page.goto('/en-US/sign-in')
            await page.getByRole('button', { name: 'Sign in with Example ID' }).click()
            await expect(page.getByRole('heading', { name: 'Your businesses' })).toBeVisible()
          }

          await request.post(
            apiOrigin + '/__mock/account?password' + (method === 'passkey' ? '&passkey&totp' : ''),
          )
          let successes = 0
          let attempts = 0
          let expiry = ''
          await page.route('**/v1/accounts/current/api-keys**', (route) => {
            const req = route.request()
            if (req.method() === 'GET') return route.fulfill({ json: { items: [], next_cursor: '' } })
            const body = req.postDataJSON()
            attempts++
            expect(body.name).toBe('Monthly')
            expect(body.scope).toBe('business-draft:' + ids.business)
            expiry ||= body.expires_at
            expect(body.expires_at).toBeTruthy()
            expect(body.expires_at).toBe(expiry)
            if (!body.challenge && !body.current_password)
              return route.fulfill({
                status: 403,
                contentType: 'application/problem+json',
                json: { status: 403, detail: 'Forbidden', code: 'fresh_authentication_required' },
              })
            if (method === 'passkey' && !body.totp_code)
              return route.fulfill({
                status: 401,
                contentType: 'application/problem+json',
                json: { status: 401, detail: 'Unauthorized', code: 'unauthorized' },
              })
            successes++
            return route.fulfill({ status: 201, json: { secret: 'demo value' } })
          })
          await page.addInitScript(() => {
            Object.defineProperty(navigator.credentials, 'get', {
              value: async () =>
                Object.create(PublicKeyCredential.prototype, { toJSON: { value: () => ({ id: 'AQID' }) } }),
            })
          })
          await page.goto('/en-US/businesses/' + ids.business + '/settings?tab=tokens')
          await page.getByRole('button', { name: 'Create token' }).click()
          const form = page.getByRole('dialog').first()
          await form.getByLabel('Name', { exact: true }).fill('Monthly')
          await form.getByText('Read and create drafts').click()
          await form.getByRole('combobox').selectOption('30')
          const submit = form.getByRole('button', { name: 'Create token' })
          await submit.click()
          const confirm = page.getByRole('dialog').last()
          await expect(confirm.getByText('Sign in with Example ID')).toBeVisible()
          await expect(confirm.getByText('Confirm with passkey')).toHaveCount(method === 'passkey' ? 1 : 0)
          if (method === 'password') {
            await page.keyboard.press('Escape')
            await expect(form.getByLabel('Name', { exact: true })).toHaveValue('Monthly')
            await submit.click()
            await expect(confirm.getByText('Confirm with password')).toBeVisible()
            await page.mouse.click(1, 1)
            await expect(page.getByText('Confirm with password')).toHaveCount(0)
            await expect(form.getByLabel('Name', { exact: true })).toHaveValue('Monthly')
            await submit.click()
            await confirm.getByText('Confirm with password').click()
            const password = confirm.getByLabel('Current password')
            await password.fill('correct horse battery')
            await password.press('Enter')
          } else if (method === 'passkey') {
            await confirm.getByText('Confirm with passkey').click()
            const code = confirm.getByLabel('Code from the authenticator app')
            await code.fill('123456')
            await code.press('Enter')
          } else await confirm.getByText('Sign in with Example ID').click()
          await expect(page.getByText('demo value')).toBeVisible()
          expect(page.url()).not.toContain('demo')
          expect(await page.evaluate(() => JSON.stringify(sessionStorage))).not.toContain('demo value')
          await page.reload()
          await expect(page.getByText('No tokens yet')).toBeVisible()
          expect(successes).toBe(1)
          expect(attempts).toBe({ provider: 2, passkey: 3, password: 4 }[method])
        }
        if (method === 'provider') await secureApp(baseURL!, check)
        else await check(original)
      })
    }
  })
  for (const configured of [false, true]) {
    const scenario = configured ? 'through refusal and retry' : 'until first setup finishes'
    test('an explicit relay change keeps its password ' + scenario, async ({ page }) => {
      const gate = Promise.withResolvers<boolean>()
      const writes: string[] = []
      const relay = {
        enabled: true,
        configured,
        host: 'smtp.example.org',
        port: 587,
        encryption: 'starttls',
        sender: 'shop@example.org',
        username: 'shop',
        sender_name: 'Shop',
        reply_to: '',
        bcc: '',
      }
      await page.route('**/mail-settings', async (route) => {
        if (route.request().method() === 'PUT') {
          const { password, ...next } = route.request().postDataJSON()
          expect(password === 'demo').toBe(true)
          expect(next.host).toBe('studio.example.org')
          writes.push(next.username)
          if (writes.length === 1) await gate.promise
          if (configured && writes.length === 1) {
            return route.fulfill({
              status: 404,
              contentType: 'application/problem+json',
              json: { status: 404, code: 'not_found', detail: 'Not found' },
            })
          }
          Object.assign(relay, next, { configured: true })
        }
        return route.fulfill({ json: relay })
      })
      await page.route('**/mail-templates/**', (route) =>
        route.fulfill({ json: { subject: 'Invoice', body: 'Hello' } }),
      )
      await page.goto('/en-US/businesses/' + ids.business + '/settings?tab=mail')
      const password = page.getByLabel('SMTP password')
      await password.fill('demo')
      await password.blur()
      await page.getByLabel('SMTP host').fill('studio.example.org')
      const username = page.getByLabel('Username')
      await username.fill('studio')
      await username.blur()
      expect(writes).toEqual([])
      await page.getByRole('button', { name: 'Save relay' }).click()
      await expect.poll(() => writes.length).toBe(1)
      await expect(username).toBeDisabled()
      await expect(password).toBeDisabled()
      gate.resolve(true)
      const retry = page.getByRole('button', { name: 'Try again' })
      if (configured) {
        await expect(retry).toBeVisible()
        await expect(password).toHaveValue('demo')
        await retry.click()
      }
      await expect(password).toHaveValue('')
      await expect(retry).toHaveCount(0)
      expect(writes).toEqual(configured ? ['studio', 'studio'] : ['studio'])
      await expect(page.getByText('Saved.', { exact: true })).toBeVisible()
      if (page.viewportSize()!.width < 768)
        await page.getByRole('button', { name: 'Toggle the sidebar' }).click()
      await page
        .getByRole('navigation', { name: 'Main' })
        .getByRole('link', { name: 'Invoices', exact: true })
        .click()
      await expect(page).toHaveURL(/invoices$/)
    })
  }

  test('an owner tests the saved relay without seeing the password', async ({ page }) => {
    await page.route('**/mail-settings', (route) =>
      route.fulfill({
        json: {
          enabled: true,
          configured: true,
          host: 'smtp.example.org',
          port: 587,
          encryption: 'starttls',
          sender: 'shop@example.org',
          username: 'shop',
          sender_name: 'Shop',
          reply_to: '',
          bcc: '',
        },
      }),
    )
    await page.route('**/mail-templates/invoice/de-DE', (route) =>
      route.request().method() === 'PUT'
        ? route.fulfill({
            status: 404,
            contentType: 'application/problem+json',
            json: { status: 404, code: 'not_found', detail: 'Not found' },
          })
        : route.fulfill({ json: { subject: 'Rechnung', body: 'Guten Tag' } }),
    )
    await page.route('**/mail-templates/invoice/en-US', (route) =>
      route.fulfill({ json: { subject: 'Invoice', body: 'Hello' } }),
    )
    await page.route('**/mail-settings/test', (route) =>
      route.fulfill({ json: { state: 'failed', failure: 'authentication' } }),
    )
    await page.goto(`/en-US/businesses/${ids.business}/settings?tab=mail`)
    await expect(page.getByLabel('SMTP password')).toHaveValue('')
    await page.getByRole('button', { name: 'Test saved sender' }).press('Enter')
    await expect(page.getByText(/Check the relay login/)).toBeVisible()
    const subject = page.getByLabel('Subject', { exact: true })
    await subject.fill('Edited')
    await subject.blur()
    await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
    const language = page.getByRole('combobox', { name: 'Language', exact: true })
    await language.selectOption('en-US')
    await expect(subject).toHaveValue('Invoice')
    await language.selectOption('de-DE')
    await expect(subject).toHaveValue('Edited')
    await page.getByRole('link', { name: 'Business data', exact: true }).click()
    const legal = page.getByLabel('Legal name')
    await legal.fill('New company')
    const term = page.getByLabel('Payment term name').first()
    await term.fill('Edited term')
    await page.getByRole('link', { name: 'Outgoing mail', exact: true }).click()
    await expect(subject).toHaveValue('Edited')
    await page.getByRole('link', { name: 'Business data', exact: true }).click()
    await expect(legal).toHaveValue('New company')
    await expect(term).toHaveValue('Edited term')
    await page.getByRole('link', { name: 'Members', exact: true }).click()
    const leave = async () => {
      if (page.viewportSize()!.width < 768)
        await page.getByRole('button', { name: 'Toggle the sidebar' }).click()
      await page
        .getByRole('navigation', { name: 'Main' })
        .getByRole('link', { name: 'Invoices', exact: true })
        .click()
      await expect(page.getByRole('alertdialog')).toHaveCount(1)
    }
    await leave()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('alertdialog')).toHaveCount(0)
    if (page.viewportSize()!.width < 768) await page.keyboard.press('Escape')
    await page.getByRole('link', { name: 'Outgoing mail', exact: true }).click()
    await expect(subject).toHaveValue('Edited')
    await expectAccessible(page)
    await leave()
    await page.getByRole('button', { name: 'Discard changes' }).click()
    await expect(page).toHaveURL(/invoices$/)
  })

  test('mail stays hidden on a draft and readers cannot configure the relay', async ({ page, request }) => {
    await page.goto(`/de-DE/businesses/${ids.business}/invoices/${ids.invoice}`)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await expect(page.getByRole('button', { name: 'E-Mail und Verlauf' })).toHaveCount(0)
    await request.post(`${apiOrigin}/__mock/role?role=read_only`)
    await page.goto(`/de-DE/businesses/${ids.business}/settings`)
    await expect(page.getByRole('link', { name: 'E-Mail-Versand' })).toHaveCount(0)
  })

  test('an owner adds VAT periods, a counter and an invitation', async ({ page }) => {
    await page.goto(`/en-US/businesses/${ids.business}/settings?tab=business`)
    await expect(page.getByRole('textbox', { name: 'Legal name' })).toHaveValue('Erika Muster IT')
    await expectAccessible(page)

    await page.getByRole('button', { name: 'Replace entry' }).click()
    await page
      .getByRole('dialog')
      .getByRole('combobox', { name: 'VAT regime' })
      .selectOption('kleinunternehmer')
    await expectAccessible(page)
    await page.getByRole('dialog').getByRole('button', { name: 'Replace entry' }).click()
    await expect(page.getByRole('listitem').filter({ hasText: 'Replaced' })).toBeVisible()

    await expect(page.getByText('No counter yet')).toBeVisible()
    await page.getByRole('button', { name: 'Enter last number' }).click()
    const lastNumber = page.getByRole('dialog').getByRole('textbox', { name: 'Last number used' })
    await lastNumber.fill('0')
    await page.getByRole('dialog').getByRole('button', { name: 'Save number' }).click()
    await expect(lastNumber).toHaveAttribute('aria-invalid', 'true')
    await expect(lastNumber).toHaveValue('0')
    await lastNumber.fill('9')
    await page.getByRole('dialog').getByRole('button', { name: 'Save number' }).click()
    await expect(page.getByRole('main')).toContainText('Last number: 9')
    await expectAccessible(page)

    await page.getByRole('link', { name: 'Members' }).click()
    await expect(page.getByRole('main')).toContainText(
      'Solobill sends no invitation email. Tell the person to sign in at the provider with this address.',
    )
    await page.getByRole('button', { name: 'Invite person' }).click()
    await page.getByRole('dialog').getByRole('textbox', { name: 'Email' }).fill('max@example.com')
    await page.getByRole('dialog').getByRole('button', { name: 'Invite person' }).click()
    await expect(page.getByRole('listitem').filter({ hasText: 'max@example.com' })).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Revoke invitation max@example.com' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Revoke invitation' }).click()
    await expect(page.getByText('No open invitation')).toBeVisible()

    await page.goto(`/en-US/businesses/${ids.business}/settings?tab=appearance`)
    await expect(page).toHaveURL(/account#appearance$/)
    await expectAccessible(page)
    await page
      .getByRole('main')
      .getByRole('button', { name: /Language/ })
      .click()
    await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
    await expect(page).toHaveURL(/\/de-DE\/account#appearance$/)
  })

  test.describe('a refused number format', () => {
    test.use({ allowStatuses: [400, 401] })

    for (const [locale, label, reason] of [
      ['en-US', 'Quote number format', 'neither may begin with the other'],
      ['de-DE', 'Format der Angebotsnummer', 'keiner darf mit dem anderen'],
    ] as const) {
      test(`is explained at its field in ${locale}`, async ({ page }) => {
        await page.goto(`/${locale}/businesses/${ids.business}/settings?tab=business`)
        const field = page.getByRole('textbox', { name: label })
        await field.fill('RE-{year}{seq}')
        await field.blur()
        await expect(field).toBeFocused()
        await expect(field).toHaveAttribute('aria-invalid', 'true')
        await expect(field).toHaveAccessibleDescription(new RegExp(reason))
        await expect(page.getByRole('main')).not.toContainText(/this draft|diesem Entwurf/)
        await expectAccessible(page)
      })
    }

    for (const [locale, label, reason] of [
      ['en-US', 'Invoice number format', 'Begin with fixed text such as RE-'],
      ['de-DE', 'Format der Rechnungsnummer', 'Beginne mit festem Text wie RE-'],
    ] as const) {
      test(`without fixed text at the start names that rule in ${locale}`, async ({ page }) => {
        await page.goto(`/${locale}/businesses/${ids.business}/settings?tab=business`)
        const field = page.getByRole('textbox', { name: label })
        await field.fill('{year}-{seq:4}')
        await field.blur()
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
    const panel = page.getByRole('dialog')
    await expect(panel.getByRole('button', { name: 'Get PDF' })).toBeVisible()
    await expect(panel.getByRole('link', { name: 'Edit draft' })).toHaveCount(0)
    await expect(panel.getByRole('button', { name: 'Send by email' })).toHaveCount(0)
    await expectAccessible(page)
    await panel.getByRole('button', { name: 'Get PDF' }).click()
    await page.getByRole('menuitem', { name: 'Open the full page' }).click()
    await expect(page.getByRole('button', { name: 'Preview PDF' })).toBeVisible()
    await expect(page.getByRole('textbox')).toHaveCount(0)
    await expectAccessible(page)
    await page.goto(`/en-US/businesses/${ids.business}/customers/${ids.customer}`)
    await expect(page.getByRole('main')).toContainText('Hamburg')
    await expect(page.getByRole('button', { name: 'Archive customer' })).toHaveCount(0)
    await page.goto(`/en-US/businesses/${ids.business}/settings?tab=business`)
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
    await expect(
      page.getByText('has to invite the address erika@example.com. Then sign out. Sign in at the provider'),
    ).toBeVisible()
    await expect(page.getByRole('button', { name: 'Create business' })).toHaveCount(0)
    await expectAccessible(page)
  })
})

test.describe('notifications', () => {
  let business: string

  // The browser of the test has no push service, so the push manager is a stand-in that keeps the
  // subscription across a reload.
  test.beforeEach(async ({ page, context, request }) => {
    void page
    business = (await (await request.post(`${apiOrigin}/__mock/seed`)).json()).business
    await signIn(context)
    await context.grantPermissions(['notifications'])
    await context.addInitScript(() => {
      const current = () => {
        const stored = localStorage.getItem('e2e-push')
        if (!stored) return null
        return {
          options: { applicationServerKey: new Uint8Array(JSON.parse(stored) as number[]).buffer },
          toJSON: () => ({ endpoint: 'https://push.example.com/a', keys: { p256dh: 'p', auth: 'a' } }),
          unsubscribe: async () => localStorage.removeItem('e2e-push') === undefined,
        }
      }
      PushManager.prototype.getSubscription = async () => current() as unknown as PushSubscription
      PushManager.prototype.subscribe = async (options) => {
        const key = options!.applicationServerKey as Uint8Array
        localStorage.setItem('e2e-push', JSON.stringify([...key]))
        return current() as unknown as PushSubscription
      }
      Object.defineProperty(Notification, 'permission', { get: () => 'granted' })
      Notification.requestPermission = async () => 'granted'
    })
  })

  const device = (page: Page) => page.evaluate(() => localStorage.getItem('solobill-push-subscription'))
  const settings = () => `/en-US/businesses/${business}/settings?tab=notifications`

  test('asks for Home Screen installation', async ({ page, request }) => {
    await request.post(`${apiOrigin}/__mock/push`)
    await page.addInitScript(() => {
      Object.defineProperty(navigator, 'standalone', { value: false })
      Reflect.deleteProperty(Navigator.prototype, 'serviceWorker')
    })
    await page.goto(settings())
    await expect(page.getByText(/Home Screen/)).toBeVisible()
  })
  test('old links reveal cards without horizontal overflow', async ({ page, request }) => {
    test.setTimeout(90_000)
    await request.post(`${apiOrigin}/__mock/push`)
    for (const [card, group] of [
      ['notifications', 'general'],
      ['vat', 'business'],
      ['numbers', 'business'],
      ['export', 'data'],
      ['import', 'import'],
      ['accounts', 'accounts'],
      ['members', 'members'],
    ] as const) {
      await page.goto(settings().replace('notifications', card))
      const target = card === 'export' ? 'business-export' : card
      await expect(page).toHaveURL(new RegExp('tab=' + group + (group === card ? '' : '#' + target) + '$'))
      await expect(page.locator('#' + target)).toBeInViewport()
      await expectAccessible(page)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    }
  })
  test('switches on and off for this device', async ({ page, request }) => {
    await request.post(`${apiOrigin}/__mock/push`)
    await page.goto(settings())
    const toggle = page.getByRole('switch', { name: 'Notify me on this device' })
    await expect(toggle).not.toBeChecked()
    await toggle.click()
    await expect(toggle).toBeChecked()
    expect(await device(page)).toContain('en-US')
    await page.reload()
    await expect(toggle).toBeChecked()
    await expectAccessible(page)
    await toggle.click()
    await expect(toggle).not.toBeChecked()
    expect(await device(page)).toBeNull()
  })

  test('keeps this device when a link deletes another account', async ({ page, request }) => {
    await request.post(`${apiOrigin}/__mock/push`)
    await request.post(`${apiOrigin}/__mock/account?otherPending`)
    await page.goto(settings())
    const toggle = page.getByRole('switch', { name: 'Notify me on this device' })
    await toggle.click()
    await expect(toggle).toBeChecked()
    const before = await device(page)
    expect(before).toBeTruthy()
    await page.goto('/account/delete#' + 'A'.repeat(43))
    await expect(page.getByText('other@example.com', { exact: false })).toBeVisible()
    const session = page.waitForResponse('**/v1/sessions/current')
    await page.getByRole('button', { name: 'Delete account for good' }).click()
    expect((await session).status()).toBe(200)
    await page.goto(settings())
    await expect(toggle).toBeChecked()
    expect(await device(page)).toBe(before)
  })

  test('ends on the device with the sign-out', async ({ page, request }) => {
    await request.post(`${apiOrigin}/__mock/push`)
    await page.goto(settings())
    const toggle = page.getByRole('switch', { name: 'Notify me on this device' })
    await toggle.click()
    await expect(toggle).toBeChecked()
    await page.goto('/en-US/')
    const deleted = page.waitForRequest(
      (sent) => sent.method() === 'DELETE' && sent.url().includes('/v1/push/subscriptions/'),
    )
    await page.getByRole('button', { name: 'Sign out' }).click()
    await deleted
    await expect(page).toHaveURL(/sign-in/)
    expect(await device(page)).toBeNull()
  })

  test('has no card without a key of the server', async ({ page }) => {
    await page.goto(settings())
    await expect(page.getByRole('textbox', { name: 'Legal name' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Notifications' })).toHaveCount(0)
  })

  test('has no card for a member', async ({ page, request }) => {
    await request.post(`${apiOrigin}/__mock/push`)
    await request.post(`${apiOrigin}/__mock/role?role=member`)
    await page.goto(settings())
    await expect(page.getByRole('link', { name: 'Business data', exact: true })).toHaveAttribute(
      'aria-current',
      'page',
    )
    await expect(page.getByRole('heading', { name: 'Notifications' })).toHaveCount(0)
  })
})

for (const locale of ['en-US', 'de-DE']) {
  for (const legal of [true, false]) {
    test(`shows one build after the links in ${locale} with legal addresses ${legal}`, async ({ page }) => {
      const german = locale === 'de-DE'
      if (!legal) {
        await page.route('**/config.json', (route) => route.fulfill({ json: {} }))
      }
      await page.goto(`/${locale}/sign-in`)
      const footer = page.getByRole('navigation', { name: german ? 'Rechtliches' : 'Legal' })
      const links = legal
        ? german
          ? ['Impressum (öffnet in neuem Tab)', 'Datenschutz (öffnet in neuem Tab)']
          : ['Imprint (opens in a new tab)', 'Privacy (opens in a new tab)']
        : []
      await expectVersion(footer, german, links)
    })
  }
}

test('owners can reorder terms with the keyboard', async ({ page, context, request }) => {
  const ids = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  await signIn(context)
  await page.goto(`/en-US/businesses/${ids.business}/settings?tab=business`)
  const first = page.getByLabel('Payment term name').first()
  await expect(first).toHaveValue('14 Tage')
  await page.getByRole('button', { name: 'Move down' }).first().press('Enter')
  await expect(first).toHaveValue('Bar')
  await expect(page.getByText('Payment terms saved.').first()).toBeVisible()
  await expectAccessible(page)
})

test.describe('with a list changed elsewhere', () => {
  test.use({ allowStatuses: [401, 409] })
  test('an edit keeps the terms and the draft when another tab changed the list', async ({
    page,
    context,
    request,
  }) => {
    const { business } = await (await request.post(apiOrigin + '/__mock/seed')).json()
    await signIn(context)
    const url = `/en-US/businesses/${business}/settings?tab=business`
    await page.goto(url)
    const names = page.getByLabel('Payment term name')
    await expect(names).toHaveCount(2)

    const other = await context.newPage()
    await other.goto(url)
    await other.getByRole('button', { name: 'Add payment term' }).click()
    const added = other.getByRole('group', { name: 'Add payment term' })
    await added.getByLabel('German text').fill('Zahlbar bis {due_date}.')
    await added.getByLabel('English text').fill('Pay by {due_date}.')
    await other.getByLabel('Payment term name').last().fill('Added elsewhere')
    await other.getByRole('button', { name: 'Save payment terms' }).click()
    await expect(other.getByText('Payment terms saved.')).toBeVisible()

    const writes: { removed_ids?: string[] }[] = []
    page.on('request', (req) => {
      if (req.method() === 'PUT' && req.url().endsWith('/payment-terms')) writes.push(req.postDataJSON())
    })
    await names.first().fill('My draft')
    await names.first().blur()
    const load = page.getByRole('button', { name: 'Load saved terms' })
    await expect(load).toBeVisible()
    await expect(names.first()).toHaveValue('My draft')
    await expectAccessible(page)
    // Further edits stay in the draft and write nothing.
    await names.last().fill('Second draft')
    await names.last().blur()
    await expect(names.last()).toHaveValue('Second draft')
    await other.reload()
    await expect(other.getByLabel('Payment term name')).toHaveCount(3)
    await expect(other.getByLabel('Payment term name').first()).toHaveValue('14 Tage')
    expect(writes).toHaveLength(1)
    expect(writes[0]!.removed_ids).toEqual([])

    await load.click()
    await expect(names).toHaveCount(3)
    await expect(names.last()).toHaveValue('Added elsewhere')
    await expect(load).toHaveCount(0)
    await names.first().fill('My draft')
    await names.first().blur()
    await expect(page.getByText('Payment terms saved.')).toBeVisible()
    await page.reload()
    await expect(names).toHaveCount(3)
    await expect(names.first()).toHaveValue('My draft')
  })
})

test('queued edits after a removal name the removed term once', async ({ page, context, request }) => {
  const { business } = await (await request.post(apiOrigin + '/__mock/seed')).json()
  await signIn(context)
  const removed: number[] = []
  let release = () => {}
  const held = new Promise<void>((resolve) => (release = resolve))
  await page.route('**/payment-terms', async (route) => {
    if (route.request().method() !== 'PUT') return route.fallback()
    removed.push(route.request().postDataJSON().removed_ids.length)
    if (removed.length === 1) await held
    await route.fallback()
  })
  await page.goto(`/en-US/businesses/${business}/settings?tab=business`)
  const names = page.getByLabel('Payment term name')
  await page.getByRole('button', { name: 'Remove term' }).first().click()
  await page.getByRole('alertdialog').getByText('Remove term', { exact: true }).click()
  await expect.poll(() => removed.length).toBe(1)
  await names.first().fill('Edited while removing')
  await names.first().blur()
  release()
  await expect.poll(() => removed).toEqual([1, 0])
  await expect(page.getByText('Payment terms saved.').first()).toBeVisible()
  await page.reload()
  await expect(names).toHaveCount(1)
  await expect(names.first()).toHaveValue('Edited while removing')
})

test('only confirmed removal of a stored term writes the list', async ({ page, context, request }) => {
  const { business } = await (await request.post(apiOrigin + '/__mock/seed')).json()
  await signIn(context)
  let writes = 0
  page.on('request', (req) => {
    if (req.method() === 'PUT' && req.url().endsWith('/payment-terms')) writes++
  })
  await page.goto('/en-US/businesses/' + business + '/settings?tab=business')
  const remove = page.getByRole('button', { name: 'Remove term' })
  await page.getByRole('button', { name: 'Add payment term' }).click()
  await remove.last().click()
  await expect(remove).toHaveCount(2)
  await remove.first().click()
  const dialog = page.getByRole('alertdialog')
  await expect(dialog).toContainText('business default')
  await dialog.getByText('Cancel').click()
  await expect(remove).toHaveCount(2)
  expect(writes).toBe(0)
  await remove.first().click()
  await dialog.getByText('Remove term', { exact: true }).click()
  await expect(page.getByText('Payment terms saved.')).toBeVisible()
  await page.reload()
  await expect(remove).toHaveCount(1)
  expect(writes).toBe(1)
})
