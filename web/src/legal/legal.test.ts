// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

import { render, screen } from '@testing-library/vue'
import { createGovueI18n } from '@ostendorf-cloud/govue'
import { describe, expect, it } from 'vitest'

import { files, ORIGIN } from '../site'
import { FIXTURE_OPERATOR, provideOperator, REQUIRED_ONLY_OPERATOR } from './fixture'
import LegalView from './LegalView.vue'
import {
  beginToken,
  endToken,
  fieldToken,
  OPERATOR_PLACEHOLDER,
  OPERATOR_TAG,
  OPERATOR_TEMPLATE_MARK,
  type Operator,
} from './operator'
import { legalPageForPath } from './pages'

function mount(
  page: 'imprint' | 'privacy',
  locale: 'de' | 'en',
  operator: Operator | null = FIXTURE_OPERATOR,
) {
  return render(LegalView, {
    props: { page },
    global: {
      plugins: [createGovueI18n({ locale, detect: false })],
      provide: provideOperator(operator),
    },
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
        FIXTURE_OPERATOR.name,
        FIXTURE_OPERATOR.street,
        `${FIXTURE_OPERATOR.postalCode} ${FIXTURE_OPERATOR.city}`,
        FIXTURE_OPERATOR.country,
        FIXTURE_OPERATOR.vatId,
      ]) {
        expect(text).toContain(fact)
      }
      expect(screen.getByRole('link', { name: FIXTURE_OPERATOR.email })).toHaveAttribute(
        'href',
        `mailto:${FIXTURE_OPERATOR.email}`,
      )
      expect(screen.getByRole('link', { name: FIXTURE_OPERATOR.phone })).toHaveAttribute(
        'href',
        'tel:+00123456789',
      )
      expect(text).not.toMatch(dispute)
      expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1)
    },
  )

  it.each([
    ['de', 'imprint'],
    ['en', 'imprint'],
    ['de', 'privacy'],
    ['en', 'privacy'],
  ] as const)('the %s %s page leaves out the lines of an unset optional value', (locale, page) => {
    const { container } = mount(page, locale, REQUIRED_ONLY_OPERATOR)

    const text = container.textContent ?? ''
    expect(text).toContain(REQUIRED_ONLY_OPERATOR.name)
    expect(text).toContain(REQUIRED_ONLY_OPERATOR.email)
    for (const absent of [
      FIXTURE_OPERATOR.country,
      FIXTURE_OPERATOR.phone,
      FIXTURE_OPERATOR.vatId,
    ]) {
      expect(text).not.toContain(absent)
    }
    expect(container.querySelector('a[href^="tel:"]')).toBeNull()
    expect(text).not.toMatch(/Telefon:|Phone:|Umsatzsteuer-ID|VAT ID|undefined|null/)
  })

  // The three optional imprint fields the owner chose. The values are invented.
  it.each([
    ['de', 'representative', 'Vertretungsberechtigt', 'Fixture Representative'],
    ['en', 'representative', 'Represented by', 'Fixture Representative'],
    ['de', 'register', 'Registereintrag', 'Fixture Register XX 99999'],
    ['en', 'register', 'Register entry', 'Fixture Register XX 99999'],
  ] as const)('the %s imprint shows %s only when it is set', (locale, field, heading, value) => {
    const set = mount('imprint', locale, { ...FIXTURE_OPERATOR, [field]: value })
    const setHeadings = [...set.container.querySelectorAll('h2')].map((h) => h.textContent?.trim())
    expect(setHeadings).toContain(heading)
    expect(set.container.textContent).toContain(value)
    set.unmount()

    const unset = mount('imprint', locale, FIXTURE_OPERATOR)
    const unsetHeadings = [...unset.container.querySelectorAll('h2')].map((h) =>
      h.textContent?.trim(),
    )
    expect(unsetHeadings).not.toContain(heading)
    expect(unset.container.textContent).not.toContain(value)
  })

  it.each(['de', 'en'] as const)(
    'the %s imprint names contentResponsible in the editorial section and falls back to the operator',
    (locale) => {
      const value = 'Fixture Editor'
      const set = mount('imprint', locale, { ...FIXTURE_OPERATOR, contentResponsible: value })
      const sections = [...set.container.querySelectorAll('section')]
      const editorial = sections[sections.length - 1]
      expect(editorial.textContent).toContain(value)
      expect(editorial.textContent).toContain(FIXTURE_OPERATOR.street)
      expect(editorial.textContent).not.toContain(FIXTURE_OPERATOR.name)
      set.unmount()

      const unset = mount('imprint', locale, FIXTURE_OPERATOR)
      const fallback = [...unset.container.querySelectorAll('section')].pop()
      expect(unset.container.textContent).not.toContain(value)
      expect(fallback?.textContent).toContain(FIXTURE_OPERATOR.name)
    },
  )

  it.each(['de', 'en'] as const)(
    'the %s imprint names no operator when the page has none',
    (locale) => {
      const { container } = mount('imprint', locale, null)

      const text = container.textContent ?? ''
      expect(text).not.toContain(FIXTURE_OPERATOR.name)
      expect(text).not.toContain(OPERATOR_PLACEHOLDER)
      expect(container.querySelector('a[href^="mailto:"]')).toBeNull()
    },
  )

  it.each([
    ['de', 'imprint', 'Die Angaben zum Betreiber sind derzeit nicht verfügbar.'],
    ['en', 'imprint', 'The operator details are not available at the moment.'],
    ['de', 'privacy', 'Die Angaben zum Betreiber sind derzeit nicht verfügbar.'],
    ['en', 'privacy', 'The operator details are not available at the moment.'],
  ] as const)(
    'the %s %s page shows one visible status line and names nobody when the page has no operator',
    (locale, page, line) => {
      const { container } = mount(page, locale, null)

      const status = container.querySelectorAll('[role="status"]')
      expect(status).toHaveLength(1)
      expect(status[0]?.textContent?.trim()).toBe(line)
      expect(status[0]).not.toHaveAttribute('hidden')
      expect(container.textContent).not.toContain(FIXTURE_OPERATOR.name)
      expect(container.querySelector('a[href^="mailto:"]')).toBeNull()
    },
  )

  it.each([
    ['de', 'imprint'],
    ['en', 'imprint'],
    ['de', 'privacy'],
    ['en', 'privacy'],
  ] as const)(
    'the %s %s page shows no status line when the page has an operator',
    (locale, page) => {
      const { container } = mount(page, locale)

      expect(container.querySelector('[role="status"]')).toBeNull()
    },
  )

  it.each(['de', 'en'] as const)(
    'the %s imprint prints a value as text, never as markup',
    (locale) => {
      const hostile = { ...FIXTURE_OPERATOR, name: '<img src=x onerror=alert(1)> & "Co"' }
      const { container } = mount('imprint', locale, hostile)

      expect(container.querySelector('img')).toBeNull()
      expect(container.textContent).toContain(hostile.name)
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
      expect(text).toContain(FIXTURE_OPERATOR.email)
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
    `<!doctype html><html lang="en"><head>${OPERATOR_TEMPLATE_MARK}<!--app-head--></head>`,
    '<body><div id="app"><!--app-html--></div></body></html>',
  ].join('')

  it('puts the operator placeholder into each of the four legal pages', async () => {
    const pages = (await files(template)).filter((f) => f.path.endsWith('index.html'))

    expect(pages).toHaveLength(4)
    for (const page of pages) {
      expect(page.content).toContain(OPERATOR_TAG)
      expect(page.content).not.toContain(OPERATOR_TEMPLATE_MARK)
      expect(page.content).not.toContain(FIXTURE_OPERATOR.name)
    }
  })

  it('puts the operator tokens of operator.Fill into the text of each page', async () => {
    const pages = (await files(template)).filter((f) => f.path.endsWith('index.html'))

    for (const page of pages) {
      for (const field of ['name', 'street', 'postalCode', 'city', 'email'] as const) {
        expect(page.content).toContain(fieldToken(field))
      }
      expect(page.content).not.toContain(fieldToken('contentResponsible'))
      expect(page.content).not.toContain('mailto:')
      expect(page.content).not.toContain('tel:')
      expect(page.content).not.toContain('role="status"')
    }
    const imprint = pages.filter((f) => f.path.endsWith('imprint/index.html'))
    for (const page of imprint) {
      for (const field of ['country', 'phone', 'representative', 'register', 'vatId'] as const) {
        expect(page.content).toContain(beginToken(field))
        expect(page.content).toContain(endToken(field))
      }
    }
    for (const page of pages.filter((f) => f.path.endsWith('privacy/index.html'))) {
      expect(page.content).toContain(beginToken('dataProtection'))
      expect(page.content).toContain(endToken('dataProtection'))
    }
  })

  it('refuses a template without the operator mark', async () => {
    await expect(files('<html><head><!--app-head--></head></html>')).rejects.toThrow(
      OPERATOR_TEMPLATE_MARK,
    )
  })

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
