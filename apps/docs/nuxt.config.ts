// SPDX-License-Identifier: Apache-2.0

import { drawerStyle } from './build/drawer-style'
import { legalUrls, siteLocales, siteUrl } from './site'

// The base path of the site, without a trailing slash. The theme writes the address of the logo as
// it finds it, so the address carries the base path. The image build sets a placeholder for it,
// which the file server replaces when it starts. The favicon link uses it too.
const basePath = (process.env.NUXT_APP_BASE_URL ?? '').replace(/\/+$/, '')

// The documentation site of burnlink. It extends the duxt layer and reads its pages from the
// docs folder at the root of the repository.
export default defineNuxtConfig({
  appConfig: {
    burnlinkVersion: process.env.VERSION ?? '',
    duxt: { logo: { src: `${basePath}/wordmark.svg`, srcDark: `${basePath}/wordmark-dark.svg` } },
  },

  compatibilityDate: '2026-12-01',
  extends: ['@kirchdev/duxt', '@kirchdev/duxt-api-reference', '@ostendorf-cloud/ui'],
  // Duxt registers its own Ui controls. Only import the version from the shared layer.
  hooks: {
    'components:dirs'(dirs) {
      for (const dir of dirs) {
        if (typeof dir !== 'string' && dir.path.endsWith('/@ostendorf-cloud/ui/app/components')) {
          dir.pattern = 'custom/CustomAppVersion.vue'
        }
      }
    },
  },
  modules: ['@nuxt/eslint'],
  devtools: { enabled: false },
  telemetry: false,

  // Allow the preview images to render even on a busy build host.
  ogImage: { security: { renderTimeout: 120_000 } },

  // The brand tokens, loaded after the layer.
  css: ['~/assets/css/main.css'],

  devServer: {
    host: '127.0.0.1',
    port: 3100,
  },

  // The robots module answers /robots.txt at run time only. The image has no server, so the build
  // writes the file from server/routes/robots.txt.ts, and the module must not write one of its own.
  // static-server compresses nothing when a request arrives, so the build also writes .gz and .br
  // files next to its text files.
  robots: { robotsTxt: false },
  nitro: { compressPublicAssets: true, prerender: { routes: ['/robots.txt'] } },

  // The public settings of the page. The legal links are placeholders in the image build, and the
  // file server writes the addresses into the HTML (see app/plugins/legal-links.ts).
  runtimeConfig: { public: { legal: legalUrls } },

  // The origin of the site: canonical links, hreflang, the sitemap and llms.txt need it.
  // Both languages carry a prefix in their address, /en-US and /de-DE. The root of the site has no
  // language and leads to /en-US (app/pages/index.vue).
  i18n: {
    locales: siteLocales.map((code) => ({ code, language: code, file: code + '.json' })),
    strategy: 'prefix',
    defaultLocale: 'en-US',
    baseUrl: siteUrl,
    // Without the cookie of the module: the site sets no cookie.
    detectBrowserLanguage: { useCookie: false, fallbackLocale: 'en-US' },
  },

  // Icons come from the bundle of the site, never from the Iconify API. The layer names the
  // icons of its own components, and this one is chosen at run time by the language menu.
  icon: {
    // Never fall back to the Iconify API: an icon that is not in the bundle stays empty.
    fallbackToApi: false,
    // The server renders the icons into the pages. The browser uses the bundle only.
    provider: { server: 'server', client: 'none' },
    clientBundle: { icons: ['lucide:globe'] },
  },

  app: {
    head: {
      link: [{ rel: 'icon', type: 'image/svg+xml', href: `${basePath}/favicon.svg` }],
      // A copy of the style that the drawer of the layer adds, so the policy of the image allows it.
      // The media query keeps the copy without effect.
      style: [{ innerHTML: drawerStyle(), media: 'not all' }],
    },
  },
})
