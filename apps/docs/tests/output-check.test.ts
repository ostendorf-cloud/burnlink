// SPDX-License-Identifier: Apache-2.0

import assert from 'node:assert/strict'
import { test } from 'node:test'
import { unprefixedLinks, unprefixedSitemapAddresses } from '../scripts/output-check-lib.ts'

const locales = ['en-US', 'de-DE']

test('unprefixedLinks finds an internal link without a language', () => {
  const html =
    '<a href="/en-US/guides/x">x</a><a class="c" href="/guides/y">y</a><a href="/de-DE">z</a>' +
    '<a href="https://example.com/guides">e</a><a href="#top">t</a><a href="//cdn.example.com/x">c</a>'
  assert.deepEqual(unprefixedLinks(html, locales), ['/guides/y'])
})

test('unprefixedLinks does not read the links of the head', () => {
  assert.deepEqual(unprefixedLinks('<link rel="stylesheet" href="/_nuxt/entry.css">', locales), [])
})

test('unprefixedSitemapAddresses finds an address and an alternate link without a language', () => {
  const xml =
    '<url><loc>https://x.example/en-US/a</loc><xhtml:link rel="alternate" href="https://x.example/de-DE/a" hreflang="de-DE" /></url>' +
    '<url><loc>https://x.example/b</loc><xhtml:link rel="alternate" href="https://x.example/c" hreflang="en-US" /></url>'
  assert.deepEqual(unprefixedSitemapAddresses(xml, locales), ['https://x.example/b', 'https://x.example/c'])
})
