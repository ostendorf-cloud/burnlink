// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from 'vitest'

import { checkNotify, emptyNotifyForm, notifyRequest, type NotifyForm } from '../app/utils/notify-form'

const form = (fields: Partial<NotifyForm>): NotifyForm => ({ ...emptyNotifyForm(), ...fields })
const webhook = (fields: Partial<NotifyForm>) =>
  form({ channel: 'webhook', url: 'https://hooks.example.com/x', ...fields })
const secret = (bytes: number) => Buffer.alloc(bytes, 7).toString('base64')

describe('checkNotify', () => {
  it('accepts what the server accepts', () => {
    expect(checkNotify(emptyNotifyForm())).toBeNull()
    expect(checkNotify(webhook({}))).toBeNull()
    expect(checkNotify(webhook({ url: 'https://hooks.example.com:443/x?a=1' }))).toBeNull()
    expect(checkNotify(webhook({ secret: `whsec_${secret(24)}`, label: 'ü'.repeat(64) }))).toBeNull()
    expect(checkNotify(webhook({ secret: secret(64), label: '😀'.repeat(64) }))).toBeNull()
    expect(checkNotify(form({ channel: 'mail', address: ' me+x@example.com ' }))).toBeNull()
  })

  it('names the wrong field', () => {
    for (const url of [
      '',
      'http://hooks.example.com',
      'https:hooks.example.com',
      'https://user@hooks.example.com',
      'https://hooks.example.com/#',
      'https://hooks.example.com:8443',
      'https://hooks.example.com/a b',
      `https://hooks.example.com/${'a'.repeat(2048)}`,
    ]) {
      expect(checkNotify(webhook({ url })), url).toBe('url')
    }
    for (const value of [secret(23), secret(65), 'whsec_', 'not base64!']) {
      expect(checkNotify(webhook({ secret: value })), value).toBe('secret')
    }
    expect(checkNotify(webhook({ label: 'a'.repeat(65) }))).toBe('label')
    expect(checkNotify(webhook({ label: 'a\tb' }))).toBe('label')
    for (const address of ['', 'me', 'Me <me@example.com>', 'me@192.0.2.1', 'a@b.c,d@e.f']) {
      expect(checkNotify(form({ channel: 'mail', address })), address).toBe('address')
    }
  })
})

describe('notifyRequest', () => {
  it('holds the chosen channel only and no empty field', () => {
    const all = { url: 'https://a.example', address: 'me@example.com' }
    expect(notifyRequest(form(all))).toBeUndefined()
    expect(notifyRequest(form({ ...all, channel: 'webhook' }))).toEqual({
      webhook: { url: 'https://a.example' },
    })
    expect(notifyRequest(form({ ...all, channel: 'mail' }))).toEqual({ mail: { address: 'me@example.com' } })
    expect(notifyRequest(webhook({ secret: ' s ', label: 'Database password' }))).toEqual({
      webhook: { url: 'https://hooks.example.com/x', secret: 's', label: 'Database password' },
    })
  })
})
