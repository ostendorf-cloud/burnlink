// SPDX-License-Identifier: Apache-2.0

import type { LegacyLocale } from '~/utils/legacy-paths'

// Old addresses move to the new ones in the browser, with the query and the fragment, so a secret
// link that is already shared keeps its key. The id is not logged and goes nowhere else.
export default defineNuxtRouteMiddleware((to) => {
  const { getBrowserLocale } = useNuxtApp().$i18n
  const known = (code: string | null | undefined): code is LegacyLocale =>
    code === 'en-US' || code === 'de-DE'
  const stored = useCookie('burnlink_locale').value
  const browser = getBrowserLocale()
  const preferred: LegacyLocale = known(stored) ? stored : known(browser) ? browser : 'en-US'

  const target = legacyTarget(to.path, preferred)
  if (!target) return
  if ('external' in target) return navigateTo(target.external, { external: true, replace: true })
  return navigateTo(
    { path: target.path, query: to.query, hash: to.hash },
    { replace: true, redirectCode: 308 },
  )
})
