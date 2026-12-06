/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { createGovueI18n } from '@ostendorf-cloud/govue'
import { render, screen } from '@testing-library/vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { DEFAULT_CONFIG, loadSiteConfig, siteConfig } from '../siteConfig'
import HomePage from './HomePage.vue'

function renderHome(locale: 'de' | 'en' = 'de') {
  return render(HomePage, { global: { plugins: [createGovueI18n({ locale })] } })
}

beforeEach(() => {
  Object.assign(siteConfig, DEFAULT_CONFIG, { loaded: true })
})

describe('the login buttons', () => {
  it('lead to the default login URL with no configuration', () => {
    renderHome()

    // The header's button and the hero's button.
    const links = screen.getAllByRole('link', { name: 'Anmelden' })
    expect(links).toHaveLength(2)
    for (const link of links) {
      expect(link).toHaveAttribute('href', 'https://app.solobill.de/login')
    }
  })

  it('lead to the configured login URL, in the header and in the hero', () => {
    Object.assign(siteConfig, { loginUrl: 'https://staging.solobill.de/sign-in' })
    renderHome('en')

    const links = screen.getAllByRole('link', { name: 'Log in' })
    expect(links).toHaveLength(2)
    for (const link of links) {
      expect(link).toHaveAttribute('href', 'https://staging.solobill.de/sign-in')
    }
  })
})

describe('the register button', () => {
  it('is absent with no configuration, the default is registration off', () => {
    renderHome()

    expect(screen.queryByRole('link', { name: 'Registrieren' })).not.toBeInTheDocument()
    expect(screen.queryByText('Registrieren')).not.toBeInTheDocument()
    expect(screen.getAllByRole('link', { name: 'Anmelden' })).toHaveLength(2)
  })

  it('leads to the default register URL when only the switch is on', () => {
    Object.assign(siteConfig, { registrationEnabled: true })
    renderHome()

    expect(screen.getByRole('link', { name: 'Registrieren' })).toHaveAttribute(
      'href',
      'https://app.solobill.de/register',
    )
  })

  it('leads to the configured register URL', () => {
    Object.assign(siteConfig, {
      registrationEnabled: true,
      registerUrl: 'https://staging.solobill.de/sign-up',
    })
    renderHome('en')

    expect(screen.getByRole('link', { name: 'Sign up' })).toHaveAttribute(
      'href',
      'https://staging.solobill.de/sign-up',
    )
  })

  it('is gone when registration is off', () => {
    Object.assign(siteConfig, { registrationEnabled: false })
    renderHome()

    expect(screen.queryByRole('link', { name: 'Registrieren' })).not.toBeInTheDocument()
    expect(screen.getAllByRole('link', { name: 'Anmelden' })).toHaveLength(2)
  })

  it('is gone when the configuration could not be loaded', async () => {
    Object.assign(siteConfig, { loaded: false })
    await loadSiteConfig(vi.fn().mockRejectedValue(new TypeError('network')))
    renderHome()

    expect(screen.queryByText('Registrieren')).not.toBeInTheDocument()
    expect(screen.getAllByRole('link', { name: 'Anmelden' })).toHaveLength(2)
  })

  it('is reserved but hidden and unreachable until the configuration is loaded', () => {
    Object.assign(siteConfig, { registrationEnabled: true, loaded: false })
    renderHome()

    // Hidden from the accessibility tree, so getByRole finds it only when asked.
    const link = screen.getByText('Registrieren')
    expect(link).toHaveClass('invisible')
    expect(link).toHaveAttribute('aria-hidden', 'true')
    expect(link).toHaveAttribute('tabindex', '-1')
  })

  it('is not in the markup before the configuration is loaded with the default switch', () => {
    Object.assign(siteConfig, { loaded: false })
    renderHome()

    expect(screen.queryByText('Registrieren')).not.toBeInTheDocument()
  })
})
