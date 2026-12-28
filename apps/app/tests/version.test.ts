// SPDX-License-Identifier: Apache-2.0
import { expect, test } from 'vitest'
import { footerVersion } from '../../version'

const label = (value: string) => `Version ${value}`

test.each(['1.2.3', '1.2.3-beta.1'])('links release %s to its tag', (value) => {
  expect(footerVersion(value, 'Development', label)).toEqual({
    kind: 'release',
    value,
    label: label(value),
    releaseNotesUrl: `https://github.com/ostendorf-cloud/burnlink/releases/tag/v${value}`,
  })
})

test.each(['', ' ', 'dev', 'v1.2.3', '1.2', '1.2.3+build'])('keeps build "%s" unlinked', (value) => {
  expect(footerVersion(value, 'Entwicklung', label)).toEqual({
    kind: 'build',
    value: 'Entwicklung',
    label: 'Entwicklung',
  })
})
