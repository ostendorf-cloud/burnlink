// SPDX-License-Identifier: Apache-2.0

import { robotsTxt } from '../../build/robots'
import { siteUrl } from '../../site'

// Written once at build time: the prerender renders this route into robots.txt. No server runs.
//
// The robots module of the layer answers this address at run time only, and the image has no
// server. The file allows everything and names the sitemap of the site. A robots.txt counts at the
// root of a host, and the site lives at the root of docs.burnlink.de.
export default defineEventHandler((event) => {
  setHeader(event, 'Content-Type', 'text/plain; charset=utf-8')
  return robotsTxt(siteUrl)
})
