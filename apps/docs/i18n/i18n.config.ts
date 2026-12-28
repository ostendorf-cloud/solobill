// SPDX-License-Identifier: Elastic-2.0

import { productName } from '../name'

export default defineI18nConfig(() => ({
  messages: {
    'en-US': { solobill: { build: 'Development build', release: `Release notes for ${productName} {tag}` } },
    'de-DE': {
      solobill: { build: 'Entwicklungsversion', release: `Versionshinweise zu ${productName} {tag}` },
    },
  },
}))
