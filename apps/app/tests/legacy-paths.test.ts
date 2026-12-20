// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from 'vitest'

import { imprintUrl, privacyUrl } from '../app/utils/legal-links'
import { legacyTarget } from '../app/utils/legacy-paths'

const id = 'AAAAAAAAAAAAAAAAAAAAAA'

describe('legacyTarget', () => {
  it.each(['en-US', 'de-DE'] as const)('maps the old addresses, preferred %s', (preferred) => {
    const cases: [string, ReturnType<typeof legacyTarget>][] = [
      ['/en', { path: '/en-US/' }],
      ['/en/', { path: '/en-US/' }],
      ['/de', { path: '/de-DE/' }],
      ['/de/', { path: '/de-DE/' }],
      ['/en/security', { path: '/en-US/security' }],
      ['/en/security/', { path: '/en-US/security' }],
      ['/de/security', { path: '/de-DE/security' }],
      [`/en/s/${id}`, { path: `/en-US/s/${id}` }],
      [`/en/s/${id}/`, { path: `/en-US/s/${id}` }],
      [`/de/s/${id}`, { path: `/de-DE/s/${id}` }],
      ['/en/imprint', { external: imprintUrl }],
      ['/de/imprint/', { external: imprintUrl }],
      ['/en/privacy', { external: privacyUrl }],
      ['/de/privacy', { external: privacyUrl }],
      ['/security', { path: `/${preferred}/security` }],
      ['/security/', { path: `/${preferred}/security` }],
      [`/s/${id}`, { path: `/${preferred}/s/${id}` }],
      [`/s/${id}/`, { path: `/${preferred}/s/${id}` }],
    ]
    for (const [path, want] of cases) expect(legacyTarget(path, preferred), path).toEqual(want)
  })

  it('uses the preferred language for a path without one', () => {
    expect(legacyTarget(`/s/${id}`, 'de-DE')).toEqual({ path: `/de-DE/s/${id}` })
  })

  it.each([
    '/',
    `/r/${id}`,
    '/en-US',
    '/en-US/',
    `/en-US/s/${id}`,
    '/de-DE/security',
    '/enx',
    '/english',
    '/enx/security',
    '/s/',
    '/s',
    `/s/${id}/extra`,
    '/security/x',
    '//',
    '/en//security',
    '',
  ])('leaves %s alone', (path) => {
    expect(legacyTarget(path, 'en-US')).toBeNull()
  })
})
