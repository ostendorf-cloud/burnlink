// SPDX-License-Identifier: Apache-2.0

// The checks of docs-links on the files of a build, as pure functions: every internal link of a
// page carries the language, and every address of a sitemap does too.

/** The internal links of a page that do not start with one of the languages. Files of the build are not pages. */
export function unprefixedLinks(html: string, locales: string[]): string[] {
  const bad: string[] = []
  for (const match of html.matchAll(/<a\b[^>]*?\shref="(\/[^"]*)"/g)) {
    const href = match[1]!
    if (href.startsWith('//')) continue
    const first = href.slice(1).split(/[/?#]/)[0]!
    if (!locales.includes(first)) bad.push(href)
  }
  return bad
}

/** The addresses of a sitemap whose path does not start with one of the languages. */
export function unprefixedSitemapAddresses(xml: string, locales: string[]): string[] {
  const bad: string[] = []
  for (const match of xml.matchAll(/<(?:loc|xhtml:link)\b[^>]*?(?:href="|>)(https?:\/\/[^"<\s]+)/g)) {
    const url = new URL(match[1]!.replace(/(\/__ss_base__)+/g, ''))
    const first = url.pathname.slice(1).split('/')[0]!
    if (!locales.includes(first)) bad.push(match[1]!)
  }
  return bad
}
