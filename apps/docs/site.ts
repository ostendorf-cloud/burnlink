// SPDX-License-Identifier: Apache-2.0

export const displayName = 'Burnlink'

// The public address of the documentation site, with its path. Canonical links, hreflang and the
// pages of the sitemap carry it. The image is built once with a placeholder of static-server,
// which writes the real origin and path when the container starts. A build without the variable
// takes the public address.
//
// The sitemap module adds the base path of the site (NUXT_APP_BASE_URL) to this address, and the
// canonical links do not, so the build writes the path twice into the sitemap. static-server
// folds a doubled base path into one.
export const siteUrl = process.env.BURNLINK_DOCS_URL || 'https://docs.burnlink.de'

// The languages of the site. Every language has a prefix in its address, and the first is the default
// language, to which the root of the site leads.
// app.config.ts names the same two in duxt.locales.
export const siteLocales = ['en-US', 'de-DE'] as const

// The links to the imprint and the privacy policy. The image build sets placeholders. A build for
// development has none, and the footer shows no link.
export const legalUrls = {
  imprint: process.env.BURNLINK_IMPRINT_URL ?? '',
  privacyPolicy: process.env.BURNLINK_PRIVACY_URL ?? '',
}

// The first page of the documentation. The root of the site and the root of each language lead to it.
export const firstPage = '/getting-started/what-is-burnlink'
