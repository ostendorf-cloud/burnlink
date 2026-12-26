// SPDX-License-Identifier: Apache-2.0

// The fields of a notification as the create form holds them. The checks here spare a round trip
// and name the wrong field. The server is the authority: it also judges the address of a webhook.
import type { Schemas } from '@burnlink/api-client'

import { decodeBase64 } from './crypto'

export interface NotifyForm {
  channel: '' | 'webhook' | 'mail'
  url: string
  secret: string
  label: string
  address: string
}

export type NotifyField = 'url' | 'secret' | 'label' | 'address'

export function emptyNotifyForm(): NotifyForm {
  return { channel: '', url: '', secret: '', label: '', address: '' }
}

const MAX_URL = 2048
const MAX_LABEL = 64
const MAX_ADDRESS = 254
const MAX_LOCAL_PART = 64

const ADDRESS =
  /^[A-Za-z0-9!#$%&'*+/=?^_`{|}~-]+(\.[A-Za-z0-9!#$%&'*+/=?^_`{|}~-]+)*@[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*$/
const IPV4 = /^\d+\.\d+\.\d+\.\d+$/

function validURL(value: string): boolean {
  if (value.length > MAX_URL || !/^https:\/\/[\x21-\x7e]+$/i.test(value) || value.includes('#')) {
    return false
  }
  try {
    // A port of 443 is the default of https and reads as empty.
    const url = new URL(value)
    return url.hostname !== '' && url.username === '' && url.password === '' && url.port === ''
  } catch {
    return false
  }
}

function validSecret(value: string): boolean {
  try {
    const length = decodeBase64(value.replace(/^whsec_/, '')).length
    return length >= 24 && length <= 64
  } catch {
    return false
  }
}

function validAddress(value: string): boolean {
  if (value.length > MAX_ADDRESS || !ADDRESS.test(value)) return false
  const [local = '', domain = ''] = value.split('@')
  return local.length <= MAX_LOCAL_PART && !IPV4.test(domain)
}

/** checkNotify returns the first wrong field of the chosen channel, or null. */
export function checkNotify(form: NotifyForm): NotifyField | null {
  if (form.channel === 'mail') return validAddress(form.address.trim()) ? null : 'address'
  if (form.channel !== 'webhook') return null
  if (!validURL(form.url.trim())) return 'url'
  if (form.secret.trim() !== '' && !validSecret(form.secret.trim())) return 'secret'
  // Counted in characters, not in UTF-16 units. A control character is refused.
  if ([...form.label].length > MAX_LABEL || /\p{Cc}/u.test(form.label)) return 'label'
  return null
}

/** notifyRequest is the notify field of the create request, or undefined without a channel. */
export function notifyRequest(form: NotifyForm): Schemas['Notify'] | undefined {
  if (form.channel === 'mail') return { mail: { address: form.address.trim() } }
  if (form.channel !== 'webhook') return undefined
  const webhook: Schemas['NotifyWebhook'] = { url: form.url.trim() }
  if (form.secret.trim() !== '') webhook.secret = form.secret.trim()
  if (form.label !== '') webhook.label = form.label
  return { webhook }
}
