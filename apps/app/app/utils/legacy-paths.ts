// SPDX-License-Identifier: Apache-2.0

import { imprintUrl, privacyUrl } from './legal-links'

export type LegacyLocale = 'en-US' | 'de-DE'
export type LegacyTarget = { path: string } | { external: string } | null

const languages: Record<string, LegacyLocale> = { en: 'en-US', de: 'de-DE' }

// Maps an address of the older sites to its address now. It sees the path only: the caller keeps
// the query and the fragment, which holds the key of a secret link. A path that is not an old
// address gives null.
export function legacyTarget(path: string, preferred: LegacyLocale): LegacyTarget {
  // One trailing slash is accepted.
  const trimmed = path.length > 1 && path.endsWith('/') ? path.slice(0, -1) : path
  if (!trimmed.startsWith('/')) return null
  const segments = trimmed.slice(1).split('/')
  if (segments.length > 1 && segments.includes('')) return null

  const first = segments[0] ?? ''
  const language = languages[first]
  if (language) {
    const rest = segments.slice(1)
    if (rest.length === 1 && rest[0] === 'imprint') return { external: imprintUrl }
    if (rest.length === 1 && rest[0] === 'privacy') return { external: privacyUrl }
    return { path: `/${language}${rest.length > 0 ? `/${rest.join('/')}` : '/'}` }
  }
  if (segments.length === 1 && first === 'security') return { path: `/${preferred}/security` }
  if (segments.length === 2 && first === 's' && segments[1] !== '') {
    return { path: `/${preferred}/s/${segments[1]}` }
  }
  return null
}
