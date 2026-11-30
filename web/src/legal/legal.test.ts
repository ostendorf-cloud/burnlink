// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

import { render, screen } from '@testing-library/vue'
import { createGovueI18n } from '@ostendorf-cloud/govue'
import { describe, expect, it } from 'vitest'

import { files, ORIGIN } from '../site'
import LegalView from './LegalView.vue'
import { OPERATOR } from './operator'
import { legalPageForPath } from './pages'

function mount(page: 'imprint' | 'privacy', locale: 'de' | 'en') {
  return render(LegalView, {
    props: { page },
    global: { plugins: [createGovueI18n({ locale, detect: false })] },
  })
}

const dispute = /Verbraucherstreit|Schlichtung|dispute resolution|arbitration/i

describe('legal pages', () => {
  it.each(['de', 'en'] as const)(
    'the %s imprint names the operator and no dispute section',
    (locale) => {
      const { container } = mount('imprint', locale)

      const text = container.textContent ?? ''
      for (const fact of [
        OPERATOR.name,
        OPERATOR.street,
        `${OPERATOR.postalCode} ${OPERATOR.city}`,
        OPERATOR.vatId,
      ]) {
        expect(text).toContain(fact)
      }
      expect(screen.getByRole('link', { name: OPERATOR.email })).toHaveAttribute(
        'href',
        `mailto:${OPERATOR.email}`,
      )
      expect(screen.getByRole('link', { name: OPERATOR.phone })).toHaveAttribute(
        'href',
        OPERATOR.phoneHref,
      )
      expect(text).not.toMatch(dispute)
      expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1)
    },
  )

  it.each([
    ['de', ['Kontakt', 'Umsatzsteuer-ID', 'Redaktionell verantwortlich nach § 18 Abs. 2 MStV']],
    ['en', ['Contact', 'VAT ID', 'Editorially responsible under Section 18(2)']],
  ] as const)(
    'the %s imprint has the sections of the ostendorf.tech imprint',
    (locale, headings) => {
      const { container } = mount('imprint', locale)

      const found = [...container.querySelectorAll('h2')].map((h) => h.textContent?.trim() ?? '')
      for (const heading of headings) {
        expect(found.some((h) => h.startsWith(heading))).toBe(true)
      }
      expect(found).toHaveLength(headings.length)
    },
  )

  it.each([
    ['de', 'Rechtlich verbindlich ist die deutsche Fassung.'],
    ['en', 'The German version is the legally binding one.'],
  ] as const)('the %s imprint says that the German text is the binding one', (locale, sentence) => {
    const { container } = mount('imprint', locale)

    expect((container.textContent ?? '').replace(/\s+/g, ' ')).toContain(sentence)
  })

  it.each(['de', 'en'] as const)(
    'the %s privacy text states what is counted and links the security page',
    (locale) => {
      const { container } = mount('privacy', locale)

      const text = container.textContent ?? ''
      expect(text).toContain('/r/{id}')
      expect(text).toContain('/s/{id}')
      expect(text).toContain('/api')
      expect(text).toContain('48')
      expect(text).toContain('Umami')
      expect(text).toContain('info@burnlink.de')
      expect(text).not.toMatch(dispute)
      const security = container.querySelector('main a[href="/security"]')
      expect(security).not.toBeNull()
    },
  )

  it.each([
    [
      'de',
      /beim Laden der Seite samt Schlüssel in seinem Verlauf auf[\s\S]*löscht diesen Verlaufseintrag nicht/,
    ],
    ['en', /in its history when the page loads[\s\S]*does not delete that history entry/],
  ] as const)('the %s privacy text says the recipient history keeps the link', (locale, re) => {
    const { container } = mount('privacy', locale)

    const text = (container.textContent ?? '').replace(/\s+/g, ' ')
    expect(text).toMatch(re)
    expect(text).not.toMatch(
      /Verlauf Ihres Browsers, wenn Sie ihn dort ablegen|if you put it there/,
    )
  })

  it.each([
    [
      'de',
      [
        /E-Mail-Adresse, im Klartext/,
        /anderen Person als des Absenders/,
        /beim ersten Öffnen gelöscht, spätestens mit dem Ablauf/,
        /nie das Geheimnis, nie den Link und nichts über die Person/,
        /ausschließlich über eine verschlüsselte Verbindung/,
        /Die Adresse wird nicht protokolliert/,
        /im Datenspeicher des Dienstes \(Redis oder Valkey\)/,
        /Hashwert mit einem geheimen Schlüssel des Betreibers/,
        /Zähler werden nach höchstens einer Stunde gelöscht/,
      ],
    ],
    [
      'en',
      [
        /e-mail address the sender entered, in plain text/,
        /someone other than the sender/,
        /deleted when the secret is first opened, and at the latest when it expires/,
        /never the secret, never the link and nothing about the person who opened it/,
        /only over an encrypted connection/,
        /The address is not logged/,
        /in the service's data store \(Redis or Valkey\)/,
        /hash value with a secret key held by the operator/,
        /counts are deleted after one hour at most/,
      ],
    ],
  ] as const)('the %s privacy text states what a notification mail stores', (locale, facts) => {
    const { container } = mount('privacy', locale)

    const text = (container.textContent ?? '').replace(/\s+/g, ' ')
    for (const fact of facts) expect(text).toMatch(fact)
  })

  it('the English pages point to the binding German text', () => {
    mount('imprint', 'en')
    expect(screen.getByRole('link', { name: /German version/ })).toHaveAttribute(
      'href',
      '/de/imprint',
    )
  })

  it.each([
    ['de', 'imprint', '/de/imprint', '/de/privacy'],
    ['en', 'privacy', '/en/imprint', '/en/privacy'],
  ] as const)(
    'the footer of %s %s links both legal pages of its language',
    (locale, page, imprint, privacy) => {
      const { container } = mount(page, locale)

      const footer = container.querySelector('footer nav')
      expect(footer).not.toBeNull()
      if (!footer) return
      expect(footer.querySelector(`a[href="${imprint}"]`)).not.toBeNull()
      expect(footer.querySelector(`a[href="${privacy}"]`)).not.toBeNull()
      expect(footer.querySelector('a[href$="/terms"]')).toBeNull()
    },
  )

  it('tells a legal path from every other path', () => {
    expect(legalPageForPath('/de/imprint')).toBe('imprint')
    expect(legalPageForPath('/en/privacy')).toBe('privacy')
    for (const path of [
      '/',
      '/security',
      '/r/abc',
      '/de/terms',
      '/fr/imprint',
      '/de/imprint/',
      '/imprint',
    ]) {
      expect(legalPageForPath(path)).toBeNull()
    }
  })
})

describe('prerender file list', () => {
  const template = [
    '<!doctype html><html lang="en"><head><!--app-head--></head>',
    '<body><div id="app"><!--app-html--></div></body></html>',
  ].join('')

  it('holds the four legal pages, the sitemap and robots, and no terms page', async () => {
    const list = await files(template)

    expect(list.map((f) => f.path).sort()).toEqual([
      'de/imprint/index.html',
      'de/privacy/index.html',
      'en/imprint/index.html',
      'en/privacy/index.html',
      'robots.txt',
      'sitemap.xml',
    ])
    const sitemap = list.find((f) => f.path === 'sitemap.xml')?.content ?? ''
    expect(sitemap).not.toContain('terms')
    expect(sitemap).toContain(`${ORIGIN}/de/imprint`)
    const robots = list.find((f) => f.path === 'robots.txt')?.content ?? ''
    expect(robots).toContain(`Sitemap: ${ORIGIN}/sitemap.xml`)
    for (const line of ['Disallow: /r/', 'Disallow: /s/', 'Disallow: /api/']) {
      expect(robots.split('\n')).toContain(line)
    }
    expect(robots.split('\n')).not.toContain('Allow: /')
    expect(robots.split('\n')).toContain('Allow: /en/privacy')
  })
})
