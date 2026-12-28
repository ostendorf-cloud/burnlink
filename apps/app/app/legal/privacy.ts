// Content, all rights reserved. See NOTICE.

import { displayName } from '../../shared/brand'

// The sections of the privacy page that only Burnlink has. The German text is the binding one. They
// describe what the app, the API and the docs store: change them with that data.

export const sectionIds = ['storage', 'link', 'secrets', 'notification', 'limits', 'docs'] as const

export type LegalLocale = 'de-DE' | 'en-US'

export interface Section {
  title: string
  /** Paragraphs, and lists as arrays, in the order of the page. */
  blocks: (string | string[])[]
}

export const privacySections: Record<LegalLocale, Record<(typeof sectionIds)[number], Section>> = {
  'de-DE': {
    storage: {
      title: 'Speicher im Browser',
      blocks: [
        'Diese Website setzt keine Cookies. Wenn Sie über den Schalter in der Kopfzeile die helle oder die dunkle Farbdarstellung wählen, speichert Ihr Browser diese Wahl im lokalen Speicher (localStorage) unter dem Schlüssel „ui-color-mode“. Wenn Sie danach „System“ wählen, löscht er den Eintrag. Wenn Sie eine Sprache wählen, speichert er sie unter dem Schlüssel „ui-locale“. Beides wird nicht an unseren Server gesendet und bleibt, bis Sie es in den Einstellungen Ihres Browsers löschen.',
        'Im Sitzungsspeicher (sessionStorage) steht der Eintrag „vue-router:scroll“. Er ist leer und bleibt, bis Sie den Tab schließen.',
        'Die Seite zum Anfordern eines Geheimnisses öffnet beim Laden die Datenbank „burnlink-requests“ (IndexedDB) in Ihrem Browser und legt sie an, wenn sie fehlt. Zu jedem Anfrage-Link, den Sie erstellen, stehen darin die ID, ein Token zum Abrufen der Antwort, der private und der öffentliche Schlüssel und die Zeitpunkte der Erstellung und des Ablaufs. Den privaten Schlüssel kann die Website verwenden, aber nicht auslesen. Er wird nie an unseren Server gesendet. Die ID und das Token vergibt unser Server. Ihr Browser sendet sie ihm, wenn Sie nach einer Antwort sehen oder sie öffnen.',
        'Die Website löscht einen Eintrag, sobald sie die Antwort abgerufen hat. Sonst löscht sie ihn, wenn Sie die Seite mehr als 24 Stunden nach dem Ablauf wieder öffnen. Wenn Sie die Datenbank selbst löschen, lassen sich ausstehende Antworten nicht mehr lesen.',
        'Die Speicherung in Ihrem Endgerät und der Zugriff darauf erfolgen auf Grundlage von § 25 Abs. 2 Nr. 2 TDDDG. Sie sind erforderlich, um die Website in der gewählten Sprache und Farbdarstellung anzuzeigen und Anfrage-Links bereitzustellen.',
        'Darüber hinaus speichert diese Website keine Informationen in Ihrem Endgerät, greift nicht auf dort gespeicherte Informationen zu und setzt kein Device-Fingerprinting ein.',
      ],
    },
    link: {
      title: 'Link und Schlüssel im Browser',
      blocks: [
        'Beim Teilen und Öffnen eines Geheimnisses hält die geöffnete Seite seinen Inhalt, den Schlüssel und eine Passphrase im Arbeitsspeicher. Sie legt nichts davon im lokalen Speicher, im Sitzungsspeicher oder in IndexedDB ab. Wenn Sie den Link kopieren, steht er in Ihrer Zwischenablage. Wenn Sie eine Datei herunterladen, speichert Ihr Browser sie auf Ihrem Gerät.',
        'Wer einen Link aufruft, dessen Browser zeichnet ihn samt Schlüssel im Verlauf auf. Nach dem Öffnen entfernt die Seite ID und Schlüssel aus der Adresszeile, aber nicht aus dem Verlauf. Einen noch nicht geöffneten Link kann daher öffnen, wer Zugriff auf diesen Browser hat.',
      ],
    },
    secrets: {
      title: 'Verschlüsselte Geheimnisse',
      blocks: [
        'Ihr Browser verschlüsselt ein Geheimnis, bevor er etwas hochlädt. Der Schlüssel steht in dem Teil des Links nach dem Zeichen #. Diesen Teil sendet ein Browser nicht an einen Server. Unser Server erhält deshalb weder den Schlüssel noch den Inhalt, die Passphrase oder einen Dateinamen.',
        'Der Server speichert in einem Redis-kompatiblen Datenspeicher, der zum Dienst gehört:',
        [
          'das verschlüsselte Geheimnis unter einer zufälligen ID, bis zum Ablauf',
          'für einen Anfrage-Link, der auf eine Antwort wartet: die ID, einen Hashwert (SHA-256) des Tokens und den Zeitpunkt des Ablaufs',
          'sobald eine Antwort eingeht, stattdessen: die verschlüsselte Antwort unter der ID und dem Hashwert',
          'nur wenn eine Benachrichtigung gewünscht ist: deren Ziel (siehe „Benachrichtigung beim Öffnen“)',
        ],
        'Beim ersten Öffnen wird ein Geheimnis oder eine Antwort in demselben Schritt ausgeliefert und gelöscht. Ungeöffnet wird es mit dem Ende seiner Gültigkeitsdauer gelöscht. Ohne andere Einstellung liegt sie zwischen einer Minute und sieben Tagen, ohne Auswahl bei 24 Stunden. Mehr als 30 Tage sind nicht möglich.',
        'Das Protokoll unserer API hält fest, dass ein Geheimnis geöffnet wurde, aber nicht seine ID. Im Protokoll eines vorgeschalteten Reverse-Proxys kann die ID stehen, weil sie Teil der Adresse des API-Aufrufs ist.',
        'Die Speicherung erfolgt auf Grundlage von Art. 6 Abs. 1 lit. b DSGVO. Sie ist erforderlich, um das Geheimnis wie gewünscht einmalig weiterzugeben.',
      ],
    },
    notification: {
      title: 'Benachrichtigung beim Öffnen',
      blocks: [
        'Wenn der Betreiber es eingeschaltet hat, kann sich benachrichtigen lassen, wer ein Geheimnis teilt. Dafür speichert der Server entweder eine Webhook-Adresse, auf Wunsch mit einem Signaturschlüssel und einer Bezeichnung, oder eine E-Mail-Adresse. Diese Angaben kann der Server lesen. Sie können personenbezogen sein und auch eine andere Person betreffen. Er löscht sie beim ersten Öffnen, spätestens mit dem Ablauf des Geheimnisses.',
        'Beim ersten Öffnen sendet der Server eine Nachricht an dieses Ziel und wiederholt sie bei einem Fehler höchstens zweimal. Sie nennt den Zeitpunkt des Öffnens, nie das Geheimnis, seine ID oder den Link und nichts über die Person, die es geöffnet hat. Eine Nachricht an einen Webhook enthält außerdem eine zufällige Nachrichtennummer und die Bezeichnung. Weder Ziel noch Nachricht werden protokolliert.',
        'Einen Webhook empfängt der Betreiber des angegebenen Dienstes. Er sieht auch die IP-Adresse, von der unser Server sendet. Eine E-Mail und ihre Adresse sehen der sendende Mailserver und der Anbieter des Postfachs. Damit sind sie Empfänger dieser Daten.',
        'Um die Zahl der E-Mails zu begrenzen, hält der Server eine E-Mail-Adresse nach dem Versand bis zu einer Stunde im Arbeitsspeicher.',
        'Die Verarbeitung erfolgt auf Grundlage von Art. 6 Abs. 1 lit. f DSGVO. Wir haben ein berechtigtes Interesse daran, die gewünschte Benachrichtigung zuzustellen und Missbrauch zu verhindern.',
      ],
    },
    limits: {
      title: 'Begrenzung der Anfragen',
      blocks: [
        'Damit niemand zu viele Anfragen stellt, zählt unser Server die Anfragen je IP-Adresse. Dafür hält er Ihre IP-Adresse, bei IPv6 nur das /64-Präfix, im Arbeitsspeicher. Ohne andere Einstellung löscht er sie eine Minute nach Ihrer letzten Anfrage. Die Verarbeitung erfolgt auf Grundlage von Art. 6 Abs. 1 lit. f DSGVO. Wir haben ein berechtigtes Interesse daran, Missbrauch abzuwehren.',
      ],
    },
    docs: {
      title: 'Dokumentation',
      blocks: [
        `Die Dokumentation von ${displayName} kann unter einer eigenen Adresse erreichbar sein und verweist dann auf diese Datenschutzerklärung. Sie setzt keine Cookies. Ihr Browser speichert dort im lokalen Speicher:`,
        [
          '„duxt:recent-pages“: Adressen und Titel der zuletzt besuchten Seiten der Dokumentation',
          '„ui-color-mode“: die Farbdarstellung, erst wenn Sie eine wählen',
          '„duxt:announcements“: welche Hinweise Sie geschlossen haben, zunächst eine leere Liste',
          'Einträge, die mit „content_collection_“ und „content_checksum_“ beginnen, sobald Sie die Suche nutzen: eine Kopie des Suchverzeichnisses und ihre Prüfsumme',
        ],
        'Im Sitzungsspeicher stehen unter „vue-router:scroll“ die Adressen der Seiten, die Sie in diesem Tab verlassen haben, und die Stelle, bis zu der Sie gescrollt hatten. Lässt sich ein Teil der Seite nicht laden, kommen „nuxt:reload“ und „nuxt:reload:state“ hinzu, damit die Seite nicht mehrmals hintereinander neu lädt. Nichts davon wird an unseren Server gesendet. Sie können es in den Einstellungen Ihres Browsers löschen.',
      ],
    },
  },
  'en-US': {
    storage: {
      title: 'Storage in the browser',
      blocks: [
        'This website sets no cookies. If you choose the light or the dark color scheme with the switch in the header, your browser stores this choice in its local storage (localStorage) under the key "ui-color-mode". If you then choose "System", it deletes the entry. If you choose a language, it stores the language under the key "ui-locale". Neither is sent to our server, and both stay until you delete them in the settings of your browser.',
        'The session storage (sessionStorage) holds the entry "vue-router:scroll". It is empty and stays until you close the tab.',
        'When it loads, the page for requesting a secret opens the database "burnlink-requests" (IndexedDB) in your browser and creates it if it is missing. For each request link you create, it holds the id, a token to fetch the reply, the private and the public key, and the times of creation and expiry. The website can use the private key but cannot read it out. It is never sent to our server. Our server assigns the id and the token. Your browser sends them to it when you check for a reply or open it.',
        'The website deletes an entry as soon as it has fetched the reply. Otherwise it deletes the entry when you open the page again more than 24 hours after the expiry. If you delete the database yourself, replies you are still waiting for can no longer be read.',
        'Storing this information on your device and accessing it is based on Section 25(2) no. 2 TDDDG (the German act on data protection in telecommunications and digital services). It is required to show the website in the language and color scheme you chose and to provide request links.',
        'Beyond this, this website stores no information on your device, does not access information stored there and uses no device fingerprinting.',
      ],
    },
    link: {
      title: 'Link and key in the browser',
      blocks: [
        'When you share or open a secret, the open page holds its content, the key and a passphrase in memory. It puts none of them into local storage, session storage or IndexedDB. If you copy the link, it is in your clipboard. If you download a file, your browser saves it on your device.',
        'The browser of anyone who follows a link records it with the key in its history. After the secret is opened, the page removes the id and the key from the address bar, but not from the history. Anyone with access to that browser can therefore open a link that was not opened yet.',
      ],
    },
    secrets: {
      title: 'Encrypted secrets',
      blocks: [
        'Your browser encrypts a secret before it uploads anything. The key is in the part of the link after the # character. A browser does not send this part to a server. Our server therefore receives neither the key nor the content, the passphrase or a file name.',
        'The server stores in a Redis compatible data store that belongs to the service:',
        [
          'the encrypted secret under a random id, until it expires',
          'for a request link that waits for a reply: the id, a hash value (SHA-256) of the token and the time of expiry',
          'once a reply arrives, instead: the encrypted reply under the id and the hash value',
          'only if a notification is wanted: its target (see "Notification when a secret is opened")',
        ],
        'The first time a secret or a reply is opened, it is handed out and deleted in the same step. If it is not opened, it is deleted at the end of its lifetime. Unless set otherwise, the lifetime is between one minute and seven days, and 24 hours when none is chosen. More than 30 days is not possible.',
        'The log of our API records that a secret was opened, but not its id. The log of an upstream reverse proxy can hold the id, because it is part of the address of the API call.',
        'The storage is based on Art. 6(1)(b) GDPR. It is required to hand over the secret once, as asked for.',
      ],
    },
    notification: {
      title: 'Notification when a secret is opened',
      blocks: [
        'If the operator has switched it on, whoever shares a secret can ask to be notified. For this the server stores either a webhook address, if wanted with a signing secret and a label, or an email address. The server can read these details. They can be personal data and can also concern another person. It deletes them when the secret is first opened, and at the latest when the secret expires.',
        'When the secret is first opened, the server sends a message to this target and repeats it at most twice after a failure. The message names the time of opening, never the secret, its id or the link, and nothing about the person who opened it. A message to a webhook also holds a random message number and the label. Neither the target nor the message is logged.',
        'A webhook is received by the operator of the service that was entered. They also see the IP address our server sends from. An email and its address are seen by the sending mail server and the provider of the mailbox. They are therefore recipients of this data.',
        'To limit the number of emails, the server keeps an email address in memory for up to one hour after sending.',
        'The processing is based on Art. 6(1)(f) GDPR. We have a legitimate interest in delivering the notification that was asked for and in preventing abuse.',
      ],
    },
    limits: {
      title: 'Limit on requests',
      blocks: [
        'So that nobody sends too many requests, our server counts the requests per IP address. For this it keeps your IP address, for IPv6 only the /64 prefix, in memory. Unless set otherwise, it deletes the address one minute after your last request. The processing is based on Art. 6(1)(f) GDPR. We have a legitimate interest in preventing abuse.',
      ],
    },
    docs: {
      title: 'Documentation',
      blocks: [
        `The documentation of ${displayName} can be available at an address of its own and then links to this privacy policy. It sets no cookies. There your browser stores in its local storage:`,
        [
          '"duxt:recent-pages": addresses and titles of the pages of the documentation you visited last',
          '"ui-color-mode": the color scheme, only after you choose one',
          '"duxt:announcements": which notices you closed, at first an empty list',
          'entries that start with "content_collection_" and "content_checksum_", once you use the search: a copy of the search index and its checksum',
        ],
        'The session storage holds under "vue-router:scroll" the addresses of the pages you left in this tab and the position you had scrolled to. If a part of the page cannot be loaded, "nuxt:reload" and "nuxt:reload:state" are added, so that the page does not reload several times in a row. None of this is sent to our server. You can delete it in the settings of your browser.',
      ],
    },
  },
}
