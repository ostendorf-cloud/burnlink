// SPDX-License-Identifier: Apache-2.0

import assert from 'node:assert/strict'
import { test } from 'node:test'
import { drawerStyle, styleOf } from '../build/drawer-style.ts'

test('styleOf returns the text of the style element', () => {
  const source = `e.appendChild(document.createTextNode('[data-drawer]{color:red}')),document.head.appendChild(e)`
  assert.equal(styleOf(source), '[data-drawer]{color:red}')
})

test('styleOf throws when the source adds no style element', () => {
  assert.throws(() => styleOf('export const a = 1'), /no longer adds a style element/)
})

test('styleOf rejects escaped text that would have a different hash in the browser', () => {
  const source = String.raw`document.createTextNode('body{\\ncolor:red}')`
  assert.throws(() => styleOf(source), /no longer adds a style element/)
})

test('drawerStyle finds the style of the installed package', () => {
  assert.match(drawerStyle(), /\{[^}]+\}/)
})
