/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import type { Formality, LegalPage } from '@ostendorf-cloud/govue'

/**
 * The origin of the site, for the canonical links, the hreflang alternates
 * and the sitemap. VITE_SITE_URL overrides it at build time, such as for a
 * preview. govue refuses a value that is not `https://host[:port]`.
 */
export const SITE_ORIGIN: string =
  (import.meta.env.VITE_SITE_URL as string | undefined) ?? 'https://solobill.de'

/**
 * How govue's own texts address a German visitor: "Sie". The browser and the
 * prerender install it the same way, so both say the same.
 */
export const FORMALITY: Formality = 'formal'

/**
 * The legal pages of the site, in footer order. The terms are the terms of
 * use of the app: one set of documents covers the site and the app, and the
 * app host redirects to them. govue serves /terms and /agb because the build
 * has the terms page in every language. The agreement is the data processing
 * agreement (AVV).
 */
export const LEGAL: readonly LegalPage[] = ['imprint', 'privacy', 'terms', 'agreement']
