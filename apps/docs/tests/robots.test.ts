// SPDX-License-Identifier: Apache-2.0

import assert from 'node:assert/strict'
import { test } from 'node:test'
import { robotsTxt } from '../build/robots.ts'

test('robotsTxt allows everything and names the sitemap of the site', () => {
  const lines = robotsTxt('https://docs.example.com').split('\n')
  assert.ok(lines.includes('User-agent: *'))
  assert.ok(lines.includes('Allow: /'))
  assert.deepEqual(
    lines.filter((line) => line.startsWith('Sitemap:')),
    ['Sitemap: https://docs.example.com/sitemap_index.xml'],
  )
})

test('robotsTxt disallows nothing', () => {
  assert.doesNotMatch(robotsTxt('https://docs.example.com'), /Disallow/)
})
