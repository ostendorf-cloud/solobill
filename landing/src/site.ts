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
 * The legal pages of the site, in footer order. The site sells nothing yet,
 * so it has no terms: govue then serves neither /terms nor /agb.
 */
export const LEGAL: readonly LegalPage[] = ['imprint', 'privacy']

/**
 * The path of the data processing agreement (AVV). govue has no page type
 * for it, so the site registers the route and links it in the footer itself.
 */
export const DPA_PATH = '/dpa'
