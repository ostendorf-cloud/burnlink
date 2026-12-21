// SPDX-License-Identifier: Apache-2.0

// Corrects the sitemaps that the sitemap module writes for the documentation. It runs once, after
// the prerender, on the files in the public folder:
//
// - The index lists only the languages of the site. The module lists a sitemap for every language
//   of the theme, and most of them have no address.
// - Every language of the site has a prefix, /en-US and /de-DE. The module lists each page also
//   without a prefix, and no such page exists, so those addresses are dropped.
// - Every address lists the alternate links of all its languages. The module knows only the
//   languages that the content source pairs, so a page of the API reference has no link to its
//   German version, while the head of the page has one.
import { mkdir, readdir, readFile, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'

const urlBlock = /<url>[\s\S]*?<\/url>/g
const locOf = /<loc>\s*([^<\s]+)\s*<\/loc>/

/** The address without the placeholders of the base path, which a build writes once or twice. */
function plain(loc: string): string {
  return loc.replace(/(\/__ss_base__)+/g, '')
}

/**
 * Splits an address into the page and its language. Every language has a prefix. An address
 * without one is no page of the site, and gives no locale.
 */
export function pageOf(loc: string, locales: string[]): { key: string; locale: string | undefined } {
  const address = plain(loc)
  const match = /^(https?:\/\/[^/]+)(?:\/([^/]+))?(\/.*)?$/.exec(address)
  const first = match?.[2]
  if (match && first && locales.includes(first)) {
    return { key: `${match[1]}${match[3] ?? ''}`, locale: first }
  }
  return { key: address, locale: undefined }
}

/** Drops every address that has no language prefix. The module lists each page once without one. */
export function onlyPrefixed(files: Map<string, string>, locales: string[]): Map<string, string> {
  const out = new Map<string, string>()
  for (const [name, text] of files) {
    out.set(
      name,
      text.replace(/[ \t]*<url>[\s\S]*?<\/url>\s*?\n?/g, (block) => {
        const loc = locOf.exec(block)?.[1]
        return loc && pageOf(loc, locales).locale === undefined ? '' : block
      }),
    )
  }
  return out
}

/** Writes the alternate links of every address of the sitemaps of the languages. Returns the new files. */
export function withAlternates(
  files: Map<string, string>,
  locales: string[],
  defaultLocale: string,
): Map<string, string> {
  const groups = new Map<string, Map<string, string>>()
  for (const text of files.values()) {
    for (const block of text.match(urlBlock) ?? []) {
      const loc = locOf.exec(block)?.[1]
      if (!loc) continue
      const { key, locale } = pageOf(loc, locales)
      if (locale === undefined) continue
      const group = groups.get(key) ?? new Map<string, string>()
      group.set(locale, loc)
      groups.set(key, group)
    }
  }
  const out = new Map<string, string>()
  for (const [name, text] of files) {
    out.set(
      name,
      text.replace(urlBlock, (block) => {
        const loc = locOf.exec(block)?.[1]
        if (!loc) return block
        const group = groups.get(pageOf(loc, locales).key)
        if (!group) return block
        const links = [...locales, 'x-default']
          .map((hreflang) => ({
            hreflang,
            href: group.get(hreflang === 'x-default' ? defaultLocale : hreflang),
          }))
          .filter((link): link is { hreflang: string; href: string } => link.href !== undefined)
          .map(
            (link) =>
              `        <xhtml:link rel="alternate" href="${link.href}" hreflang="${link.hreflang}" />`,
          )
        return `<url>\n        <loc>${loc}</loc>\n${links.join('\n')}\n    </url>`
      }),
    )
  }
  return out
}

/** Removes the sitemaps of other languages from the index. */
export function onlyLocales(index: string, locales: string[]): string {
  return index.replace(/\s*<sitemap>[\s\S]*?<\/sitemap>/g, (block) => {
    const name = /\/__sitemap__\/([^/<]+)\.xml/.exec(block)?.[1]
    return name === undefined || locales.includes(name) ? block : ''
  })
}

/**
 * Removes the previews of the layer. They are a development aid with test pages that have no
 * canonical link and no description, and no site needs them in its image.
 */
export async function removePreviews(publicDir: string): Promise<void> {
  await rm(join(publicDir, 'devtools'), { recursive: true, force: true })
}

/** Corrects the sitemaps in a folder of static files. */
export async function fixSitemaps(
  publicDir: string,
  locales: string[],
  defaultLocale: string,
): Promise<void> {
  const folder = join(publicDir, '__sitemap__')
  const files = new Map<string, string>()
  for (const name of await readdir(folder).catch(() => [] as string[])) {
    const [language] = name.split('.xml')
    if (language !== undefined && locales.includes(language)) {
      files.set(join(folder, name), await readFile(join(folder, name), 'utf8'))
    }
  }
  for (const [name, text] of withAlternates(onlyPrefixed(files, locales), locales, defaultLocale)) {
    await writeFile(name, text)
  }
  // The module writes the index twice: sitemap.xml and sitemap_index.xml.
  for (const name of ['sitemap_index.xml', 'sitemap.xml']) {
    const path = join(publicDir, name)
    const text = await readFile(path, 'utf8').catch(() => undefined)
    if (text !== undefined) await writeFile(path, onlyLocales(text, locales))
  }
}

/**
 * Removes the pages of a section that the layer redirects without a language prefix, such as
 * /getting-started. With a prefix on every language they lead nowhere: the pages of the site are
 * all below /en-US and /de-DE, and the redirect pages carry a script that nothing needs.
 */
export async function removeUnprefixedRedirects(publicDir: string, locales: string[]): Promise<void> {
  for (const entry of await readdir(publicDir, { withFileTypes: true })) {
    if (!entry.isDirectory() || locales.includes(entry.name)) continue
    const folder = join(publicDir, entry.name)
    const files = await readdir(folder)
    if (files.length !== 1 || files[0] !== 'index.html') continue
    const text = await readFile(join(folder, 'index.html'), 'utf8')
    if (text.includes('http-equiv="refresh"')) await rm(folder, { recursive: true })
  }
}

/**
 * Writes the page of the root. The site has no language at its root, so the page leads to the first
 * page of the default language with a meta refresh and a link, which need no script. The address is
 * relative, so it holds below a base path too.
 */
export async function writeRootRedirect(
  publicDir: string,
  defaultLocale: string,
  target: string,
  title: string,
): Promise<void> {
  const to = `${defaultLocale}${target}`
  await mkdir(publicDir, { recursive: true })
  await writeFile(
    join(publicDir, 'index.html'),
    `<!DOCTYPE html><html lang="${defaultLocale}"><head><meta charset="utf-8">` +
      `<meta http-equiv="refresh" content="0; url=${to}"><meta name="robots" content="noindex">` +
      `<title>${title}</title></head><body><a href="${to}">${title}</a></body></html>\n`,
  )
}
