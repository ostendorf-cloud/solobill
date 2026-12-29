// SPDX-License-Identifier: Elastic-2.0

import { cookieValue } from '@solobill/api-client'

// The way back from the provider has no language in its address, and there the i18n module falls back
// to the default and stores it. So this runs before the module and keeps the choice of the person.
export default defineNuxtPlugin({
  name: 'solobill-start-locale',
  enforce: 'pre',
  setup: () => ({ provide: { startLocale: cookieValue(document.cookie, 'solobill_locale') } }),
})
