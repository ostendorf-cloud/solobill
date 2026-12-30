// SPDX-License-Identifier: Elastic-2.0

import { fileURLToPath } from 'node:url'
import { releaseInfo } from '../version'
export default defineNuxtConfig({
  appConfig: { release: releaseInfo(process.env.VERSION) },
  compatibilityDate: '2026-12-01',
  ssr: false,
  devtools: { enabled: false },
  telemetry: false,

  // The shared UI library.
  extends: ['@ostendorf-cloud/ui'],

  modules: ['@nuxt/eslint', '@nuxtjs/i18n', '@pinia/nuxt'],

  // The tokens of the app, loaded after the layer. They override the defaults of the library.
  css: ['vue-sonner/style.css', '~/assets/css/app.css'],

  typescript: {
    strict: true,
    typeCheck: false,
  },

  devServer: {
    host: '127.0.0.1',
    port: 3000,
  },

  // static-server compresses nothing when a request arrives. The build writes .gz and .br files
  // next to its text files, and the server serves them to a client that accepts them.
  // The development server sends the API and the sign-in stub of `task dev` on, so that everything
  // has one origin, as in an installation.
  nitro: {
    compressPublicAssets: true,
    publicAssets: ['standard_fonts', 'cmaps', 'iccs', 'wasm'].map((name) => ({
      dir: fileURLToPath(new URL('./node_modules/pdfjs-dist/' + name + '/', import.meta.url)),
      baseURL: '/pdfjs/' + name,
    })),
    devProxy: {
      '/v1': { target: 'http://127.0.0.1:8080/v1' },
      '/local-provider': { target: 'http://127.0.0.1:8090' },
    },
  },

  app: {
    head: {
      htmlAttrs: { lang: 'en-US' },
      meta: [
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
        // The app is not for search engines. The server (static-server) sends the same as a header.
        { name: 'robots', content: 'noindex, nofollow' },
      ],
    },
  },

  i18n: {
    strategy: 'prefix',
    defaultLocale: 'en-US',
    locales: [
      { code: 'en-US', language: 'en-US', name: 'English', file: 'en-US.json' },
      { code: 'de-DE', language: 'de-DE', name: 'Deutsch', file: 'de-DE.json' },
    ],
    // First visit: the path, then the stored choice, then the browser, then the default.
    detectBrowserLanguage: {
      useCookie: true,
      cookieKey: 'solobill_locale',
      // Secure outside development. The development server runs on plain http.
      cookieSecure: !import.meta.dev,
      redirectOn: 'root',
      alwaysRedirect: false,
      fallbackLocale: 'en-US',
    },
  },
})
