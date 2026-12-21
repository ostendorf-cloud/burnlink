// SPDX-License-Identifier: Apache-2.0

import assert from 'node:assert/strict'
import { mkdir, mkdtemp, readdir, readFile, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import {
  onlyLocales,
  onlyPrefixed,
  pageOf,
  removeUnprefixedRedirects,
  withAlternates,
  writeRootRedirect,
} from '../build/sitemap-alternates.ts'

const locales = ['en-US', 'de-DE']
const o = 'https://__ss_origin__.invalid'

const entry = (loc: string, links = '') => `<url>\n        <loc>${loc}</loc>${links}\n    </url>`

test('pageOf names the page and its language, also with doubled base paths', () => {
  assert.deepEqual(pageOf(`${o}/__ss_base__/__ss_base__/de-DE/guides/x`, locales), {
    key: `${o}/guides/x`,
    locale: 'de-DE',
  })
  assert.deepEqual(pageOf(`${o}/en-US/guides/x`, locales), { key: `${o}/guides/x`, locale: 'en-US' })
  assert.deepEqual(pageOf(`${o}/de-DE`, locales), { key: o, locale: 'de-DE' })
})

test('pageOf gives no language to an address without a prefix', () => {
  assert.equal(pageOf(`${o}/guides/x`, locales).locale, undefined)
  assert.equal(pageOf(`${o}/`, locales).locale, undefined)
  assert.equal(pageOf(`${o}/api`, locales).locale, undefined)
})

test('onlyPrefixed drops every address without a language prefix', () => {
  const files = new Map([
    [
      'en',
      `<urlset>\n    ${entry(`${o}/`)}\n    ${entry(`${o}/guides/x`)}\n    ${entry(`${o}/en-US/guides/x`)}\n</urlset>`,
    ],
  ])
  const text = onlyPrefixed(files, locales).get('en') ?? ''
  assert.doesNotMatch(text, new RegExp(`<loc>${o}/</loc>`))
  assert.doesNotMatch(text, new RegExp(`<loc>${o}/guides/x</loc>`))
  assert.match(text, new RegExp(`<loc>${o}/en-US/guides/x</loc>`))
})

test('withAlternates gives every address the links of all its languages and x-default', () => {
  const files = new Map([
    ['en', `<urlset>${entry(`${o}/en-US/api/auth`)}${entry(`${o}/en-US/guides/x`)}</urlset>`],
    ['de', `<urlset>${entry(`${o}/de-DE/api/auth`)}</urlset>`],
  ])
  const out = withAlternates(files, locales, 'en-US')
  const english = out.get('en') ?? ''
  assert.match(english, new RegExp(`href="${o}/de-DE/api/auth" hreflang="de-DE"`))
  assert.match(english, new RegExp(`href="${o}/en-US/api/auth" hreflang="x-default"`))
  assert.match(english, new RegExp(`href="${o}/en-US/api/auth" hreflang="en-US"`))
  // A page without a German version has no German link.
  const guide = english.split('</url>')[1] ?? ''
  assert.doesNotMatch(guide, /de-DE/)
  assert.match(out.get('de') ?? '', new RegExp(`href="${o}/en-US/api/auth" hreflang="en-US"`))
})

test('onlyLocales keeps the sitemaps of the languages of the site', () => {
  const sitemap = (name: string) =>
    `\n    <sitemap>\n        <loc>${o}/__sitemap__/${name}.xml</loc>\n    </sitemap>`
  const index = `<sitemapindex>${['en-GB', 'en-US', 'de-DE', 'pt-PT'].map(sitemap).join('')}\n</sitemapindex>`
  const fixed = onlyLocales(index, locales)
  assert.match(fixed, /en-US/)
  assert.match(fixed, /de-DE/)
  assert.doesNotMatch(fixed, /en-GB|pt-PT/)
})

test('writeRootRedirect writes a page with a meta refresh and a link, and no script', async () => {
  const dir = await mkdtemp(join(tmpdir(), 'docs-root-'))
  await writeRootRedirect(dir, 'en-US', '/getting-started/what-is-burnlink', 'burnlink')
  const html = await readFile(join(dir, 'index.html'), 'utf8')
  assert.match(html, /http-equiv="refresh" content="0; url=en-US\/getting-started\/what-is-burnlink"/)
  assert.match(html, /<a href="en-US\/getting-started\/what-is-burnlink">/)
  assert.doesNotMatch(html, /<script/)
})

test('removeUnprefixedRedirects removes a redirect folder without a prefix and keeps the rest', async () => {
  const dir = await mkdtemp(join(tmpdir(), 'docs-redirects-'))
  const redirect = '<html><head><meta http-equiv="refresh" content="0; url=/en-US/x"></head></html>'
  for (const name of ['guides', 'en-US', '_nuxt']) await mkdir(join(dir, name))
  await writeFile(join(dir, 'guides', 'index.html'), redirect)
  await writeFile(join(dir, 'en-US', 'index.html'), redirect)
  await writeFile(join(dir, '_nuxt', 'entry.js'), '')
  await removeUnprefixedRedirects(dir, locales)
  assert.deepEqual((await readdir(dir)).sort(), ['_nuxt', 'en-US'])
})
