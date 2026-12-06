// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

import { cleanup, fireEvent, render, screen } from '@testing-library/vue'
import { createGovueI18n } from '@ostendorf-cloud/govue'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { FIXTURE_OPERATOR, provideOperator } from './fixture'
import LegalView from './LegalView.vue'
import { STORAGE, type Operator } from './operator'

// The privacy text is checked clause by clause. A clause is a whole sentence of the text, so a
// reworded or dropped claim fails here and the owner sees it in the diff of this file.

function mount(locale: 'de' | 'en', operator: Operator = FIXTURE_OPERATOR) {
  const { container } = render(LegalView, {
    props: { page: 'privacy' },
    global: {
      plugins: [createGovueI18n({ locale, detect: false })],
      provide: provideOperator(operator),
    },
  })
  return container
}

function textOf(container: Element): string {
  return (container.textContent ?? '').replace(/\s+/g, ' ')
}

const headings = {
  de: {
    h2: [
      '1. Datenschutz auf einen Blick',
      '2. Hosting',
      '3. Allgemeine Hinweise und Pflichtinformationen',
      '4. Datenerfassung auf dieser Website',
    ],
    h3Section4: [
      'Cookies',
      'Lokaler Speicher (Sprache und Farbdarstellung)',
      'Link und Schlüssel im Browser',
      'Verschlüsselte Geheimnisse',
      'Benachrichtigung beim Abruf',
      'Server-Log-Dateien',
      'Ratenbegrenzung',
      'Besucherstatistik mit Umami',
      'Anfrage per E-Mail oder Telefon',
    ],
  },
  en: {
    h2: [
      '1. Data protection at a glance',
      '2. Hosting',
      '3. General information and mandatory information',
      '4. Data collection on this website',
    ],
    h3Section4: [
      'Cookies',
      'Local storage (language and colour scheme)',
      'Link and key in the browser',
      'Encrypted secrets',
      'Notification when a secret is opened',
      'Server log files',
      'Rate limiting',
      'Visitor statistics with Umami',
      'Enquiry by email or phone',
    ],
  },
} as const

describe('privacy text', () => {
  afterEach(() => {
    localStorage.clear()
  })

  it.each(['de', 'en'] as const)(
    'the %s text has the sections of the ostendorf.tech text',
    (locale) => {
      const container = mount(locale)

      const h2 = [...container.querySelectorAll('h2')].map((h) => h.textContent?.trim())
      expect(h2).toEqual(headings[locale].h2)

      const h3 = [...container.querySelectorAll('h3')].map((h) => h.textContent?.trim() ?? '')
      const start = h3.indexOf(headings[locale].h3Section4[0])
      expect(h3.slice(start)).toEqual(headings[locale].h3Section4)
    },
  )

  it.each([
    [
      'de',
      [
        'Diese Website setzt keine Cookies.',
        'Die einzige Ausnahme von der Weitergabe an Dritte ist die Benachrichtigung, die der Absender eines Geheimnisses ausdrücklich wünscht',
        'Die Website und der Datenspeicher, in dem verschlüsselte Geheimnisse bis zu ihrem Abruf liegen, werden auf eigener Hardware in Deutschland betrieben.',
        'Der Server kann die Daten nicht entschlüsseln',
        'Der Server erhält deshalb weder einen Schlüssel noch einen Klartext, auch keine Passphrase, keinen Dateinamen und keinen Dateiinhalt.',
        'Gespeichert wird in einem Redis-kompatiblen Speicher (Valkey), der zum Dienst gehört.',
        'Mehr als 30 Tage lässt der Dienst nicht zu.',
        'Abgelaufene und geöffnete Geheimnisse sind im Datenspeicher nicht zu unterscheiden.',
        'Die Speicherung erfolgt auf Grundlage von Art. 6 Abs. 1 lit. b DSGVO.',
        'Die Verarbeitung der Zieladresse erfolgt auf Grundlage von Art. 6 Abs. 1 lit. f DSGVO.',
        'Der Empfänger der Anfrage ist der Betreiber des vom Absender gewählten Dienstes.',
        'Passt eine Anfrage zu keinem Muster, steht dort „unmatched“.',
        'Nicht erfasst werden im Zugriffsprotokoll der Anwendung der Browsertyp Ihres Geräts (User-Agent) und eine etwaige Referrer-URL.',
        'Die Anfragezeile enthält den Pfad. Das Protokoll des Ingress enthält deshalb die Kennung eines Links',
        'Den Schlüssel hinter dem Zeichen # sendet Ihr Browser nicht, er steht in keinem der beiden Protokolle.',
        'spätestens nach 30 Tagen automatisch gelöscht.',
        'Dieser Zähler existiert ausschließlich im Arbeitsspeicher unseres Servers.',
        'Bei IPv6 zählt er je Netz, nach den ersten 64 Bit der Adresse.',
        'Gezählt wird, nachdem eine HTML-Seite erfolgreich ausgeliefert wurde (Statuscode 200).',
        'IP-Adresse, gekürzt auf das Netz /24 (IPv4) bzw. /48 (IPv6); die vollständige IP-Adresse erhält Umami nicht',
        'Die Statistikdaten werden nach 14 Monaten automatisch gelöscht. In den Sicherungskopien der Datenbank bleiben sie danach noch bis zu 15 Tage erhalten.',
        `unter dem Schlüssel „${STORAGE.languageKey}“`,
        `unter dem Schlüssel „${STORAGE.themeKey}“`,
        'Beide Wahlen werden nicht an unseren Server gesendet.',
        'Die Seite eines Anfrage-Links (/r/{id}) öffnet beim Laden die IndexedDB-Datenbank „burnlink-request-links“ in Ihrem Browser und liest dort, ob Ihr Browser den Schlüssel zu diesem Anfrage-Link hält.',
        'Sie enthält die Schlüssel der Anfrage-Links, die Sie in diesem Browser erstellt haben.',
        'Die Startseite schreibt einen Schlüssel dorthin, sobald Sie einen Anfrage-Link erstellt haben.',
        'Hält Ihr Browser den Schlüssel, öffnet die Seite außerdem die Datenbank „burnlink-request-link-submissions“.',
        'Die Datenbank speichert sie entschlüsselt, als Text oder als Dateiname, Dateityp und Dateidaten, und jeder mit Zugriff auf dieses Browserprofil kann sie lesen.',
        'Darüber hinaus speichern wir zurzeit, außer in den Datenbanken, die der folgende Abschnitt zu Link und Schlüssel nennt, keine weiteren Informationen in Ihrem Endgerät und greifen auch auf keine anderen dort gespeicherten Informationen zu.',
        'Beide Datenbanken bleiben auf Ihrem Gerät und werden nicht an unseren Server gesendet.',
        'Sendet Ihr Browser ein Cookie namens „govue-language“, wertet der Server zuerst dieses aus, doch diese Website setzt es nie.',
      ],
    ],
    [
      'en',
      [
        'This website sets no cookies.',
        'The only exception to this is the notification that the sender of a secret explicitly asks for',
        'The website and the data store in which encrypted secrets wait until they are opened run on our own hardware in Germany.',
        'The server cannot decrypt the data',
        'The server therefore receives neither a key nor a plaintext, and no passphrase, file name or file content either.',
        'It is stored in a Redis compatible store (Valkey) that belongs to the service.',
        'The service allows no more than 30 days.',
        'An expired secret and an opened one cannot be told apart in the data store.',
        'The storage is based on Art. 6(1)(b) GDPR.',
        'The target address is processed on the basis of Art. 6(1)(f) GDPR.',
        'The recipient of the request is the operator of the service the sender chose.',
        'If a request matches no pattern, “unmatched” is recorded.',
        "The application's access log does not record your device's browser type (user agent) or any referrer URL.",
        'The request line contains the path. The ingress log therefore contains the id of a link',
        'Your browser does not send the key after the # character, so it is in neither log.',
        'deleted automatically after 30 days at the latest.',
        'This counter exists only in the memory of our server.',
        'For IPv6 it counts per network, by the first 64 bits of the address.',
        'A page view is counted after an HTML page was delivered successfully (status code 200).',
        'IP address, shortened to the network /24 (IPv4) or /48 (IPv6); Umami does not receive the full IP address',
        'The statistics data is deleted automatically after 14 months. It remains in the database backups for up to 15 days after that.',
        `under the key “${STORAGE.languageKey}”`,
        `under the key “${STORAGE.themeKey}”`,
        'Neither choice is sent to our server.',
        'When it loads, the page of a request link (/r/{id}) opens the IndexedDB database “burnlink-request-links” in your browser and reads there whether your browser holds the key to this request link.',
        'It holds the keys of the request links you created in this browser.',
        'The home page writes a key there as soon as you have created a request link.',
        'If your browser holds the key, the page also opens the database “burnlink-request-link-submissions”.',
        'The database stores them decrypted, as text or as file name, file type and file data, and anyone with access to this browser profile can read them.',
        'Beyond that, except for the databases that the next section on the link and the key names, we currently store no other information on your device and access no other information stored there either.',
        'Both databases stay on your device and are not sent to our server.',
        'If your browser sends a cookie named “govue-language”, the server reads that first, but this website never sets it.',
      ],
    ],
  ] as const)('the %s text states the claims the code backs', (locale, clauses) => {
    const text = textOf(mount(locale))

    expect(clauses.filter((clause) => !text.includes(clause))).toEqual([])
  })

  it.each(['de', 'en'] as const)('the %s text names the operator as the controller', (locale) => {
    const container = mount(locale)

    const text = textOf(container)
    for (const fact of [
      FIXTURE_OPERATOR.name,
      FIXTURE_OPERATOR.street,
      `${FIXTURE_OPERATOR.postalCode} ${FIXTURE_OPERATOR.city}`,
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
  })

  it.each([
    ['de', 'Datenschutzbeauftragter:'],
    ['en', 'Data protection contact:'],
  ] as const)(
    'the %s text names dataProtection in the controller block only when set',
    (locale, label) => {
      const value = 'Fixture Privacy Contact'
      const set = mount(locale, { ...FIXTURE_OPERATOR, dataProtection: value })
      const block = set.querySelector('#responsible')?.parentElement
      expect(block?.textContent).toContain(`${label} ${value}`)
      cleanup()

      const unset = mount(locale)
      expect(textOf(unset)).not.toContain(value)
      expect(textOf(unset)).not.toContain(label)
    },
  )

  it.each([
    ['de', 'Rechtlich verbindlich ist die deutsche Fassung.'],
    ['en', 'The German version is the legally binding one.'],
  ] as const)('the %s text says that the German text is the binding one', (locale, sentence) => {
    expect(textOf(mount(locale))).toContain(sentence)
  })

  it.each([
    [
      'de',
      [
        /Allgemeine Geschäftsbedingungen/,
        /Kontaktdatei|vCard|Kontaktformular/,
        /WhatsApp|Instagram|Facebook|LinkedIn/,
        /Soziale Medien|Links zu anderen Anbietern/,
        /Nichts zeichnet auf/,
        /nicht geändert/,
        /greifen nicht auf dort gespeicherte/,
      ],
    ],
    [
      'en',
      [
        /terms and conditions|terms of service/i,
        /contact file|vCard|contact form/i,
        /WhatsApp|Instagram|Facebook|LinkedIn/,
        /Social media|Links to other providers/i,
        /Nothing records/,
        /not modified/i,
        /do not access information stored there/,
      ],
    ],
  ] as const)(
    'the %s text drops what this site does not have and no claim the server contradicts',
    (locale, forbidden) => {
      const text = textOf(mount(locale))

      for (const re of forbidden) expect(text).not.toMatch(re)
    },
  )

  it.each(['de', 'en'] as const)('the %s text sets no cookie and links no other site', (locale) => {
    const container = mount(locale)

    for (const a of container.querySelectorAll('main a[href]')) {
      const href = a.getAttribute('href') ?? ''
      expect(href).not.toMatch(/^https?:/)
    }
    expect(textOf(container)).not.toMatch(/dispute resolution|Streitbeilegung|Schlichtung/i)
  })

  it('keeps the choice of a language switch in local storage and sets no cookie', async () => {
    const container = mount('de')
    // jsdom has no navigation. The switch calls window.location.assign after it stored the choice.
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})

    const select = container.querySelector('select')
    expect(select).not.toBeNull()
    if (!select) return
    await fireEvent.update(select, 'en')

    expect(localStorage.getItem(STORAGE.languageKey)).toBe('en')
    expect(document.cookie).toBe('')
    error.mockRestore()
  })
})
