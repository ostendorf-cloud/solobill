// SPDX-License-Identifier: Elastic-2.0

// The own sections of the privacy page of solobill, and what the browser stores for the web app and
// the documentation beyond the shared text of the UI library. They describe the code as it is: a
// change of what solobill stores, shows or deletes changes this text in both languages. The German
// text is the binding one.

export interface PrivacySection {
  id: string
  title: string
  paragraphs: readonly string[]
}

export const privacySections: Record<'de-DE' | 'en-US', readonly PrivacySection[]> = {
  'de-DE': [
    {
      id: 'scope',
      title: 'Geltungsbereich',
      paragraphs: [
        'Diese Datenschutzerklärung gilt für die Startseite, die Web-App und die Dokumentation von solobill. In der Web-App schreiben Personen mit einem Konto Rechnungen und führen die Bücher eines Unternehmens.',
      ],
    },
    {
      id: 'account',
      title: 'Konto und Anmeldung',
      paragraphs: [
        'In der Web-App melden Sie sich über einen Anmeldedienst mit OpenID Connect an. Ihr Browser leitet Sie dorthin weiter, und der Dienst erfährt, dass Sie sich bei solobill anmelden. Wir erhalten von ihm Ihre E-Mail-Adresse, die Angabe, ob sie bestätigt ist, Ihren Namen, die Adresse des Dienstes und eine Kennung Ihres Kontos bei diesem Dienst.',
        'Zu einem Konto speichern wir E-Mail-Adresse, Namen, die Adresse des Dienstes und die Kennung sowie die Zeitpunkte, zu denen es angelegt und zuletzt geändert wurde. Für jede Anmeldung speichern wir eine Sitzung mit ihrem Ende und vom Schlüssel der Sitzung nur einen Hash, also einen Prüfwert, der den Schlüssel nicht enthält. Die Sitzung endet, wenn Sie sich abmelden, und spätestens nach einer festen Zeit, in der Voreinstellung nach 7 Tagen. Abgelaufene Sitzungen löscht der Server bei einer späteren Anmeldung.',
        'Wir verarbeiten diese Daten, um Ihnen das Konto bereitzustellen und es vor fremdem Zugriff zu schützen. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO.',
        'Die Web-App hat keine Funktion, mit der ein Konto gelöscht wird. Wenn Sie Ihr Konto löschen lassen möchten, schreiben Sie uns.',
      ],
    },
    {
      id: 'business',
      title: 'Daten eines Unternehmens',
      paragraphs: [
        'Wir speichern, was Sie in der Web-App eingeben oder hochladen: die Angaben zum Unternehmen, Kunden, Angebote und Rechnungen, Zahlungen, Buchungen, Anlagegüter, Belege, Logos und die Dateien Ihrer Bank, die Sie importieren, samt den Umsätzen darin. Wenn Sie jemanden einladen, speichern wir die E-Mail-Adresse dieser Person. Die App verschickt keine E-Mails.',
        'Wer zu einem Unternehmen gehört, sieht dessen Daten im Rahmen seiner Rolle. Ein Protokoll hält fest, welches Konto wann was geändert hat.',
        'Eine ausgestellte Rechnung lässt sich in der App weder ändern noch löschen. Für Belege und Logos hat die App keine Funktion zum Löschen der Datei. Der Dateispeicher sperrt jede Datei bis zum Ende des achten Kalenderjahres nach dem Jahr, in dem sie hochgeladen wurde. Wir verarbeiten diese Daten, um die Web-App bereitzustellen. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO.',
      ],
    },
    {
      id: 'bank',
      title: 'Bankanbindung',
      paragraphs: [
        'Eine Bank wird nur verbunden, wenn die Inhaberin oder der Inhaber eines Unternehmens das einrichtet. Konten und Umsätze kommen dann über den Dienst Enable Banking. Wer die Verbindung bestätigt, wird zur Anmeldung an die Bank weitergeleitet.',
        'Wir speichern den Namen der Bank, die IBAN und den Namen der Konten und zu jedem Umsatz unter anderem Datum, Betrag, Namen und Kennung der Gegenseite und den Verwendungszweck. Den privaten Schlüssel des Zugangs bei Enable Banking und die Sitzung der Einwilligung speichern wir verschlüsselt. Wenn die Verbindung entfernt wird, endet die Einwilligung. Die gespeicherten Umsätze bleiben.',
      ],
    },
    {
      id: 'push',
      title: 'Push-Mitteilungen',
      paragraphs: [
        'Wer ein Unternehmen als Inhaberin oder Inhaber führt, kann für ein Gerät Mitteilungen zur Bankanbindung einschalten. Dann speichern wir zu Ihrem Konto die Adresse, die der Push-Dienst für Ihren Browser vergibt, die Schlüssel zum Verschlüsseln der Mitteilungen, die Sprache und die Zeitpunkte, zu denen der Eintrag angelegt und geändert wurde. Eine Mitteilung läuft über den Push-Dienst des Herstellers Ihres Browsers. Sie ist verschlüsselt und nennt weder Bank noch Unternehmen, Betrag oder IBAN.',
        'Wir löschen den Eintrag, wenn Sie den Schalter ausschalten oder sich abmelden oder wenn der Push-Dienst meldet, dass es das Gerät nicht mehr gibt. Je Konto speichern wir höchstens 20 Geräte, mit einem weiteren fällt das älteste weg. Eine abgelaufene Sitzung löscht den Eintrag nicht. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO.',
      ],
    },
    {
      id: 'address',
      title: 'IP-Adresse',
      paragraphs: [
        'Um Anmeldungen und die Rückkehr von der Bank zu begrenzen, zählt der Server die Aufrufe je IP-Adresse, bei IPv6 je Netz. Die Adresse steht dafür nur im Arbeitsspeicher und nicht in der Datenbank, längstens bis zum nächsten Neustart des Servers. Grundlage ist unser berechtigtes Interesse am Schutz vor Missbrauch nach Art. 6 Abs. 1 lit. f DSGVO.',
      ],
    },
    {
      id: 'cookies',
      title: 'Cookies',
      paragraphs: [
        'Die Startseite setzt keine Cookies.',
        'Die Web-App setzt diese Cookies: „__Host-session“ hält Sie angemeldet. Es gilt so lange wie die Sitzung und wird beim Abmelden gelöscht. Ein Cookie, dessen Name mit „__Host-login_“ beginnt, gilt höchstens 10 Minuten und merkt sich während der Anmeldung, zu welcher Anfrage die Antwort gehört. Diese beiden Cookies sind für die Anmeldung nötig, die Sie aufrufen (§ 25 Abs. 2 Nr. 2 TDDDG). „solobill_locale“ speichert schon beim ersten Aufruf die Sprache und gilt 365 Tage. „sidebar_state“ merkt sich, ob die Seitenleiste eingeklappt ist, wenn Sie sie mit Strg+B oder ⌘+B ein- oder ausklappen. Es gilt 7 Tage.',
        'Die Dokumentation speichert im Cookie „duxt_locale“ schon beim ersten Aufruf die Sprache. In der API-Referenz setzt sie zwei weitere Cookies, wenn Sie dort eine Auswahl treffen: „duxt-request-sample“ für die Programmiersprache der Beispiele und „duxt-request-body-view“ für die Ansicht der Eingabe. Diese drei Cookies gelten ein Jahr. Sie können alle Cookies in den Einstellungen Ihres Browsers löschen.',
      ],
    },
  ],
  'en-US': [
    {
      id: 'scope',
      title: 'Scope',
      paragraphs: [
        'This privacy policy applies to the start page, the web app and the documentation of solobill. In the web app, people with an account write invoices and keep the books of a business.',
      ],
    },
    {
      id: 'account',
      title: 'Account and sign-in',
      paragraphs: [
        'You sign in to the web app through a sign-in service with OpenID Connect. Your browser takes you there, and the service learns that you sign in to solobill. From it we receive your email address, whether it is confirmed, your name, the address of the service and an identifier of your account at this service.',
        'For an account we store the email address, the name, the address of the service and the identifier, and the times at which it was created and last changed. For each sign-in we store a session with its end and only a hash of the key of the session, a check value that does not contain the key. The session ends when you sign out, and at the latest after a fixed time, 7 days by default. The server deletes expired sessions at a later sign-in.',
        'We process this data to provide the account to you and to protect it against access by others. The basis is Art. 6(1)(b) GDPR.',
        'The web app has no function that deletes an account. If you want us to delete your account, write to us.',
      ],
    },
    {
      id: 'business',
      title: 'Data of a business',
      paragraphs: [
        'We store what you enter or upload in the web app: the details of the business, customers, quotes and invoices, payments, bookings, assets, receipts, logos and the files of your bank that you import, with the transactions in them. If you invite someone, we store the email address of that person. The app sends no emails.',
        'Who belongs to a business sees its data as far as their role allows. A log records which account changed what and when.',
        'An issued invoice can neither be changed nor deleted in the app. For receipts and logos the app has no function that deletes the file. The file store locks each file until the end of the eighth calendar year after the year in which it was uploaded. We process this data to provide the web app. The basis is Art. 6(1)(b) GDPR.',
      ],
    },
    {
      id: 'bank',
      title: 'Bank connection',
      paragraphs: [
        'A bank is only connected if an owner of a business sets it up. Accounts and transactions then come through the service Enable Banking. Whoever confirms the connection is sent to the bank to sign in.',
        'We store the name of the bank, the IBAN and the name of the accounts, and for each transaction among other things the date, the amount, the name and the identifier of the other side and the purpose. We store the private key of the access to Enable Banking and the session of the consent encrypted. If the connection is removed, the consent ends. The stored transactions stay.',
      ],
    },
    {
      id: 'push',
      title: 'Push messages',
      paragraphs: [
        'Whoever is an owner of a business can turn on messages about the bank connection for a device. We then store with your account the address that the push service assigns to your browser, the keys to encrypt the messages, the language and the times at which the entry was created and changed. A message goes through the push service of the maker of your browser. It is encrypted and names no bank, business, amount or IBAN.',
        'We delete the entry when you turn the switch off or sign out, or when the push service reports that the device no longer exists. We store at most 20 devices for an account, and with one more the oldest one goes. An expired session does not delete the entry. The basis is Art. 6(1)(b) GDPR.',
      ],
    },
    {
      id: 'address',
      title: 'IP address',
      paragraphs: [
        'To limit sign-ins and returns from the bank, the server counts the calls per IP address, for IPv6 per network. For this the address is only in the working memory and not in the database, at the longest until the server restarts. The basis is our legitimate interest in protection against abuse under Art. 6(1)(f) GDPR.',
      ],
    },
    {
      id: 'cookies',
      title: 'Cookies',
      paragraphs: [
        'The start page sets no cookies.',
        'The web app sets these cookies: "__Host-session" keeps you signed in. It lasts as long as the session and is deleted when you sign out. A cookie whose name starts with "__Host-login_" lasts at most 10 minutes and remembers, during the sign-in, which request the answer belongs to. These two cookies are necessary for the sign-in you call up (Section 25(2) no. 2 TDDDG). "solobill_locale" stores the language from the first visit on and lasts 365 days. "sidebar_state" remembers whether the sidebar is collapsed, if you collapse or expand it with Ctrl+B or ⌘+B. It lasts 7 days.',
        'The documentation stores the language in the cookie "duxt_locale" from the first visit on. In the API reference it sets two more cookies when you make a choice there: "duxt-request-sample" for the programming language of the examples and "duxt-request-body-view" for the view of the input. These three cookies last one year. You can delete all cookies in the settings of your browser.',
      ],
    },
  ],
}

export const browserStorage: Record<'de-DE' | 'en-US', readonly string[]> = {
  'de-DE': [
    'Die Web-App und die Dokumentation von solobill speichern die gewählte Sprache nicht unter „ui-locale“, sondern in den Cookies, die im Abschnitt „Cookies“ stehen.',
    'Wenn Sie in der Web-App Push-Mitteilungen einschalten, registriert Ihr Browser ein Hintergrundskript (Service Worker), das die Mitteilungen anzeigt, und legt beim Push-Dienst ein Abonnement an. Im lokalen Speicher steht dann unter „solobill-push-subscription“ die Kennung des Eintrags, Ihr Konto und die Sprache. Wenn Sie den Schalter ausschalten oder sich abmelden, endet das Abonnement. Den Eintrag im lokalen Speicher entfernt Ihr Browser, sobald der Server seinen Eintrag gelöscht hat.',
    'Die Dokumentation legt eigene Einträge im lokalen Speicher an. Schon beim ersten Aufruf speichert Ihr Browser unter „nuxt-color-mode“ die Farbdarstellung, unter „duxt:recent-pages“ die Adressen und Titel der Seiten, die Sie zuletzt gelesen haben, und unter „duxt:announcements“ die Hinweise, die Sie geschlossen haben. Wenn Sie die Suche öffnen, speichert Ihr Browser den Suchindex unter Schlüsseln, die mit „content_“ beginnen. Die Suche läuft in Ihrem Browser, und Ihre Suchbegriffe werden nicht an unseren Server gesendet. Die Einträge bleiben gespeichert, bis Sie sie in den Einstellungen Ihres Browsers löschen.',
  ],
  'en-US': [
    'The web app and the documentation of solobill do not store the chosen language under "ui-locale" but in the cookies named in the section "Cookies".',
    'If you turn on push messages in the web app, your browser registers a background script (service worker) that shows the messages, and creates a subscription at the push service. The local storage then holds under "solobill-push-subscription" the identifier of the entry, your account and the language. When you turn the switch off or sign out, the subscription ends. Your browser removes the entry in the local storage as soon as the server has deleted its own entry.',
    'The documentation creates entries of its own in the local storage. From the first visit on, your browser stores the color scheme under "nuxt-color-mode", the addresses and titles of the pages you read last under "duxt:recent-pages", and the notices you have closed under "duxt:announcements". If you open the search, your browser stores the search index under keys that start with "content_". The search runs in your browser, and your search terms are not sent to our server. The entries stay stored until you delete them in the settings of your browser.',
  ],
}

// The placeholders of static-server for the two settings on copies at Hetzner. Each one is one whole
// string: static-server does not find a marker that code builds from parts.
export const databaseBackupDaysPlaceholder = 'https://__ss_privacy_hetzner_database_backup_days__.invalid'
export const fileLockDaysPlaceholder = 'https://__ss_privacy_hetzner_file_lock_days__.invalid'

export interface CopiesText {
  title: string
  intro: string
  database: (days: string) => string
  files: (days: string) => string
}

export const copiesText: Record<'de-DE' | 'en-US', CopiesText> = {
  'de-DE': {
    title: 'Kopien bei Hetzner',
    intro:
      'Damit Daten nach einem Ausfall oder einem Fehler wiederhergestellt werden können, speichern wir Kopien in einem Objektspeicher der Hetzner Online GmbH in Deutschland. Hetzner ist damit Empfänger der Daten in diesen Kopien. Was diese Seite zum Hosting sagt, gilt nicht für die Kopien. Grundlage ist unser berechtigtes Interesse an der Wiederherstellung der Daten nach Art. 6 Abs. 1 lit. f DSGVO.',
    database: (days) =>
      `Die Sicherungen der Datenbank enthalten die ganze Datenbank, darunter Konten, Kunden, Rechnungen, Buchungen, importierte Bankdateien und Umsätze. Was wir in der Datenbank ändern oder löschen, kann in den Sicherungen noch bis zu ${days} Tage gespeichert sein.`,
    files: (days) =>
      `Von Belegen und Logos speichern wir eine Kopie jeder Datei. Die Kopie ist ab dem Kopieren für ${days} Tage gesperrt. Diese Sperre kann länger dauern als die Sperre im Dateispeicher, die im Abschnitt „Daten eines Unternehmens“ steht. Wird eine Datei im Dateispeicher gelöscht, bleibt ihre Kopie bestehen, auch über das Ende der Sperre hinaus, bis wir sie löschen.`,
  },
  'en-US': {
    title: 'Copies at Hetzner',
    intro:
      'So that data can be restored after an outage or an error, we store copies in an object storage of Hetzner Online GmbH in Germany. This makes Hetzner a recipient of the data in these copies. What this page says about hosting does not apply to the copies. The basis is our legitimate interest in restoring the data under Art. 6(1)(f) GDPR.',
    database: (days) =>
      `The backups of the database contain the whole database, including accounts, customers, invoices, bookings, imported bank files and transactions. What we change or delete in the database can remain stored in the backups for up to ${days} days.`,
    files: (days) =>
      `Of receipts and logos we store a copy of each file. The copy is locked for ${days} days from the time of copying. This lock can last longer than the lock in the file store, which the section "Data of a business" describes. If a file is deleted in the file store, its copy remains, also beyond the end of the lock, until we delete it.`,
  },
}
