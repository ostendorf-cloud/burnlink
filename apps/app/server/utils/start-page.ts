// SPDX-License-Identifier: Apache-2.0

import type { H3Event } from 'h3'
import { startPage } from '#ui/start-page'

import { defaultLocale, locales } from '../../locales'

/** The start page of an address without a language: path is what follows the language. */
export function startPageFor(event: H3Event, title: string, path = ''): string {
  setHeader(event, 'Content-Type', 'text/html; charset=utf-8')
  const base = useRuntimeConfig(event).app.baseURL.replace(/\/+$/, '')
  return startPage({ locales, defaultLocale, title, path, base, icon: `${base}/favicon.svg` })
}
