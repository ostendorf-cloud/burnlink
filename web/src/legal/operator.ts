// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

import { inject, type InjectionKey } from 'vue'

/**
 * The operator of this site: the person or company the imprint names and the privacy text names
 * as the controller. No fact of it lives in this repository. The deployment supplies it through
 * the OPERATOR_ variables, the server writes it into the meta tag of each legal page, and
 * `readOperator` reads it back. The shape is the JSON of govue's `operator.Operator`.
 */
export interface Operator {
  name: string
  street: string
  postalCode: string
  city: string
  email: string
  country?: string
  phone?: string
  representative?: string
  register?: string
  vatId?: string
  contentResponsible?: string
  dataProtection?: string
}

/**
 * The token the build holds as the content of the operator meta tag. The server replaces it with
 * the operator, escaped. cmd/burnlink/legal.go names the same token.
 */
export const OPERATOR_PLACEHOLDER = '__BURNLINK_OPERATOR__'

/** The name of the meta tag that carries the operator. */
export const OPERATOR_META = 'operator'

/**
 * The text of the tag in the build template, which the prerender swaps for the meta tag in the
 * four legal pages only. The app page and its index.html carry no operator.
 */
export const OPERATOR_TEMPLATE_MARK = '<!--operator-->'

/** The meta tag the prerender writes in place of OPERATOR_TEMPLATE_MARK. */
export const OPERATOR_TAG = `<meta name="${OPERATOR_META}" content="${OPERATOR_PLACEHOLDER}">`

const TOKEN_PREFIX = '__GOVUE_OPERATOR_'

/** The optional fields, each of which has a line of its own in the prerender. */
export type OptionalKey =
  | 'country'
  | 'phone'
  | 'representative'
  | 'register'
  | 'vatId'
  | 'contentResponsible'
  | 'dataProtection'

/** upperSnake turns a JSON name such as vatId into VAT_ID, the way govue's `Fill` names it. */
function upperSnake(name: string): string {
  return name.replace(/[A-Z]/g, (c) => `_${c}`).toUpperCase()
}

/** The token govue's `operator.Fill` replaces with the escaped value of a field. */
export function fieldToken(name: keyof Operator): string {
  return `${TOKEN_PREFIX}${upperSnake(name)}__`
}

/** The token that opens the line of an optional field. `Fill` drops the line when it is unset. */
export function beginToken(name: OptionalKey): string {
  return `${TOKEN_PREFIX}BEGIN_${upperSnake(name)}__`
}

/** The token that closes the line of an optional field. */
export function endToken(name: OptionalKey): string {
  return `${TOKEN_PREFIX}END_${upperSnake(name)}__`
}

/**
 * The operator of the prerender: every field holds its token, so the pages print the tokens and
 * the server fills them at start. No fact is part of the build. The pages render this object in
 * token mode: an optional line sits between its begin and end token, and the editorial section,
 * the email and the phone print as plain text, because a token must sit in text and never in an
 * attribute or in a choice between two texts.
 */
export const TOKEN_OPERATOR: Operator = Object.freeze({
  name: fieldToken('name'),
  street: fieldToken('street'),
  postalCode: fieldToken('postalCode'),
  city: fieldToken('city'),
  email: fieldToken('email'),
  country: fieldToken('country'),
  phone: fieldToken('phone'),
  representative: fieldToken('representative'),
  register: fieldToken('register'),
  vatId: fieldToken('vatId'),
  contentResponsible: fieldToken('contentResponsible'),
  dataProtection: fieldToken('dataProtection'),
})

/** True for the prerender's operator, whose values are tokens. */
export function isTokenOperator(operator: Operator | null): boolean {
  return operator === TOKEN_OPERATOR
}

const REQUIRED = ['name', 'street', 'postalCode', 'city', 'email'] as const
const OPTIONAL = [
  'country',
  'phone',
  'representative',
  'register',
  'vatId',
  'contentResponsible',
  'dataProtection',
] as const

/**
 * The operator the page carries, or null. Null covers a page without the tag, a tag the server
 * did not fill (the placeholder is still there), JSON that does not parse and an operator that
 * misses a required value. A page then shows no operator line and no placeholder text. The
 * server refuses to start without a valid operator, so null is the prerender, a test or a page
 * served by something else.
 */
export function readOperator(doc: Document = document): Operator | null {
  const raw = doc.querySelector(`meta[name="${OPERATOR_META}"]`)?.getAttribute('content')
  if (!raw || raw === OPERATOR_PLACEHOLDER) return null
  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return null
  }
  if (typeof parsed !== 'object' || parsed === null) return null
  const record = parsed as Record<string, unknown>
  const operator: Record<string, string> = {}
  for (const key of REQUIRED) {
    const value = record[key]
    if (typeof value !== 'string' || value === '') return null
    operator[key] = value
  }
  for (const key of OPTIONAL) {
    const value = record[key]
    if (typeof value === 'string' && value !== '') operator[key] = value
  }
  return operator as unknown as Operator
}

/**
 * The key main.ts provides the operator under. An app without a provider, such as the prerender,
 * gets null.
 */
export const OPERATOR_KEY: InjectionKey<Operator | null> = Symbol('operator')

/** The operator of the page, or null when there is none. */
export function useOperator(): Operator | null {
  return inject(OPERATOR_KEY, null)
}

/**
 * A tel: link target for a phone number as written: digits and a leading plus, nothing else.
 * Null when the number holds no digit.
 */
export function phoneHref(phone: string): string | null {
  const digits = phone.replace(/[^\d+]/g, '').replace(/(?!^)\+/g, '')
  return /\d/.test(digits) ? `tel:${digits}` : null
}

/**
 * The keys under which a visitor's browser keeps a choice in its local storage, named in the
 * privacy text. Both come from govue: the language switch of the legal pages and the theme
 * switch of the app pages write them. This site sets no cookie.
 */
export const STORAGE = {
  languageKey: 'govue-language',
  themeKey: 'govue-theme',
} as const
