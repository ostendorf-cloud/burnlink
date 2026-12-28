// SPDX-License-Identifier: Apache-2.0

// docs-links: no broken internal link or anchor, and every internal link of the built pages and every
// address of the sitemaps carries the language, /en-US or /de-DE. The report of duxt checks the
// links the way the theme resolves them, and this script reads the files of the build.
// Run it from apps/docs after a build: node scripts/check-links.ts
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { firstPage, siteLocales } from '../site.ts'
import { unprefixedLinks, unprefixedSitemapAddresses } from './output-check-lib.ts'
import { reportIsClean, runReport } from './report.ts'

const publicDir = fileURLToPath(new URL('../.output/public', import.meta.url))
const locales = [...siteLocales]

function files(dir: string, suffix: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) return entry.name === '_nuxt' ? [] : files(path, suffix)
    return entry.name.endsWith(suffix) ? [path] : []
  })
}

const report = runReport()
let ok = reportIsClean('docs-links', report)
if (!process.env.VERSION || process.env.VERSION === 'dev') {
  for (const locale of locales) {
    const page = join(publicDir, locale, firstPage, 'index.html')
    const footer = readFileSync(page, 'utf8').match(/<footer\b[^>]*>[\s\S]*?<\/footer>/)?.[0] ?? ''
    const label = locale === 'de-DE' ? 'Entwicklung' : 'Development'
    const unlinked = footer.replace(/<a\b[^>]*>[\s\S]*?<\/a>/g, '')
    if (
      !unlinked.includes(`aria-hidden="true">${label}</span>`) ||
      footer.includes('/burnlink/releases/tag/')
    ) {
      console.error(`docs-links: missing unlinked ${label} in ${locale}`)
      ok = false
    }
  }
}

for (const page of files(publicDir, '.html')) {
  for (const href of unprefixedLinks(readFileSync(page, 'utf8'), locales)) {
    console.error(`docs-links: ${page.slice(publicDir.length)} links to ${href}, which has no language`)
    ok = false
  }
}
for (const sitemap of files(join(publicDir, '__sitemap__'), '.xml')) {
  for (const address of unprefixedSitemapAddresses(readFileSync(sitemap, 'utf8'), locales)) {
    console.error(`docs-links: ${sitemap.slice(publicDir.length)} lists ${address}, which has no language`)
    ok = false
  }
}
if (!ok) process.exit(1)
console.log(`docs-links: ${report.pages?.length} pages, no broken link and every link carries the language`)
