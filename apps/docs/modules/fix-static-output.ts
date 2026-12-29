// SPDX-License-Identifier: Elastic-2.0

import { defineNuxtModule } from '@nuxt/kit'
import { writeEnglishAliases } from '../build/english-aliases'
import { fixSitemaps, removePreviews } from '../build/sitemap-alternates'
import { siteLocales } from '../site'

// The sitemap module lists a sitemap for every language of the theme and knows only some of the
// alternate links. After the prerender the sitemaps get the languages of the site and the
// alternate links of every page (build/sitemap-alternates.ts). When the build finishes, the
// layer's development previews are removed, Duxt's section redirects get the configured base path
// and trailing slash, and static redirect aliases are written for prefixed English URLs
// (build/english-aliases.ts).
export default defineNuxtModule({
  meta: { name: 'fix-static-output' },
  setup(_options, nuxt) {
    nuxt.hook('nitro:init', (nitro) => {
      nitro.hooks.hook('prerender:done', async () => {
        await fixSitemaps(nitro.options.output.publicDir, [...siteLocales], siteLocales[0])
      })
      // The static files of the layer are copied when the build ends, after the prerender.
      nitro.hooks.hook('compiled', async () => {
        await removePreviews(nitro.options.output.publicDir)
        await writeEnglishAliases(nitro.options.output.publicDir, nuxt.options.app.baseURL, siteLocales)
      })
    })
  },
})
