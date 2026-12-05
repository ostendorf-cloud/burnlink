// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from 'vitest'

import { FIXTURE_OPERATOR } from './fixture'
import { OPERATOR_PLACEHOLDER, phoneHref, readOperator } from './operator'

// A document with the operator meta tag, the way the server writes it: JSON, escaped for a double
// quoted attribute. The browser unescapes the attribute, so the test sets it through the DOM.
function pageWith(content: string | null): Document {
  const doc = document.implementation.createHTMLDocument('page')
  if (content !== null) {
    const meta = doc.createElement('meta')
    meta.setAttribute('name', 'operator')
    meta.setAttribute('content', content)
    doc.head.append(meta)
  }
  return doc
}

describe('readOperator', () => {
  it('reads the operator the server wrote', () => {
    expect(readOperator(pageWith(JSON.stringify(FIXTURE_OPERATOR)))).toEqual(FIXTURE_OPERATOR)
  })

  it('reads a value with a quote, an ampersand and a tag as plain text', () => {
    const hostile = { ...FIXTURE_OPERATOR, name: 'A & B "Co" <b>' }

    expect(readOperator(pageWith(JSON.stringify(hostile)))?.name).toBe(hostile.name)
  })

  it('reads the escaped attribute the Go server writes', () => {
    // html.EscapeString of {"name":"A & B"} inside a double quoted attribute.
    const html = `<meta name="operator" content="{&#34;name&#34;:&#34;A &amp; B&#34;,&#34;street&#34;:&#34;S&#34;,&#34;postalCode&#34;:&#34;1&#34;,&#34;city&#34;:&#34;C&#34;,&#34;email&#34;:&#34;a@b.test&#34;}">`
    const doc = document.implementation.createHTMLDocument('page')
    doc.head.innerHTML = html

    expect(readOperator(doc)?.name).toBe('A & B')
  })

  it('drops an unset optional value and an unknown key', () => {
    const operator = readOperator(
      pageWith(JSON.stringify({ ...FIXTURE_OPERATOR, phone: '', extra: 'x' })),
    )

    expect(operator).not.toBeNull()
    expect(operator).not.toHaveProperty('phone')
    expect(operator).not.toHaveProperty('extra')
  })

  it.each([
    ['no tag', null],
    ['the placeholder the server did not fill', OPERATOR_PLACEHOLDER],
    ['an empty tag', ''],
    ['JSON that does not parse', '{"name":'],
    ['a JSON value that is no object', '"text"'],
    ['JSON null', 'null'],
    ['a missing required value', JSON.stringify({ ...FIXTURE_OPERATOR, city: undefined })],
    ['an empty required value', JSON.stringify({ ...FIXTURE_OPERATOR, email: '' })],
    ['a required value that is no string', JSON.stringify({ ...FIXTURE_OPERATOR, name: 7 })],
  ])('returns null for %s', (_name, content) => {
    expect(readOperator(pageWith(content))).toBeNull()
  })
})

describe('phoneHref', () => {
  it.each([
    ['+00 123 456789', 'tel:+00123456789'],
    ['(0) 123-456', 'tel:0123456'],
    ['+00 12+3', 'tel:+00123'],
  ])('turns %s into %s', (phone, href) => {
    expect(phoneHref(phone)).toBe(href)
  })

  it('returns null for a number without a digit', () => {
    expect(phoneHref('call us')).toBeNull()
  })
})
