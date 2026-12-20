// SPDX-License-Identifier: Apache-2.0

// A name from the sender is data: it only labels a download. Path separators and control
// characters become underscores, bidirectional controls (which can reorder the shown name) are
// dropped, and the length is capped.
const MAX_NAME = 120

function isSeparatorOrControl(char: string): boolean {
  const code = char.codePointAt(0) ?? 0
  return char === '/' || char === '\\' || code <= 0x1f || code === 0x7f
}

// U+202A to U+202E and U+2066 to U+2069.
function isBidiControl(char: string): boolean {
  const code = char.codePointAt(0) ?? 0
  return (code >= 0x202a && code <= 0x202e) || (code >= 0x2066 && code <= 0x2069)
}

export function safeName(name: string): string {
  const cleaned = [...name]
    .filter((char) => !isBidiControl(char))
    .map((char) => (isSeparatorOrControl(char) ? '_' : char))
    .join('')
    .trim()
  const capped = [...cleaned].slice(0, MAX_NAME).join('')
  return capped === '' || capped === '.' || capped === '..' ? 'secret' : capped
}
