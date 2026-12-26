// SPDX-License-Identifier: Apache-2.0

/** The settings of the page for the legal pages. null until /config.json has answered. */
export function useRuntimeSettings() {
  const loaded = shallowRef<RuntimeSettings | null>(null)
  onMounted(async () => {
    loaded.value = await settings()
  })
  return loaded
}
