// SPDX-License-Identifier: Apache-2.0
import { nextTick } from 'vue'

/**
 * returnFocus puts the focus back after a call. The control that was pressed was locked or replaced
 * while the call ran, which drops the focus to the page. A focus the visitor has moved somewhere
 * else in the meantime stays there.
 */
export async function returnFocus(target: () => Element | null): Promise<void> {
  await nextTick()
  if (document.activeElement !== null && document.activeElement !== document.body) return
  const element = target()
  if (element instanceof HTMLElement) element.focus()
}
