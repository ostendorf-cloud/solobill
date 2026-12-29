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

export const privacySections = (name: string): Record<'de-DE' | 'en-US', readonly PrivacySection[]> => ({
  'de-DE': [
    {
      id: 'scope',
      title: 'Geltungsbereich',
      paragraphs: [
        `Diese Datenschutzerklärung gilt für die Startseite, die Web-App und die Dokumentation von ${name}. In der Web-App schreiben Personen mit einem Konto Rechnungen und führen die Bücher eines Unternehmens.`,
      ],
    },
    {
      id: 'account',
      title: 'Konto und Anmeldung',
      paragraphs: [
        `In der Web-App melden Sie sich zuerst über einen Anmeldedienst mit OpenID Connect an. Ihr Browser leitet Sie dorthin weiter, und der Dienst erfährt, dass Sie sich bei ${name} anmelden. Wir erhalten von ihm Ihre E-Mail-Adresse, die Angabe, ob sie bestätigt ist, die Adresse des Dienstes und eine Kennung Ihres Kontos bei diesem Dienst. Danach können Sie auch ein Passwort oder einen Passkey einrichten und die Anmeldung mit einer Authenticator-App absichern.`,
        'Zu einem Konto speichern wir E-Mail-Adresse, die Adresse des Dienstes und die Kennung sowie die Zeitpunkte, zu denen es angelegt und zuletzt geändert wurde. Bei Konten, die vor der Einführung der Kontoseite entstanden sind, ist auch der Name gespeichert, den der Dienst damals übermittelt hat. Wenn Sie es einrichten, speichern wir außerdem vom Passwort und von den Ersatzcodes nur einen Hash, also einen Prüfwert, der sie nicht enthält, das Geheimnis der Authenticator-App verschlüsselt und vom Passkey den öffentlichen Schlüssel.',
        'Sie können einen Anzeigenamen und ein Bild hinterlegen. Beides ist freiwillig, erscheint in der Web-App nur bei Ihnen selbst und lässt sich dort jederzeit ändern und entfernen. Andere Mitglieder eines Unternehmens sehen Ihre E-Mail-Adresse.',
        'Für jede Anmeldung speichern wir eine Sitzung mit Beginn und Ende und von ihrem Schlüssel nur einen Hash. Die Sitzung endet, wenn Sie sich abmelden oder Ihr Passwort ändern, und spätestens nach einer festen Zeit, in der Voreinstellung nach 7 Tagen. Der Eintrag einer beendeten Sitzung bleibt gespeichert, bis das Konto gelöscht wird.',
        'In Ihrem Konto können Sie Ihre E-Mail-Adresse, Ihren Anzeigenamen und Ihr Bild als ZIP-Datei herunterladen und das Konto löschen. Mit eingerichteter Kontomail bestätigen Sie das Löschen über einen Link in einer E-Mail. Der Mailserver des Betreibers erhält Ihre Adresse und den Nachrichtentext. Ohne Kontomail endet das Konto sofort nach erneuter Anmeldung.',
        'Mit der Löschung endet Ihr Zugang. Der Server entfernt E-Mail-Adresse, Namen, Bild, Anmeldewege, Sitzungen und Push-Einträge. Kennung und Zeitpunkte der Löschung bleiben. Ein Unternehmen ohne weiteres Mitglied wird nach Ihrer Bestätigung mit dem Konto gelöscht. Unternehmen mit anderen Mitgliedern behalten ihre Aufzeichnungen mit Ihrer Kennung und selbst erfassten Adressen. Sicherungen enthalten das gelöschte Konto bis zu ihrem Ablauf.',
        'Wir verarbeiten diese Daten, um Ihnen das Konto bereitzustellen und es vor fremdem Zugriff zu schützen. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO.',
      ],
    },
    {
      id: 'business',
      title: 'Daten eines Unternehmens',
      paragraphs: [
        'Wir speichern, was Sie in der Web-App eingeben oder hochladen: die Angaben zum Unternehmen, Kunden, Angebote und Rechnungen, Zahlungen, Buchungen, Anlagegüter, Belege, Logos und die Dateien Ihrer Bank, die Sie importieren, samt den Umsätzen darin. Wenn Sie jemanden einladen, speichern wir die E-Mail-Adresse dieser Person.',
        'Wer zu einem Unternehmen gehört, sieht dessen Daten im Rahmen seiner Rolle. Ein Protokoll hält fest, welches Konto wann was geändert hat.',
        'Eine ausgestellte Rechnung bleibt unverändert. Sie wird nur mit dem ganzen Unternehmen und dem Konto des letzten Mitglieds gelöscht. Gesperrte Belege und Logos bleiben dann im Dateispeicher, bis der Betreiber sie entfernt. Für Belege und Logos hat die App keine Funktion zum Löschen der Datei. Der Dateispeicher sperrt jede Datei bis zum Ende des achten Kalenderjahres nach dem Jahr, in dem sie hochgeladen wurde. Wir verarbeiten diese Daten, um die Web-App bereitzustellen. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO.',
      ],
    },
    {
      id: 'mail',
      title: 'E-Mail-Versand',
      paragraphs: [
        'Für den Versand von Rechnungen und Angeboten speichern wir den vom Unternehmen gewählten Mailserver, die Absenderdaten und das verschlüsselte Passwort. Inhaber richten den Versand ein. Inhaber und Mitglieder können die Nachricht und das PDF über diesen Server an den Empfänger und optional als Blindkopie an das Archiv des Unternehmens senden.',
        'Inhaber und Mitglieder sehen im Versandverlauf 90 Tage lang Konto, Zeitpunkt, Dokument, Empfänger, Blindkopie, Betreff, Text und Ergebnis. Das Unternehmen prüft Rechtsgrundlage, Vertragsbedingungen des Anbieters und Datenübermittlungen. Es archiviert erforderliche Nachrichten selbst und prüft ihren Eingang. Die Annahme der Blindkopie belegt keine Zustellung.',
      ],
    },
    {
      id: 'bank',
      title: 'Bankanbindung',
      paragraphs: [
        'Eine Bank wird nur verbunden, wenn die Inhaberin oder der Inhaber eines Unternehmens das einrichtet. Konten und Umsätze kommen dann über den Dienst Enable Banking. Wer die Verbindung bestätigt, wird zur Anmeldung an die Bank weitergeleitet.',
        'Wir speichern den Namen der Bank, die IBAN und den Namen der Konten und zu jedem Umsatz unter anderem Datum, Betrag, Namen und Kennung der Gegenseite und den Verwendungszweck. Den privaten Schlüssel des Zugangs bei Enable Banking und die Sitzung der Einwilligung speichern wir verschlüsselt. Wenn die Verbindung entfernt wird, endet die Einwilligung. Auch mit dem Konto der Person, die sie erteilt hat, endet die Einwilligung. Bei einem Fehler versucht der Server das bis zu 24 Stunden lang. In einem verbleibenden Unternehmen bleiben die Umsätze.',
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
        'Die Web-App setzt diese Cookies: „__Host-solobill_session“ hält Sie angemeldet. „__Host-solobill_csrf“ schützt Ihre Eingaben davor, dass eine fremde Website sie auslöst. Beide gelten so lange wie die Sitzung und werden beim Abmelden gelöscht. „__Host-solobill_oidc“ merkt sich während der Anmeldung beim Anmeldedienst, zu welcher Anfrage die Antwort gehört, und „__Host-solobill_passkey“ dasselbe für einen Passkey. Diese beiden gelten höchstens 5 Minuten. Alle vier Cookies sind für die Anmeldung nötig, die Sie aufrufen (§ 25 Abs. 2 Nr. 2 TDDDG). „solobill_locale“ speichert schon beim ersten Aufruf die Sprache und gilt 365 Tage. „sidebar_state“ merkt sich, ob die Seitenleiste eingeklappt ist, wenn Sie sie mit Strg+B oder ⌘+B ein- oder ausklappen. Es gilt 7 Tage.',
        'Die Dokumentation speichert im Cookie „duxt_locale“ schon beim ersten Aufruf die Sprache. In der API-Referenz setzt sie zwei weitere Cookies, wenn Sie dort eine Auswahl treffen: „duxt-request-sample“ für die Programmiersprache der Beispiele und „duxt-request-body-view“ für die Ansicht der Eingabe. Diese drei Cookies gelten ein Jahr. Sie können alle Cookies in den Einstellungen Ihres Browsers löschen.',
      ],
    },
  ],
  'en-US': [
    {
      id: 'scope',
      title: 'Scope',
      paragraphs: [
        `This privacy policy applies to the start page, the web app and the documentation of ${name}. In the web app, people with an account write invoices and keep the books of a business.`,
      ],
    },
    {
      id: 'account',
      title: 'Account and sign-in',
      paragraphs: [
        `You first sign in to the web app through a sign-in service with OpenID Connect. Your browser takes you there, and the service learns that you sign in to ${name}. From it we receive your email address, whether it is confirmed, the address of the service and an identifier of your account at this service. After that you can also set up a password or a passkey and protect the sign-in with an authenticator app.`,
        'For an account we store the email address, the address of the service and the identifier, and the times at which it was created and last changed. For accounts from before the account page existed, the name that the service sent at that time is stored too. If you set them up, we also store only a hash of the password and of the recovery codes, a check value that does not contain them, the secret of the authenticator app in encrypted form and the public key of the passkey.',
        'You can add a display name and a picture. Both are voluntary, appear in the web app only to you, and can be changed and removed there at any time. Other members of a business see your email address.',
        'For each sign-in we store a session with its start and end and only a hash of its key. The session ends when you sign out or change your password, and at the latest after a fixed time, 7 days by default. The record of an ended session stays stored until the account is deleted.',
        'In your account you can download your email address, display name and picture as a ZIP file and delete your account. With account mail enabled, you confirm deletion through a link in an email. The operator’s mail server receives your address and the message text. Without account mail, deletion takes effect immediately after fresh proof of identity.',
        'Deletion ends your access. The server removes your email address, name, picture, ways to sign in, sessions and push entries. The account ID and deletion times stay. After your confirmation a business without another member is deleted with your account. Businesses with other members keep their records with your ID and addresses they recorded themselves. Backups hold the deleted account until they expire.',
        'We process this data to provide the account to you and to protect it against access by others. The basis is Art. 6(1)(b) GDPR.',
      ],
    },
    {
      id: 'business',
      title: 'Data of a business',
      paragraphs: [
        'We store what you enter or upload in the web app: the details of the business, customers, quotes and invoices, payments, bookings, assets, receipts, logos and the files of your bank that you import, with the transactions in them. If you invite someone, we store the email address of that person.',
        'Who belongs to a business sees its data as far as their role allows. A log records which account changed what and when.',
        'An issued invoice stays unchanged. It is deleted only with the whole business and the last member’s account. Locked receipts and logos then stay in the file store until the operator removes them. For receipts and logos the app has no function that deletes the file. The file store locks each file until the end of the eighth calendar year after the year in which it was uploaded. We process this data to provide the web app. The basis is Art. 6(1)(b) GDPR.',
      ],
    },
    {
      id: 'mail',
      title: 'Outgoing mail',
      paragraphs: [
        'To send invoices and quotes, we store the relay chosen by the business, sender details and the encrypted password. Owners configure outgoing mail. Owners and members can send the message and PDF through that relay to the recipient and optionally as a blind copy to the business archive.',
        'Owners and members can see the account, time, document, recipient, blind copy, subject, text and outcome in the live history for 90 days. The business checks its processing basis, provider terms and transfers. It archives required correspondence separately and verifies receipt. Acceptance of a blind copy does not prove delivery.',
      ],
    },
    {
      id: 'bank',
      title: 'Bank connection',
      paragraphs: [
        'A bank is only connected if an owner of a business sets it up. Accounts and transactions then come through the service Enable Banking. Whoever confirms the connection is sent to the bank to sign in.',
        'We store the name of the bank, the IBAN and the name of the accounts, and for each transaction among other things the date, the amount, the name and the identifier of the other side and the purpose. We store the private key of the access to Enable Banking and the session of the consent encrypted. If the connection is removed, the consent ends. Consent also ends with the account of the person who gave it. If the bank service fails, the server retries for up to 24 hours. A remaining business keeps its transactions.',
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
        'The web app sets these cookies: "__Host-solobill_session" keeps you signed in. "__Host-solobill_csrf" protects your input against being triggered by another website. Both last as long as the session and are deleted when you sign out. "__Host-solobill_oidc" remembers, during the sign-in at the sign-in service, which request the answer belongs to, and "__Host-solobill_passkey" does the same for a passkey. These two last at most 5 minutes. All four cookies are necessary for the sign-in you call up (Section 25(2) no. 2 TDDDG). "solobill_locale" stores the language from the first visit on and lasts 365 days. "sidebar_state" remembers whether the sidebar is collapsed, if you collapse or expand it with Ctrl+B or ⌘+B. It lasts 7 days.',
        'The documentation stores the language in the cookie "duxt_locale" from the first visit on. In the API reference it sets two more cookies when you make a choice there: "duxt-request-sample" for the programming language of the examples and "duxt-request-body-view" for the view of the input. These three cookies last one year. You can delete all cookies in the settings of your browser.',
      ],
    },
  ],
})

export const browserStorage = (name: string): Record<'de-DE' | 'en-US', readonly string[]> => ({
  'de-DE': [
    `Die Web-App und die Dokumentation von ${name} speichern die gewählte Sprache nicht unter „ui-locale“, sondern in den Cookies, die im Abschnitt „Cookies“ stehen.`,
    'Wenn Sie in der Web-App Push-Mitteilungen einschalten, registriert Ihr Browser ein Hintergrundskript (Service Worker), das die Mitteilungen anzeigt, und legt beim Push-Dienst ein Abonnement an. Im lokalen Speicher steht dann unter „solobill-push-subscription“ die Kennung des Eintrags, Ihr Konto und die Sprache. Wenn Sie den Schalter ausschalten oder sich abmelden, endet das Abonnement. Den Eintrag im lokalen Speicher entfernt Ihr Browser, sobald der Server seinen Eintrag gelöscht hat.',
    'Wenn Sie in der Web-App den Anmeldedienst aufrufen, merkt sich Ihr Browser im Sitzungsspeicher unter „accounts:provider:/v1“, welchen Vorgang Sie begonnen haben und auf welche Seite Sie zurückkehren. Der Eintrag gilt 5 Minuten und wird bei der Rückkehr gelöscht.',
    'Die Dokumentation legt eigene Einträge im lokalen Speicher an. Schon beim ersten Aufruf speichert Ihr Browser unter „nuxt-color-mode“ die Farbdarstellung, unter „duxt:recent-pages“ die Adressen und Titel der Seiten, die Sie zuletzt gelesen haben, und unter „duxt:announcements“ die Hinweise, die Sie geschlossen haben. Wenn Sie die Suche öffnen, speichert Ihr Browser den Suchindex unter Schlüsseln, die mit „content_“ beginnen. Die Suche läuft in Ihrem Browser, und Ihre Suchbegriffe werden nicht an unseren Server gesendet. Die Einträge bleiben gespeichert, bis Sie sie in den Einstellungen Ihres Browsers löschen.',
  ],
  'en-US': [
    `The web app and the documentation of ${name} do not store the chosen language under "ui-locale" but in the cookies named in the section "Cookies".`,
    'If you turn on push messages in the web app, your browser registers a background script (service worker) that shows the messages, and creates a subscription at the push service. The local storage then holds under "solobill-push-subscription" the identifier of the entry, your account and the language. When you turn the switch off or sign out, the subscription ends. Your browser removes the entry in the local storage as soon as the server has deleted its own entry.',
    'When you call up the sign-in service in the web app, your browser remembers in the session storage under "accounts:provider:/v1" what you started and which page you return to. The entry is valid for 5 minutes and is deleted when you return.',
    'The documentation creates entries of its own in the local storage. From the first visit on, your browser stores the color scheme under "nuxt-color-mode", the addresses and titles of the pages you read last under "duxt:recent-pages", and the notices you have closed under "duxt:announcements". If you open the search, your browser stores the search index under keys that start with "content_". The search runs in your browser, and your search terms are not sent to our server. The entries stay stored until you delete them in the settings of your browser.',
  ],
})

// What only solobill has to say on the copies at Hetzner. The rest is the block LegalCopies of the
// UI library.
export interface CopiesText {
  title: string
  database: string
  files: string
}

export const copiesText = (name: string): Record<'de-DE' | 'en-US', CopiesText> => ({
  'de-DE': {
    title: `Kopien der Daten von ${name}`,
    database:
      'Die Sicherungen der Datenbank enthalten unter anderem Konten, Kunden, Rechnungen, Buchungen, importierte Bankdateien, Umsätze und Versandverlauf.',
    files:
      'Die Sperre der Kopien von Belegen und Logos kann länger dauern als die Sperre im Dateispeicher, die im Abschnitt „Daten eines Unternehmens“ steht.',
  },
  'en-US': {
    title: `Copies of the data of ${name}`,
    database:
      'The backups of the database contain, among other things, accounts, customers, invoices, bookings, imported bank files, transactions and mail history.',
    files:
      'The lock on the copies of receipts and logos can last longer than the lock in the file store, which the section "Data of a business" describes.',
  },
})
