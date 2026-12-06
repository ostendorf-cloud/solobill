/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { decision, unverified, type LegalText } from './document'

// Datenschutzerklärung der Anwendung (Issue 165), deutsche Fassung. Sie ist
// verbindlich. Der Entwurf ersetzt keinen Rechtsrat. Die Notizen markieren,
// was der Eigentümer liefern muss und was Code und Chart nicht belegen.
export const privacyDe: LegalText = {
  title: 'Datenschutzerklärung',
  intro: [
    {
      type: 'p',
      text: 'Diese Erklärung gilt für die Website solobill.de und die Anwendung unter app.solobill.de. Sie beschreibt, was solobill über seine Nutzer und Besucher selbst verarbeitet. Für die Daten, die ein Nutzer über seine eigenen Kunden im Dienst speichert, ist der Nutzer verantwortlich, und solobill ist sein Auftragsverarbeiter, siehe die Vereinbarung zur Auftragsverarbeitung.',
      notes: [
        decision(
          'Was die Website selbst verarbeitet, etwa Server-Protokolle. Heute hat die Website kein Formular und keine Analyse. Eine spätere Warteliste braucht einen eigenen Abschnitt. Der Eigentümer bestätigt.',
        ),
      ],
    },
  ],
  sections: [
    {
      title: '1. Kurzfassung',
      blocks: [
        {
          type: 'ul',
          items: [
            {
              text: 'Wir speichern Ihre Kontodaten, um Sie anzumelden und den Dienst zu erbringen.',
            },
            {
              text: 'Wir setzen nur Cookies, die für die Anmeldung nötig sind. Es gibt keine Werbe- und keine Analyse-Cookies.',
            },
            {
              text: 'Wir betreiben den Dienst auf eigener Hardware in Deutschland, ohne Hosting-Anbieter.',
              notes: [decision('Der Eigentümer bestätigt.')],
            },
            {
              text: 'Wir nutzen keine Analyse-Dienste in der Anwendung.',
              notes: [unverified('Eine Suche im Code fand keine. Der Eigentümer bestätigt.')],
            },
          ],
        },
      ],
    },
    {
      title: '2. Verantwortlicher',
      blocks: [
        { type: 'lines', lines: ['{address}'] },
        { type: 'p', text: 'E-Mail: {email}' },
        {
          type: 'note',
          note: decision(
            'Ansprechperson für Betroffene und, falls erforderlich, Datenschutzbeauftragter.',
          ),
        },
      ],
    },
    {
      title: '3. Welche Daten wir verarbeiten',
      blocks: [
        { type: 'h3', text: 'Konto' },
        { type: 'p', text: 'Wenn Sie ein Konto haben, speichern wir:' },
        {
          type: 'ul',
          items: [
            { text: 'Ihre E-Mail-Adresse' },
            { text: 'Ihre Rolle (Inhaber oder Mitglied) und den Status des Kontos' },
            {
              text: 'Ihr Passwort als Argon2id-Hash, nicht im Klartext, wenn Sie sich mit Passwort anmelden',
            },
            {
              text: 'Ihr TOTP-Geheimnis für die zweite Stufe und den Zähler des zuletzt benutzten Codes',
            },
            {
              text: 'Ihre Passkeys: Kennung, Name, öffentlicher Schlüssel, Zähler, Zeitpunkte der Nutzung',
            },
            {
              text: 'die Benutzerkennung (User Handle) Ihres Kontos für Passkeys, ein Zufallswert, der besteht, solange Sie mindestens einen Passkey haben',
            },
            {
              text: 'die Kennung (Subjekt) Ihres Kontos beim Identitätsanbieter, wenn Sie sich über OIDC anmelden',
            },
            { text: 'Zeitpunkte der Anlage und der Änderung des Kontos' },
          ],
        },
        {
          type: 'note',
          note: unverified(
            'Die Liste folgt einer Durchsicht der Migrationen für Konten, Einladungen und Passkeys. Sie wird vor der Veröffentlichung gegen die Schemata abgeglichen.',
          ),
        },
        {
          type: 'p',
          text: 'Das TOTP-Geheimnis liegt im Klartext in der Datenbank. Wir benennen das offen, weil es für Ihre Risikoabwägung zählt.',
        },
        { type: 'h3', text: 'Einladung' },
        {
          type: 'p',
          text: 'Wenn jemand Sie einlädt, speichern wir Ihre E-Mail-Adresse, die Rolle, einen Hash des Einladungs-Tokens, die Ablaufzeit, den Zeitpunkt der Einlösung und die Kennung des Kontos, das die Einladung angelegt hat. Eine Einladung gilt standardmäßig sieben Tage.',
        },
        {
          type: 'p',
          text: 'Beim Einlösen erzeugen wir das TOTP-Geheimnis für Ihr neues Konto und speichern es bei der Einladung, bis Sie es mit einem Code bestätigen. Auch dieses Geheimnis liegt im Klartext in der Datenbank.',
        },
        { type: 'h3', text: 'Verkäuferprofil und Buchungen' },
        {
          type: 'p',
          text: 'Ihr Verkäuferprofil (Name, Anschrift, Steuernummer, USt-IdNr., Bankverbindung, E-Mail, Telefon, Website) und Ihre Buchungen sind Ihre Daten als Nutzer. Wir verarbeiten sie, um den Dienst zu erbringen. Sie enthalten möglicherweise Daten Ihrer Kunden. Dafür gilt die Vereinbarung zur Auftragsverarbeitung.',
        },
        { type: 'h3', text: 'Registrierung' },
        {
          type: 'note',
          note: decision(
            'Die Registrierung ist im Code noch nicht freigeschaltet (Issue 175). Der Text nennt nach dem Konzept: die Version der Nutzungsbedingungen und den Zeitpunkt der Annahme. Weitere Daten bei der Registrierung, etwa eine Bestätigungs-E-Mail, legt der Eigentümer fest.',
          ),
        },
        { type: 'h3', text: 'Server-Logs' },
        {
          type: 'p',
          text: 'Die Anwendung schreibt für jede Anfrage eine Protokollzeile mit Zeitpunkt, IP-Adresse, Methode, Routenmuster, Statuscode, Datenmenge und Dauer. Sie enthält weder Ihre Eingaben noch den Browsertyp.',
          notes: [
            unverified(
              'Die Felder folgen dem Zugriffsprotokoll von govue (middleware.AccessLog) und sind gegen die Ausgabe der Anwendung zu prüfen.',
            ),
          ],
        },
        {
          type: 'p',
          text: 'Der Ingress führt ein eigenes Zugriffsprotokoll.',
          notes: [
            unverified(
              'Inhalt und Aufbewahrung des Ingress-Protokolls. Beides steht im Infrastruktur-Repository.',
            ),
          ],
        },
        {
          type: 'p',
          text: 'Speicherdauer:',
          notes: [
            decision(
              'Aufbewahrungsdauer der Logs. Bei ostendorf.tech sind es 30 Tage. Der Eigentümer legt die Dauer für solobill fest.',
            ),
          ],
        },
        { type: 'h3', text: 'Schutz vor Überlastung und Missbrauch' },
        {
          type: 'p',
          text: 'Wir begrenzen Anmeldeversuche je IP-Adresse und je Konto. Die Zähler liegen im Arbeitsspeicher und verfallen von selbst. Bei einer Anfrage wird die Adresse für die Begrenzung ausgewertet. Bei IPv6 zählt das Netz der ersten 64 Bit.',
        },
      ],
    },
    {
      title: '4. Cookies und lokaler Speicher',
      blocks: [
        {
          type: 'p',
          text: 'Wir setzen nur technisch notwendige Cookies. Ein Einwilligungsbanner ist dafür nicht nötig (§ 25 Abs. 2 Nr. 2 TDDDG).',
        },
        {
          type: 'table',
          head: ['Cookie', 'Zweck', 'Dauer'],
          rows: [
            [
              '__Host-session',
              'hält Ihre Sitzung nach der Anmeldung',
              'bis zur Abmeldung oder zum Ablauf',
            ],
            [
              '__Host-login',
              'speichert den Zustand einer laufenden Anmeldung über OIDC',
              'kurz, nur für diesen Ablauf',
            ],
            [
              'solobill_invite_oidc',
              'speichert eine laufende Einladung über OIDC',
              'bis die Anmeldung zurückkehrt, sonst bis Sie den Browser schließen',
            ],
            [
              '__Host-govue-passkey',
              'speichert den Zustand einer laufenden Passkey-Anmeldung',
              'kurz, nur für diesen Ablauf',
            ],
            [
              '__Host-solobill_invite',
              'trägt eine laufende Einladung mit lokalem Konto',
              'eine Stunde',
            ],
          ],
        },
        {
          type: 'p',
          text: 'Das Cookie __Host-solobill_invite trägt die Mandantenkennung und das Einladungs-Token vom Anfordern des TOTP-Geheimnisses bis zur Bestätigung. Es ist HttpOnly, Secure und SameSite Strict. Es enthält nur Werte, die der Einladungslink dem Browser bereits geliefert hat.',
        },
        {
          type: 'note',
          note: unverified(
            'Die Namen der ersten, zweiten und vierten Zeile stammen aus der govue-Dokumentation und sind im laufenden Dienst zu prüfen. Die Angaben zur fünften Zeile stammen aus dem Code (internal/httpapi/auth_handlers.go), nicht aus einem laufenden Dienst. Ohne TLS (nur Entwicklung) fehlt das Cookie-Präfix. Die Angaben zur dritten Zeile stammen aus dem Code (internal/auth/oidc.go): HttpOnly, Secure, SameSite Lax, kein Präfix __Host- und kein Max-Age, der Browser verwirft es also beim Schließen. Der Rückruf der Anmeldung löscht es, sobald er den Schritt der Sitzung erreicht, gleich mit welchem Ergebnis. Sein signierter Wert gilt 10 Minuten. Die Sitzung dauert 2 Stunden ohne Aktivität und höchstens 12 Stunden. Das sind Vorgaben von govue (session.DefaultIdle und session.DefaultLifetime in govue v0.15.0). solobill übergibt dem Sitzungsmanager nur den Speicher und die Angabe zu einfachem HTTP (cmd/solobill/main.go) und setzt daher keinen eigenen Wert.',
          ),
        },
        {
          type: 'p',
          text: 'Der CSRF-Schutz nutzt kein eigenes Cookie. Das Token wird aus der Sitzung abgeleitet.',
        },
        {
          type: 'p',
          text: 'Im lokalen Speicher Ihres Browsers (localStorage) liegen Ihre Wahl der Farbdarstellung (govue-theme) und Ihre Sprachwahl. Beides bleibt auf Ihrem Gerät und dient nur dazu, Ihre Auswahl wiederherzustellen.',
          notes: [unverified('Name des Schlüssels für die Sprachwahl.')],
        },
      ],
    },
    {
      title: '5. Rechtsgrundlagen',
      blocks: [
        {
          type: 'ul',
          items: [
            {
              text: 'Konto, Anmeldung, Sitzung und Erbringung des Dienstes: Vertrag, Art. 6 Abs. 1 lit. b DSGVO.',
            },
            {
              text: 'Server-Logs und Schutz vor Missbrauch: berechtigtes Interesse, Art. 6 Abs. 1 lit. f DSGVO. Unser Interesse ist ein sicherer und stabiler Betrieb.',
            },
            {
              text: 'Aufbewahrung von Buchungsdaten, soweit wir selbst gesetzlich verpflichtet sind: Art. 6 Abs. 1 lit. c DSGVO.',
              notes: [
                decision(
                  'Ob und welche Pflichten den Anbieter selbst treffen, prüft eine Rechtsanwältin oder ein Rechtsanwalt. Die Aufbewahrungspflichten des Nutzers (§ 147 AO, § 14b UStG) treffen den Nutzer, nicht den Anbieter.',
                ),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '6. Empfänger',
      blocks: [
        {
          type: 'ul',
          items: [
            {
              text: 'Wir betreiben den Dienst selbst auf eigener Hardware in Deutschland. Es gibt keinen Hosting-Anbieter.',
              notes: [decision('Der Eigentümer bestätigt.')],
            },
            {
              text: 'E-Mail: Die Anwendung versendet im Stand des Repositorys keine E-Mail. Die geplante Registrierung bringt sie.',
              notes: [
                decision(
                  'Name und Betreiber des SMTP-Dienstes, siehe Anlage 3 der Vereinbarung zur Auftragsverarbeitung.',
                ),
              ],
            },
            {
              text: 'Identitätsanbieter: Melden Sie sich über OIDC an, nutzt die Anmeldung den Identitätsanbieter des Dienstes (derzeit Keycloak).',
              notes: [
                decision(
                  'Wer ihn betreibt und ob er für Nutzer der Anwendung offen ist. Der Eigentümer legt fest, ob die Anmeldung über OIDC für öffentliche Nutzer gilt.',
                ),
              ],
            },
            {
              text: 'Weitere Empfänger gibt es nicht.',
              notes: [decision('Der Eigentümer bestätigt.')],
            },
          ],
        },
        {
          type: 'p',
          text: 'Eine Übermittlung in ein Drittland findet nicht statt.',
          notes: [decision('Gilt auch für Sicherungen und den E-Mail-Dienst.')],
        },
      ],
    },
    {
      title: '7. Speicherdauer',
      blocks: [
        {
          type: 'ul',
          items: [
            {
              text: 'Konto und Buchungen: bis zum Ende des Vertrags. Ausgestellte Dokumente, gebuchte Zahlungen, gebuchte Ausgaben, gebuchte sonstige Einnahmen und Belege und andere Dateien sind unveränderlich. Die Anwendung löscht sie nicht. Entwürfe von Dokumenten, Ausgaben und sonstigen Einnahmen und einzelne Passkeys können Sie löschen. Kunden und Katalogartikel werden nur als gelöscht markiert.',
              notes: [
                unverified(
                  'Es gibt keinen Weg, ein Konto, einen Mandanten oder alle Daten eines Kontos zu löschen. Der Eigentümer legt fest, wann und wie nach dem Vertragsende gelöscht wird, siehe Vereinbarung zur Auftragsverarbeitung, Ziffer 9.',
                ),
              ],
            },
            {
              text: 'Einladungen: bis zur Einlösung oder zum Ablauf.',
              notes: [unverified('Ob abgelaufene Einladungen gelöscht werden.')],
            },
            { text: 'Logs:', notes: [decision('Dauer')] },
            { text: 'Sicherungen:', notes: [decision('Rhythmus und Aufbewahrung')] },
          ],
        },
      ],
    },
    {
      title: '8. Ihre Rechte',
      blocks: [
        { type: 'p', text: 'Sie haben das Recht auf:' },
        {
          type: 'ul',
          items: [
            { text: 'Auskunft (Art. 15 DSGVO)' },
            { text: 'Berichtigung (Art. 16 DSGVO)' },
            { text: 'Löschung (Art. 17 DSGVO), soweit keine Aufbewahrungspflicht entgegensteht' },
            { text: 'Einschränkung der Verarbeitung (Art. 18 DSGVO)' },
            { text: 'Datenübertragbarkeit (Art. 20 DSGVO)' },
            {
              text: 'Widerspruch gegen Verarbeitungen auf Grundlage von Art. 6 Abs. 1 lit. f DSGVO (Art. 21 DSGVO)',
            },
          ],
        },
        {
          type: 'p',
          text: 'Wenden Sie sich an {contact}. Daten Ihrer Kunden im Dienst betreffen den Nutzer als Verantwortlichen. Wenn Sie als Kunde eines Nutzers Auskunft wünschen, wenden Sie sich an diesen Nutzer.',
        },
        {
          type: 'p',
          text: 'Sie haben das Recht, sich bei einer Aufsichtsbehörde zu beschweren.',
          notes: [
            decision(
              'Zuständige Aufsichtsbehörde mit Anschrift. Vorschlag: die Landesbeauftragte für Datenschutz und Informationsfreiheit Nordrhein-Westfalen. Der Eigentümer bestätigt.',
            ),
          ],
        },
        {
          type: 'p',
          text: 'Eine Pflicht, Daten bereitzustellen, besteht vertraglich: Ohne E-Mail-Adresse und Zugangsdaten können wir kein Konto führen. Eine automatisierte Entscheidungsfindung einschließlich Profiling findet nicht statt.',
        },
      ],
    },
    {
      title: '9. Sicherheit',
      blocks: [
        {
          type: 'p',
          text: 'Die Verbindung zur Anwendung ist per TLS verschlüsselt. Weitere Maßnahmen stehen in Anlage 2 der Vereinbarung zur Auftragsverarbeitung.',
          notes: [unverified('TLS am Ingress.')],
        },
      ],
    },
    {
      title: '10. Änderungen',
      blocks: [
        {
          type: 'p',
          text: 'Wir passen diese Erklärung an, wenn sich der Dienst oder die Rechtslage ändert.',
        },
      ],
    },
  ],
  stand: {
    text: 'Stand:',
    notes: [decision('Datum der Veröffentlichung')],
  },
}
