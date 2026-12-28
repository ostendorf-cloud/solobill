// SPDX-License-Identifier: Elastic-2.0

export default defineI18nConfig(() => ({
  messages: {
    'en-US': { solobill: { build: 'Development build', release: 'Release notes for solobill {tag}' } },
    'de-DE': { solobill: { build: 'Entwicklungsversion', release: 'Versionshinweise zu solobill {tag}' } },
  },
}))
