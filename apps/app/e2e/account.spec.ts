// SPDX-License-Identifier: Elastic-2.0

import type { Page } from '@playwright/test'
import { apiOrigin, expect, expectAccessible, signIn, test } from './fixtures.ts'
import { secureApp } from './https.ts'

async function confirmPassword(page: Page, locale: string) {
  const dialog = page.getByRole('dialog').last()
  await dialog
    .getByRole('button', { name: locale === 'en-US' ? 'Confirm with password' : 'Mit Passwort bestätigen' })
    .click()
  const password = dialog.locator('input[type=password]')
  await password.fill('correct horse battery')
  await password.press('Enter')
}

const texts = {
  'en-US': {
    signIn: /^Sign in with Example ID$/,
    signInTitle: 'Sign in',
    businesses: 'Your businesses',
    account: 'Your account',
    passwordSignIn: 'Sign in with password',
    email: 'Email',
    password: 'Password',
    currentPassword: 'Current password',
    otp: 'Code from the authenticator app',
    complete: 'Finish sign-in',
    name: 'Display name',
    saveName: 'Save name',
    clearName: 'Remove name',
    download: 'Download account data',
    remove: 'Delete account',
    lastOwner: 'Make one of them an owner',
    refused: 'The provider refused the sign-in',
    uninvited: 'invite your email address. Then sign in at the provider',
    setUp: 'Set up authenticator app',
    switchOn: 'Switch on authenticator app',
    codes: 'Recovery code',
    close: 'Close',
    left: 'Recovery codes left: 10',
    verify: 'Confirm that it is you',
    done: 'Your account is closed.',
  },
  'de-DE': {
    signIn: /^Mit Example ID anmelden$/,
    signInTitle: 'Anmelden',
    businesses: 'Deine Unternehmen',
    account: 'Dein Konto',
    passwordSignIn: 'Mit Passwort anmelden',
    email: 'E-Mail',
    password: 'Passwort',
    currentPassword: 'Aktuelles Passwort',
    otp: 'Code aus der Authenticator-App',
    complete: 'Anmeldung abschließen',
    name: 'Anzeigename',
    saveName: 'Name speichern',
    clearName: 'Name entfernen',
    download: 'Kontodaten herunterladen',
    remove: 'Konto löschen',
    lastOwner: 'Mache zuerst unter Einstellungen',
    refused: 'Der Anbieter hat die Anmeldung abgelehnt',
    uninvited: 'deine E-Mail-Adresse einzuladen. Melde dich dann mit dieser Adresse beim Anbieter an.',
    setUp: 'Authenticator-App einrichten',
    switchOn: 'Authenticator-App einschalten',
    codes: 'Ersatzcode',
    close: 'Schließen',
    left: 'Übrige Ersatzcodes: 10',
    verify: 'Bestätige, dass du es bist',
    done: 'Dein Konto ist geschlossen.',
  },
} as const

const button = (page: Page, name: string | RegExp) =>
  page.getByRole('button', typeof name === 'string' ? { name, exact: true } : { name })
const heading = (page: Page, name: string) => page.getByRole('heading', { name, level: 1, exact: true })

async function enterCode(page: Page, label: string) {
  await page.getByLabel(label, { exact: true }).first().click()
  await page.keyboard.type('123456')
}

for (const locale of ['en-US', 'de-DE'] as const) {
  const text = texts[locale]

  test.describe(`the account in ${locale}`, () => {
    test.use({ allowStatuses: [401, 403, 409] })

    test('starts with the provider and ends with the sign-out', async ({ page }) => {
      await page.goto(`/${locale}/`)
      await expect(page).toHaveURL(new RegExp(`/${locale}/sign-in$`))
      await expect(button(page, text.signIn)).toBeVisible()
      await expect(heading(page, text.signInTitle)).toBeVisible()
      for (const colorScheme of ['light', 'dark'] as const) {
        await page.emulateMedia({ colorScheme })
        await expect
          .poll(() =>
            button(page, text.signIn)
              .locator('img')
              .evaluate((image: HTMLImageElement) => image.naturalWidth),
          )
          .toBeGreaterThan(0)
      }
      await expectAccessible(page)
      await button(page, text.signIn).click()
      await expect(heading(page, text.businesses)).toBeVisible()
      await page.reload()
      await expect(heading(page, text.businesses)).toBeVisible()
    })

    test('says why the provider did not let somebody in', async ({ page, request }) => {
      for (const [answer, reason] of [
        ['refused', text.refused],
        ['uninvited', text.uninvited],
      ] as const) {
        await request.post(`${apiOrigin}/__mock/account?provider=${answer}`)
        await page.goto(`/${locale}/sign-in`)
        await button(page, text.signIn).click()
        await expect(page.getByRole('status').filter({ hasText: reason })).toBeVisible()
      }
    })

    test('shows the recovery label only when offered and can retry after passkey failure', async ({
      page,
    }) => {
      await page.route('**/v1/sign-in-methods', async (route) => {
        const reply = await route.fetch()
        await route.fulfill({ response: reply, json: { ...(await reply.json()), password_reset: true } })
      })
      await page.route('**/v1/sessions/passkeys/begin', (route) =>
        route.fulfill({ status: 401, json: { code: 'unauthorized' } }),
      )
      await page.goto('/' + locale + '/sign-in')
      await expect(
        button(page, locale === 'en-US' ? 'Forgot password?' : 'Passwort vergessen?'),
      ).toBeVisible()
      const attempt = page.waitForResponse('**/v1/sessions/passkeys/begin')
      await button(page, locale === 'en-US' ? 'Sign in with a passkey' : 'Mit Passkey anmelden').click()
      expect((await attempt).status()).toBe(401)
      await button(page, text.signIn).click()
      await expect(heading(page, text.businesses)).toBeVisible()
    })

    test('takes a password and the second factor', async ({ page, request }) => {
      await request.post(`${apiOrigin}/__mock/account?password&totp`)
      await page.goto(`/${locale}/sign-in`)
      await expect(page.getByRole('dialog')).toHaveCount(0)
      await expect(page.getByRole('button', { name: /Language:|Sprache:/ })).toHaveCount(1)
      await expect(page.getByText(/Forgot password|Passwort vergessen/)).toHaveCount(0)
      await expect(
        button(page, locale === 'en-US' ? 'Sign in with a passkey' : 'Mit Passkey anmelden'),
      ).toBeVisible()
      const main = page.getByRole('main')
      const password = button(page, text.passwordSignIn)
      const provider = button(page, text.signIn)
      const box = await password.boundingBox()
      const other = await provider.boundingBox()
      expect(other!.width).toBe(box!.width)
      expect(other!.y).toBeGreaterThan(box!.y)
      await main.getByLabel(text.email, { exact: true }).focus()
      await page.keyboard.press('Tab')
      await expect(main.getByLabel(text.password, { exact: true })).toBeFocused()
      await main.getByLabel(text.email, { exact: true }).fill('erika@example.com')
      await main.getByLabel(text.password, { exact: true }).fill('incorrect password')
      const failed = page.waitForResponse('**/v1/sessions')
      await button(page, text.passwordSignIn).click()
      expect((await failed).status()).toBe(401)
      await main.getByLabel(text.password, { exact: true }).fill('correct horse battery')
      await main.getByRole('button', { name: text.passwordSignIn, exact: true }).click()
      await expect(main.getByRole('heading', { name: text.complete })).toBeVisible()
      await expectAccessible(page)
      await enterCode(page, text.otp)
      await main.getByRole('button', { name: text.complete, exact: true }).click()
      await expect(heading(page, text.businesses)).toBeVisible()
    })

    test('changes the name and the picture', async ({ page, context }) => {
      await signIn(context)
      await page.goto(`/${locale}/`)
      await page.getByRole('link', { name: text.account }).click()
      await expect(heading(page, text.account)).toBeVisible()
      await expectAccessible(page)
      const profile = button(page, locale === 'en-US' ? 'Profile' : 'Profil')
      await profile.press('Enter')
      await expect(page).toHaveURL(/panel=profile$/)
      await page.goBack()
      await expect(profile).toBeFocused()
      await profile.press('Enter')
      const name = page.getByRole('textbox', { name: text.name })
      await name.fill('Erika M.')
      await button(page, text.saveName).click()
      await expect(page.getByRole('dialog').getByText('Erika M.', { exact: true })).toBeVisible()
      await button(page, text.clearName).click()
      await expect(name).toHaveValue('')
      await expect(button(page, text.clearName)).toBeHidden()
    })

    test('can cancel and retry linking a provider after recent authentication expires', async ({
      page,
      context,
      request,
    }) => {
      await request.post(`${apiOrigin}/__mock/account?password&unlinked`)
      await signIn(context)
      let refusals = 0
      await page.route('**/v1/accounts/current/oidc/start', async (route) => {
        if (route.request().postDataJSON().current_password === 'correct horse battery') {
          return route.continue()
        }
        refusals++
        await route.fulfill({
          status: 403,
          contentType: 'application/problem+json',
          json: { status: 403, code: 'fresh_authentication_required', detail: 'Forbidden' },
        })
      })
      await page.goto(`/${locale}/account?panel=linked-sign-ins`)
      const connect = button(page, locale === 'en-US' ? /^Connect/ : /^Verbinden:/)
      const dialog = page.getByRole('dialog').last()
      const password = dialog.getByLabel(text.currentPassword, { exact: true })
      await connect.click()
      await expect(dialog.getByRole('combobox')).toHaveCount(0)
      await dialog
        .getByRole('button', {
          name: locale === 'en-US' ? 'Confirm with password' : 'Mit Passwort bestätigen',
        })
        .click()
      await expect(password).toBeVisible()
      await page.keyboard.press('Escape')
      await dialog.getByRole('button', { name: text.close, exact: true }).click()
      await expect(connect).toBeVisible()
      await expect(page.locator('[role="dialog"]')).toHaveCount(1)
      await dialog.getByRole('button', { name: text.close, exact: true }).click()
      await page.getByRole('switch').click()
      await button(page, text.setUp).click()
      await expect(dialog.getByRole('button', { name: text.setUp, exact: true })).toBeVisible()
      await page.keyboard.press('Escape')
      await page.keyboard.press('Escape')
      await button(page, locale === 'en-US' ? 'Linked sign-ins' : 'Verbundene Anmeldungen').click()
      await connect.click()
      await expect(dialog.getByRole('combobox')).toHaveCount(0)
      await dialog
        .getByRole('button', {
          name: locale === 'en-US' ? 'Confirm with password' : 'Mit Passwort bestätigen',
        })
        .click()
      await expect(password).toBeVisible()
      await password.fill('correct horse battery')
      await password.press('Enter')
      await expect(button(page, locale === 'en-US' ? /^Disconnect/ : /^Trennen:/)).toBeVisible()
      expect(refusals).toBe(2)
    })

    test('downloads the own data', async ({ page, context }) => {
      await signIn(context)
      await page.goto(`/${locale}/account?panel=export`)
      const saved = page.waitForEvent('download')
      await button(page, text.download).click()
      expect((await saved).suggestedFilename()).toBe('solobill-account.zip')
    })

    test('sets up a second factor and shows the codes once', async ({ page, context }) => {
      await signIn(context)
      await page.goto(`/${locale}/account?panel=second-factor`)
      await button(page, text.setUp).click()
      const dialog = page.getByRole('dialog').last()
      await dialog.getByRole('button', { name: text.setUp, exact: true }).click()
      await expect(dialog.getByRole('img')).toBeVisible()
      await expectAccessible(page)
      await enterCode(page, text.otp)
      await dialog.getByRole('button', { name: text.switchOn, exact: true }).click()
      await expect(dialog).toContainText('mock-code-0001')
      await expectAccessible(page)
      await dialog.getByRole('button', { name: text.close, exact: true }).last().click()
      await expect(page.getByText(text.left)).toBeVisible()
      await expect(page.getByText('mock-code-0001')).toHaveCount(0)
    })

    for (const suffix of ['', '/']) {
      test.describe('mail links ending in ' + (suffix || 'a letter'), () => {
        test('confirms the address only after a click', async ({ page, context, request }) => {
          await request.post(`${apiOrigin}/__mock/account?password&mail&unconfirmed`)
          await signIn(context)
          await page.goto(`/${locale}/account?panel=delete`)
          const send = button(
            page,
            locale === 'en-US' ? 'Send confirmation email' : 'Bestätigungsmail senden',
          )
          await send.click()
          let calls = 0
          const email = await context.newPage()
          email.on('request', (req) => {
            if (req.url().endsWith('/v1/email-confirmations/confirm')) calls++
          })
          await email.goto('/account/confirm-email' + suffix + '#' + 'A'.repeat(43))
          await expect(email).toHaveURL(/\/account\/confirm-email\/?$/)
          expect(calls).toBe(0)
          const verified = email.waitForResponse('**/v1/email-confirmations/confirm')
          await button(
            email,
            locale === 'en-US' ? 'Confirm email address' : 'E-Mail-Adresse bestätigen',
          ).click()
          expect((await verified).status()).toBe(204)
          expect(calls).toBe(1)
          await page.bringToFront()
          await page.evaluate(() => window.dispatchEvent(new Event('focus')))
          await button(page, text.remove).click()
          await expect(
            page
              .getByRole('dialog')
              .getByRole('button', { name: locale === 'en-US' ? 'Send link' : 'Link senden' }),
          ).toBeVisible()
        })

        test.describe('a used deletion link', () => {
          test.use({ allowStatuses: [401, 400] })
          test('previews a deletion link and spends it only on confirmation', async ({
            page,
            context,
            request,
          }) => {
            await request.post(`${apiOrigin}/__mock/account?password&mail`)
            await signIn(context)
            await page.goto(`/${locale}/account?panel=delete`)
            await button(page, text.remove).click()
            const dialog = page.getByRole('dialog').last()
            await dialog
              .getByRole('button', { name: locale === 'en-US' ? 'Send link' : 'Link senden' })
              .click()
            await confirmPassword(page, locale)
            await expect(
              button(page, locale === 'en-US' ? 'Withdraw request' : 'Anfrage zurückziehen'),
            ).toBeVisible()
            let calls = 0
            page.on('request', (req) => {
              if (req.url().endsWith('/v1/account-deletions/confirm')) calls++
            })
            const link = '/account/delete' + suffix + '#' + 'A'.repeat(43)
            await page.goto(link)
            await expect(page).toHaveURL(/\/account\/delete\/?$/)
            const confirm = button(
              page,
              locale === 'en-US' ? 'Delete account for good' : 'Konto endgültig löschen',
            )
            await expect(confirm).toBeVisible()
            expect(calls).toBe(0)
            await confirm.click()
            await expect(page.getByText(text.done, { exact: false })).toBeVisible()
            expect(calls).toBe(1)
            await page.goto('about:blank')
            const replay = page.waitForResponse('**/v1/account-deletions/preview')
            await page.goto(link)
            expect((await replay).status()).toBe(400)
            await expect(
              page.getByText(
                locale === 'en-US' ? 'This link no longer works' : 'Dieser Link funktioniert nicht mehr',
                { exact: false },
              ),
            ).toBeVisible()
          })
        })
      })
    }
    test('withdraws a pending request after reload', async ({ page, context, request }) => {
      await request.post(`${apiOrigin}/__mock/account?password&mail`)
      await signIn(context)
      await page.goto(`/${locale}/account?panel=delete`)
      await button(page, text.remove).click()
      const dialog = page.getByRole('dialog').last()
      await dialog.getByRole('button', { name: locale === 'en-US' ? 'Send link' : 'Link senden' }).click()
      await confirmPassword(page, locale)
      const withdraw = button(page, locale === 'en-US' ? 'Withdraw request' : 'Anfrage zurückziehen')
      await expect(withdraw).toBeVisible()
      await page.reload()
      await withdraw.click()
      await expect(button(page, text.remove)).toBeVisible()
    })

    test('asks again when the business list changes', async ({ page, context, request }) => {
      await request.post(`${apiOrigin}/__mock/account?password&solo`)
      await signIn(context)
      await page.goto(`/${locale}/account?panel=delete`)
      await button(page, text.remove).click()
      const dialog = page.getByRole('dialog').last()
      await dialog.getByRole('checkbox').check()
      await request.post(`${apiOrigin}/__mock/account?changed`)
      await dialog.getByRole('button', { name: text.remove, exact: true }).click()
      await confirmPassword(page, locale)
      await expect(dialog.getByText('New Studio')).toBeVisible()
      await expect(dialog.getByRole('checkbox')).not.toBeChecked()
      await expect(dialog.getByRole('status')).toContainText(
        locale === 'en-US' ? 'Your businesses have changed' : 'Deine Unternehmen haben sich',
      )
    })

    test('refuses the last owner and requires confirmation for a sole business', async ({
      page,
      context,
      request,
    }) => {
      await request.post(`${apiOrigin}/__mock/account?password&soleOwner`)
      await signIn(context)
      await page.goto(`/${locale}/account?panel=delete`)
      await expect(page.getByText(text.lastOwner, { exact: false })).toBeVisible()
      await expect(button(page, text.remove)).toHaveCount(0)
      await request.post(`${apiOrigin}/__mock/reset`)
      await request.post(`${apiOrigin}/__mock/account?password&solo`)
      await page.reload()
      await button(page, text.remove).click()
      const dialog = page.getByRole('dialog').last()
      await expect(dialog.getByText('Example Studio')).toBeVisible()
      await expect(dialog.getByRole('link')).toHaveAttribute('href', /\/v1\/businesses\/.*\/export/)
      await dialog.getByRole('button', { name: text.remove, exact: true }).click()
      await confirmPassword(page, locale)
      await expect(dialog.getByRole('status')).toContainText(
        locale === 'en-US' ? 'Confirm that' : 'Bestätige',
      )
      await dialog.getByRole('checkbox').check()
      await dialog.getByRole('button', { name: text.remove, exact: true }).click()
      await confirmPassword(page, locale)
      await expect(page).toHaveURL(new RegExp(`/${locale}/sign-in$`))
      await expect(page.getByText(text.done).first()).toBeVisible()
      await page.goto(`/${locale}/`)
      await expect(page).toHaveURL(/sign-in$/)
    })

    test('can leave a blocked deletion after the provider returns', async ({ baseURL, page: _, request }) => {
      await secureApp(baseURL!, async (page) => {
        await page.goto(`/${locale}/sign-in`)
        await button(page, text.signIn).click()
        await expect(heading(page, text.businesses)).toBeVisible()
        await page.goto(`/${locale}/account?panel=delete`)
        await button(page, text.remove).click()
        await request.post(`${apiOrigin}/__mock/account?soleOwner`)
        await page.getByRole('dialog').getByRole('button', { name: text.remove, exact: true }).click()
        await button(page, text.signIn).click()
        await expect(page).toHaveURL(/\/account\/return\/?$/)
        await expect(page.getByText(text.lastOwner, { exact: false })).toBeVisible()
        await button(page, text.close).click()
        await expect(page).toHaveURL(new RegExp(`/${locale}/account$`))
      })
    })

    test('comes back from the provider over HTTPS', async ({ baseURL, page: _, request }) => {
      await secureApp(baseURL!, async (page) => {
        const suffix = locale === 'de-DE' ? '/' : ''
        if (suffix) await request.post(apiOrigin + '/__mock/account?slash')
        const visited: string[] = []
        page.on('framenavigated', (frame) => visited.push(frame.url()))
        await page.goto(`/${locale}/sign-in`)
        await button(page, text.signIn).click()
        await expect(heading(page, text.businesses)).toBeVisible()
        await expect(page).toHaveURL(new RegExp(`/${locale}/?$`))
        expect(visited.some((url) => url.endsWith('/account/return' + suffix))).toBe(true)
        const cookies = await page.context().cookies()
        const named = (name: string) => cookies.find((cookie) => cookie.name === name)
        expect(named('__Host-solobill_session')).toMatchObject({ secure: true, httpOnly: true })
        expect(named('__Host-solobill_csrf')).toMatchObject({ secure: true, httpOnly: false })

        // A second factor is asked for on the way back, and the page keeps the language.
        await request.post(`${apiOrigin}/__mock/account?totp`)
        await page.context().clearCookies({ name: '__Host-solobill_session' })
        await page.goto(`/${locale}/sign-in`)
        await button(page, text.signIn).click()
        await expect(heading(page, text.complete)).toBeVisible()
        await expect(page.locator('html')).toHaveAttribute('lang', locale)
        await enterCode(page, text.otp)
        await page.getByRole('button', { name: text.complete, exact: true }).click()
        await expect(heading(page, text.businesses)).toBeVisible()

        // The deletion is proven at the provider, and the person confirms after the way back.
        await request.post(`${apiOrigin}/__mock/account?solo`)
        await page.goto(`/${locale}/account?panel=delete`)
        await button(page, text.remove).click()
        await expect(page.getByRole('dialog').getByLabel(text.otp, { exact: true })).toHaveCount(0)
        await page.getByRole('dialog').getByRole('checkbox').check()
        await page.getByRole('dialog').getByRole('button', { name: text.remove, exact: true }).click()
        await button(page, text.signIn).click()
        await expect(page).toHaveURL(/\/account\/return\/?$/)
        const checkbox = page.getByRole('dialog').getByRole('checkbox')
        await expect(checkbox).not.toBeChecked()
        await checkbox.check()
        await enterCode(page, text.otp)
        await page.getByRole('dialog').getByRole('button', { name: text.remove, exact: true }).click()
        await expect(page).toHaveURL(new RegExp(`/${locale}/sign-in$`))
      })
    })
  })
}

test('the way back without a sign-in drops the query and resumes localized entry', async ({
  baseURL,
  page: _,
}) => {
  await secureApp(baseURL!, async (page) => {
    for (const suffix of ['', '/']) {
      await page.goto('/account/return' + suffix + '?code=stray&state=stray')
      await expect(page).toHaveURL(/\/en-US\/sign-in$/)
      await expect(button(page, texts['en-US'].signIn)).toBeVisible()
    }
  })
})

test('a session that ended leads to the sign-in and forgets the business', async ({
  page,
  context,
  request,
}) => {
  const { business } = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  await signIn(context)
  await page.goto(`/en-US/businesses/${business}/customers`)
  await expect(page.getByRole('main')).toContainText('Beispiel GmbH')
  await context.clearCookies()
  // The menu of a phone reads the businesses when it opens, and that read already ends the session.
  if (page.viewportSize()!.width < 768) await page.getByRole('button', { name: 'Toggle the sidebar' }).click()
  else await page.getByRole('link', { name: 'Quotes' }).first().click()
  await expect(page).toHaveURL(/\/en-US\/sign-in$/)
  await expect(page.getByText('Beispiel GmbH')).toHaveCount(0)
})

for (const response of ['unknown', 'empty', 'failed']) {
  test('provider sign-in with ' + response + ' metadata', async ({ page }) => {
    await page.route('**/v1/sign-in-methods', async (route) => {
      if (response === 'failed') return route.fulfill({ status: 401, json: { code: 'unauthorized' } })
      const reply = await route.fetch()
      const data = await reply.json()
      data.providers =
        response === 'empty' ? [] : [{ id: 'oidc', display_name: 'Example ID', kind: 'future' }]
      await route.fulfill({ response: reply, json: data })
    })
    await page.goto('/en-US/sign-in')
    const trigger = button(page, response === 'unknown' ? 'Sign in with Example ID' : 'Sign in')
    await expect(trigger.locator('img')).toHaveCount(0)
    await trigger.press('Enter')
    await expect(heading(page, texts['en-US'].businesses)).toBeVisible()
  })
}

test('the sidebar menu works by keyboard', async ({ page, context, request }) => {
  const { business } = await (await request.post(`${apiOrigin}/__mock/seed`)).json()
  await signIn(context)
  await page.goto(`/en-US/businesses/${business}/customers`)
  async function open() {
    if (page.viewportSize()!.width < 768) {
      await expect(page.getByRole('dialog')).toHaveCount(0)
      await button(page, 'Toggle the sidebar').press('Enter')
    }
    await page.getByRole('button', { name: /erika@example.com/i }).press('Enter')
    await expect(page.getByRole('menu')).toBeVisible()
  }
  await open()
  await expectAccessible(page)
  await page.getByRole('menuitem', { name: 'Settings' }).press('Enter')
  await expect(page).toHaveURL(new RegExp('/settings$'))
  await expect(page.getByLabel('Legal name')).toBeVisible()
  await open()
  await page.getByRole('menuitem', { name: 'Your account' }).press('Enter')
  await expect(page).toHaveURL(/en-US\/account$/)
  await page.getByRole('main').getByRole('button', { name: 'Light', exact: true }).press('Enter')
  await expect(page.locator('html')).not.toHaveClass(/dark/)
  await page.goBack()
  await expect(page.getByLabel('Legal name')).toBeVisible()
  await open()
  await page.getByRole('menuitem', { name: 'Sign out' }).press('Enter')
  await expect(page).toHaveURL(/en-US\/sign-in$/)
})

test.describe('account loading', () => {
  test.use({ allowStatuses: [401, 403] })
  test('keyboard navigation focuses the account heading through failure and retry', async ({
    page,
    context,
  }) => {
    await signIn(context)
    await page.goto('/en-US/')
    const gate = Promise.withResolvers<boolean>()
    await page.route(
      '**/v1/accounts/current/sign-in-methods',
      async (route) => {
        await gate.promise
        await route.fulfill({
          status: 403,
          contentType: 'application/problem+json',
          json: { status: 403, code: 'forbidden', detail: 'Forbidden' },
        })
      },
      { times: 1 },
    )
    await page.getByRole('link', { name: 'Your account' }).press('Enter')
    const title = heading(page, 'Your account')
    await expect(title).toBeFocused()
    gate.resolve(true)
    await expect(page.getByRole('main').getByRole('alert')).toBeVisible()
    await expect(title).toBeFocused()
    await button(page, 'Try again').press('Enter')
    await expect(button(page, 'Profile')).toBeVisible()
  })
})
