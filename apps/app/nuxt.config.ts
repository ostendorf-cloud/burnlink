// SPDX-License-Identifier: Apache-2.0

import { defaultLocale, locales } from './locales'

export default defineNuxtConfig({
  compatibilityDate: '2026-12-01',
  ssr: false,
  appConfig: { burnlinkVersion: process.env.VERSION ?? '' },
  devtools: { enabled: false },
  telemetry: false,

  // The shared UI library.
  extends: ['@ostendorf-cloud/ui'],

  modules: ['@nuxt/eslint', '@nuxtjs/i18n'],

  // The tokens of the app, loaded after the layer. They override the defaults of the library.
  css: ['~/assets/css/app.css'],

  typescript: {
    strict: true,
    typeCheck: false,
  },

  devServer: {
    host: '127.0.0.1',
    port: 3000,
  },

  // The dev server forwards the API to the Go server of `task dev`. The image serves the app on
  // its own host and the API behind the same proxy, so the page calls its own origin.
  nitro: {
    compressPublicAssets: true,
    devProxy: { '/api': { target: 'http://127.0.0.1:8080/api', changeOrigin: false } },
  },

  // After a new deployment the check reloads the app on the next navigation, and Nuxt writes the full
  // address into the session storage. On the page of a secret that address holds the id and the key.
  // After a chunk that does not load, Nuxt would write the same address, so
  // app/plugins/chunk-reload.client.ts does the reload.
  experimental: { checkOutdatedBuildInterval: false, emitRouteChunkError: 'manual' },

  app: {
    head: {
      htmlAttrs: { lang: 'en-US' },
      meta: [{ name: 'viewport', content: 'width=device-width, initial-scale=1' }],
    },
  },

  i18n: {
    strategy: 'prefix',
    defaultLocale,
    locales: locales.map((locale) => ({ ...locale, language: locale.code, file: `${locale.code}.json` })),
    // No cookie and no redirect by the module: the start page at an address without a language reads
    // the stored choice and the languages of the browser.
    detectBrowserLanguage: false,
  },

  hooks: {
    // Every page in every language gets its file, and the addresses without a language get the start page.
    'prerender:routes'({ routes }) {
      const codes = locales.map((locale) => locale.code)
      const prefixed = new RegExp(`^/(${codes.join('|')})(/|$)`)
      const pages = [...routes].filter((route) => !prefixed.test(route) && route !== '/')
      routes.clear()
      for (const code of codes) for (const page of ['', ...pages]) routes.add(`/${code}${page}`)
      for (const page of ['', '/imprint', '/privacy']) routes.add(`${page}/index.html`)
    },
  },
})
