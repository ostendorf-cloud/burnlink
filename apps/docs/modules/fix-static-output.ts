// SPDX-License-Identifier: Apache-2.0

import { defineNuxtModule } from '@nuxt/kit'
import {
  fixSitemaps,
  removePreviews,
  removeUnprefixedRedirects,
  writeRootRedirect,
} from '../build/sitemap-alternates'
import { displayName, firstPage, siteLocales } from '../site'

// The sitemap module lists a sitemap for every language of the theme and knows only some of the
// alternate links. After the prerender the sitemaps get the languages of the site and the
// alternate links of every page and lose the addresses without a language prefix
// (build/sitemap-alternates.ts). The previews of the layer, a development aid, are left out of the
// files, and so are the section redirects without a prefix. The root of the site gets a page that
// leads to the default language.
export default defineNuxtModule({
  meta: { name: 'fix-static-output' },
  setup(_options, nuxt) {
    nuxt.hook('nitro:init', (nitro) => {
      nitro.hooks.hook('prerender:done', async () => {
        await fixSitemaps(nitro.options.output.publicDir, [...siteLocales], siteLocales[0])
      })
      // The static files of the layer are copied when the build ends, after the prerender.
      nitro.hooks.hook('compiled', async () => {
        const publicDir = nitro.options.output.publicDir
        await removePreviews(publicDir)
        await removeUnprefixedRedirects(publicDir, [...siteLocales])
        await writeRootRedirect(publicDir, siteLocales[0], firstPage, displayName)
      })
    })
  },
})
