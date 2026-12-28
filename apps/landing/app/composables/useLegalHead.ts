// SPDX-License-Identifier: Elastic-2.0

import { buildHead } from '../../shared/seo'

// The head of the imprint and the privacy page. Both are indexed and in the sitemap.
export function useLegalHead(
  path: '/imprint' | '/privacy',
  text: () => { title: string; description: string },
) {
  const { t, locale } = useI18n()
  const settings = useSiteSettings()

  useHead(() =>
    buildHead({
      productName: t('app.name'),
      settings,
      locale: locale.value,
      path,
      title: `${t('app.name')}: ${text().title}`,
      description: text().description,
      image: {
        url: `${settings.siteUrl}/og-${locale.value}.png`,
        width: 1200,
        height: 630,
        alt: t('hero.screenshot'),
      },
    }),
  )
}
