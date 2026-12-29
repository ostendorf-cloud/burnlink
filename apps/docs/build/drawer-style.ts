// SPDX-License-Identifier: Apache-2.0

// vaul-vue, the drawer of the duxt layer, adds a style element when its module loads. The policy of
// the image allows only styles whose hash is in the page, so the page holds a copy of the text.
import { readFileSync, realpathSync } from 'node:fs'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const styleText = /createTextNode\('([^'\\]*)'\)/

/** The text of the style element in the source of vaul-vue. */
export function styleOf(source: string): string {
  const text = styleText.exec(source)?.[1]
  if (!text)
    throw new Error(
      'vaul-vue no longer adds a style element with literal CSS: update or remove build/drawer-style.ts',
    )
  return text
}

/** The style of the installed vaul-vue. Only the layer depends on it, so it is resolved from there. */
export function drawerStyle(): string {
  const layer = realpathSync(
    fileURLToPath(new URL('../node_modules/@kirchdev/duxt/package.json', import.meta.url)),
  )
  return styleOf(
    readFileSync(
      createRequire(layer)
        .resolve('vaul-vue')
        .replace(/index\.umd\.cjs$/, 'index.js'),
      'utf8',
    ),
  )
}
