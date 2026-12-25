// SPDX-License-Identifier: Apache-2.0

// While the scroll restoration is manual, vue-router saves scroll positions in the session storage
// and names each one after the full address. On the page of a secret that address holds the id and
// the key. Nuxt and vue-router switch to manual on their own, and a save can happen at once, also
// while the chunk of the next page is still loading or after it failed to load. So the mode is not
// reset after them: it is held at auto, and the browser keeps the scroll position.
export default defineNuxtPlugin(() => {
  window.history.scrollRestoration = 'auto'
  Object.defineProperty(window.history, 'scrollRestoration', { get: () => 'auto', set: () => {} })
})
