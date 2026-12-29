// SPDX-License-Identifier: Apache-2.0

// In duxt 0.29.0 Nuxt can fetch the new navigation key before the layer updates its locale.
// Refresh the tree after the layer effect runs so it uses the new titles.
export default defineNuxtPlugin({
  name: 'navigation-language',
  setup(app) {
    app.hook('i18n:localeSwitched', async () => {
      if (app.isHydrating) return
      await nextTick()
      const keys = Object.keys(app._asyncData).filter((key) => key.startsWith('duxt-navigation-'))
      if (keys.length) await app.runWithContext(() => refreshNuxtData(keys))
    })
  },
})
