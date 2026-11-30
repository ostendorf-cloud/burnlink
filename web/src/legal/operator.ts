// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

/**
 * The operator of this site: the facts the imprint and the privacy text both name. One place,
 * so the two texts and their languages cannot disagree. The address, the phone number and the
 * VAT ID are the owner's published business data.
 */
export const OPERATOR = {
  name: 'Simon Ostendorf',
  street: 'Frankenstr. 8',
  postalCode: '52070',
  city: 'Aachen',
  country: 'Germany',
  phone: '+49 1573 0971784',
  phoneHref: 'tel:+4915730971784',
  email: 'info@burnlink.de',
  vatId: 'DE362164357',
} as const

/**
 * The keys under which a visitor's browser keeps a choice in its local storage, named in the
 * privacy text. Both come from govue: the language switch of the legal pages and the theme
 * switch of the app pages write them. This site sets no cookie.
 */
export const STORAGE = {
  languageKey: 'govue-language',
  themeKey: 'govue-theme',
} as const
