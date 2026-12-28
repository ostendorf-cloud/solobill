// SPDX-License-Identifier: Elastic-2.0

import { releaseInfo } from '../version'
import { defaultLocale, readSettings } from './shared/settings'

// The addresses are build-time settings, read in one place: shared/settings.ts.
const settings = readSettings(process.env)
// The landing page. A static site: every page is rendered to HTML at build time.
export default defineNuxtConfig({
  appConfig: { release: releaseInfo(process.env.VERSION) },
  compatibilityDate: '2026-12-01',
  devtools: { enabled: false },
  telemetry: false,

  // The shared UI library, the same version as the web app.
  extends: ['@ostendorf-cloud/ui'],

  modules: ['@nuxt/eslint', '@nuxtjs/i18n'],

  // The styles of the page, loaded after the layer. The colors are the tokens of the library.
  css: ['~/assets/css/landing.css'],

  typescript: { strict: true, typeCheck: false },

  devServer: { host: '127.0.0.1', port: 3200 },

  runtimeConfig: { public: { ...settings } },

  nitro: {
    // static-server compresses nothing when a request arrives, so the build writes .gz and .br files.
    compressPublicAssets: true,
    prerender: {
      // The start pages that lead to a language, the pages of each language, the two files for
      // search engines and the page for an unknown address. The legal pages are named here: the
      // links to them are placeholders in the build of the image, which the crawler does not follow.
      routes: [
        '/index.html',
        '/imprint/index.html',
        '/privacy/index.html',
        '/en-US/',
        '/de-DE/',
        '/en-US/imprint/',
        '/de-DE/imprint/',
        '/en-US/privacy/',
        '/de-DE/privacy/',
        '/robots.txt',
        '/sitemap.xml',
        '/404.html',
      ],
      failOnError: true,
    },
  },

  app: {
    head: {
      meta: [{ name: 'viewport', content: 'width=device-width, initial-scale=1' }],
    },
  },

  i18n: {
    strategy: 'prefix',
    defaultLocale,
    // Page addresses end in a slash: the build writes a folder for each page, and the file server
    // redirects an address without the slash.
    trailingSlash: true,
    baseUrl: settings.siteUrl,
    locales: [
      { code: 'en-US', language: 'en-US', name: 'English', file: 'en-US.json' },
      { code: 'de-DE', language: 'de-DE', name: 'Deutsch', file: 'de-DE.json' },
    ],
    // No cookie: the path carries the language. The header and the start pages of the UI library
    // store a choice in the local storage.
    detectBrowserLanguage: false,
  },
})
