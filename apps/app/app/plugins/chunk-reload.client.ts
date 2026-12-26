// SPDX-License-Identifier: Apache-2.0

import { START_LOCATION } from 'vue-router'

// Recovers from a page whose files are gone, for example after a deployment. The plugin of Nuxt
// writes the full address into the session storage before it reloads, and on the page of a secret
// that address holds the id and the key. This one stores nothing.
export default defineNuxtPlugin((nuxtApp) => {
  const router = useRouter()
  const failed = useLoadFailed()
  const chunkErrors = new WeakSet<object>()

  nuxtApp.hook('app:chunkError', ({ error }) => {
    chunkErrors.add(error)
  })

  router.onError((error, to, from) => {
    if (!chunkErrors.has(error)) return
    if (from === START_LOCATION) {
      // A reload by itself could repeat forever: the error page offers a button instead.
      failed.value = true
      return
    }
    window.location.assign(router.resolve(to).href)
  })

  // The i18n module navigates once more when the app starts, also after the first navigation failed.
  // That would take the link out of the address, and a reload could not bring it back.
  router.beforeEach((_to, from) => {
    if (failed.value && from === START_LOCATION) return false
  })
})
