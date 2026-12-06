/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { decision, unverified, type LegalText } from './document'

// Vereinbarung zur Auftragsverarbeitung nach Art. 28 DSGVO (Issue 165),
// deutsche Fassung. Sie ist verbindlich. Der Entwurf ersetzt keinen Rechtsrat.
// Die Notizen markieren, was der Eigentümer liefern muss, was eine
// Rechtsanwältin oder ein Rechtsanwalt prüft und was Code und Chart nicht
// belegen.
export const avvDe: LegalText = {
  title: 'Vereinbarung zur Auftragsverarbeitung (AVV)',
  intro: [],
  sections: [
    {
      title: 'Parteien',
      blocks: [
        {
          type: 'ul',
          items: [
            {
              text: 'Verantwortlicher ("Auftraggeber"): der Nutzer des Dienstes, wie bei der Registrierung angegeben.',
            },
            {
              text: 'Auftragsverarbeiter ("Auftragnehmer"): {operator}, E-Mail {email}.',
            },
          ],
        },
        {
          type: 'note',
          note: decision(
            'Der Auftragnehmer nennt eine Ansprechperson für Datenschutzfragen und, falls erforderlich, einen Datenschutzbeauftragten. Ohne Entscheidung gilt die E-Mail-Adresse oben.',
          ),
        },
      ],
    },
    {
      title: '1. Gegenstand, Dauer und Anwendungsbereich',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'Der Auftragnehmer betreibt die Webanwendung solobill unter app.solobill.de. Der Auftraggeber nutzt sie für seine Buchführung nach den Nutzungsbedingungen.',
            },
            {
              text: 'Dabei speichert der Auftraggeber personenbezogene Daten Dritter im Dienst, zum Beispiel von Kunden, Lieferanten und Ansprechpersonen. Der Auftragnehmer verarbeitet diese Daten im Auftrag des Auftraggebers nach Art. 28 DSGVO.',
            },
            {
              text: 'Diese Vereinbarung gilt, solange der Auftragnehmer solche Daten für den Auftraggeber verarbeitet. Sie beginnt mit der Registrierung und endet mit dem Ende des Nutzungsvertrags und der Löschung oder Rückgabe der Daten nach Ziffer 9.',
            },
            {
              text: 'Für die Daten, die der Auftragnehmer über den Auftraggeber selbst verarbeitet (Konto, Zugangsdaten, Protokolle), ist der Auftragnehmer selbst Verantwortlicher. Das regelt die Datenschutzerklärung des Dienstes, nicht diese Vereinbarung.',
            },
            {
              text: 'Annahme der Vereinbarung:',
              notes: [
                decision(
                  'Ob der Auftraggeber den AVV bei der Registrierung gesondert annimmt oder ob die Annahme der Nutzungsbedingungen genügt. Das Registrierungskonzept lässt die Frage offen.',
                ),
              ],
            },
            {
              text: 'Wer Auftraggeber sein darf:',
              notes: [
                decision(
                  'Der Dienst richtet sich an Selbstständige, siehe Issue 28. Verarbeitet ein Verbraucher nur Daten für rein persönliche Zwecke, gilt die DSGVO nach Art. 2 Abs. 2 lit. c nicht für ihn. Der Eigentümer entscheidet, wer Auftraggeber sein darf.',
                ),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '2. Art und Zweck der Verarbeitung',
      blocks: [
        {
          type: 'p',
          text: 'Der Auftragnehmer verarbeitet die Daten, um den Dienst bereitzustellen:',
        },
        {
          type: 'ul',
          items: [
            { text: 'speichern, abrufen und anzeigen' },
            { text: 'Angebote und Rechnungen berechnen und als PDF ausgeben' },
            { text: 'Zahlungen, Ausgaben, sonstige Einnahmen und Belege erfassen' },
            { text: 'Auswertungen berechnen, zum Beispiel die EÜR, und als CSV bereitstellen' },
            {
              text: 'sichern und wiederherstellen',
              notes: [unverified('Siehe Anlage 2 und Ziffer 9.')],
            },
          ],
        },
        {
          type: 'p',
          text: 'Der Auftragnehmer verarbeitet die Daten für keinen anderen Zweck, es sei denn, ein Gesetz verlangt es. Dann teilt er dem Auftraggeber die Anforderung vorher mit, soweit das Gesetz es erlaubt.',
        },
      ],
    },
    {
      title: '3. Arten der Daten und Kreise der Betroffenen',
      blocks: [
        {
          type: 'p',
          text: 'Die Daten, die der Dienst nach den Datenbankmigrationen aufnehmen kann, stehen in Anlage 1. Kreise der Betroffenen:',
        },
        {
          type: 'ul',
          items: [
            { text: 'Kunden des Auftraggebers und deren Ansprechpersonen' },
            { text: 'Lieferanten des Auftraggebers' },
            {
              text: 'Nutzer des Auftraggebers und deren Mitarbeiter, wenn der Auftraggeber weitere Konten anlegt',
            },
            {
              text: 'sonstige Personen, deren Daten der Auftraggeber in Freitextfeldern und Belegen erfasst',
            },
          ],
        },
        {
          type: 'p',
          text: 'Besondere Kategorien personenbezogener Daten (Art. 9 DSGVO) sind nicht vorgesehen. Der Auftraggeber erfasst sie nicht im Dienst. Er kann aber nicht ausschließen, dass ein hochgeladener Beleg solche Angaben enthält.',
          notes: [decision('Der Eigentümer prüft den Satz.')],
        },
      ],
    },
    {
      title: '4. Pflichten und Rechte des Auftraggebers',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'Der Auftraggeber ist Verantwortlicher im Sinne der DSGVO. Er ist für die Rechtmäßigkeit der Verarbeitung und die Wahrung der Rechte der Betroffenen verantwortlich.',
            },
            {
              text: 'Er erteilt Weisungen in Textform. Weisungen sind diese Vereinbarung und die Nutzung des Dienstes. Eine Einzelweisung außerhalb davon erfolgt per E-Mail an {email}.',
            },
            {
              text: 'Der Auftraggeber informiert den Auftragnehmer unverzüglich, wenn er Fehler oder Unregelmäßigkeiten bei der Verarbeitung feststellt.',
            },
            {
              text: 'Der Auftraggeber nennt dem Auftragnehmer eine Ansprechperson für den Datenschutz. Die E-Mail-Adresse des Kontos gilt, bis er eine andere nennt.',
            },
          ],
        },
      ],
    },
    {
      title: '5. Pflichten des Auftragnehmers',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'Der Auftragnehmer verarbeitet die Daten nur auf dokumentierte Weisung des Auftraggebers (Art. 28 Abs. 3 lit. a DSGVO). Hält er eine Weisung für rechtswidrig, teilt er das dem Auftraggeber unverzüglich mit. Er darf die Ausführung aussetzen, bis der Auftraggeber sie bestätigt oder ändert.',
            },
            {
              text: 'Der Auftragnehmer verpflichtet die Personen, die Zugriff auf die Daten haben, zur Vertraulichkeit (Art. 28 Abs. 3 lit. b DSGVO). Derzeit hat nur der Auftragnehmer selbst Zugriff.',
              notes: [
                decision('Der Eigentümer bestätigt, dass keine weiteren Personen Zugriff haben.'),
              ],
            },
            {
              text: 'Er trifft die technischen und organisatorischen Maßnahmen der Anlage 2 (Art. 28 Abs. 3 lit. c, Art. 32 DSGVO).',
            },
            {
              text: 'Er unterstützt den Auftraggeber mit geeigneten Maßnahmen bei Anträgen Betroffener nach Kapitel III DSGVO (Art. 28 Abs. 3 lit. e). Eine Anfrage, die ein Betroffener an den Auftragnehmer richtet und die den Auftraggeber betrifft, leitet er unverzüglich weiter und beantwortet sie nicht selbst.',
            },
            {
              text: 'Er unterstützt den Auftraggeber bei den Pflichten nach Art. 32 bis 36 DSGVO (Sicherheit, Meldung von Verletzungen, Folgenabschätzung, Konsultation) im Rahmen seiner Möglichkeiten (Art. 28 Abs. 3 lit. f).',
            },
            {
              text: 'Er führt ein Verzeichnis der Verarbeitungstätigkeiten für diese Auftragsverarbeitung (Art. 30 Abs. 2 DSGVO).',
              notes: [
                unverified('Das Verzeichnis ist nicht im Repository. Der Eigentümer führt es.'),
              ],
            },
            { text: 'Er benennt die Kontaktstelle für Datenschutzfragen: {contact}.' },
          ],
        },
      ],
    },
    {
      title: '6. Meldung von Verletzungen',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'Der Auftragnehmer meldet dem Auftraggeber eine Verletzung des Schutzes personenbezogener Daten, die er bemerkt, unverzüglich in Textform.',
              notes: [
                decision(
                  'Der Eigentümer legt eine Frist fest, zum Beispiel 48 Stunden nach Kenntnis.',
                ),
              ],
            },
            {
              text: 'Die Meldung enthält, soweit bekannt: die Art der Verletzung, die betroffenen Kategorien und die ungefähre Zahl der Betroffenen und Datensätze, die wahrscheinlichen Folgen und die ergriffenen oder vorgeschlagenen Maßnahmen.',
            },
            {
              text: 'Der Auftragnehmer unterstützt den Auftraggeber bei der Meldung an die Aufsichtsbehörde und an die Betroffenen. Die Meldung an die Aufsicht und die Betroffenen liegt beim Auftraggeber.',
            },
            {
              text: 'Ablauf bei Sicherheitsvorfällen:',
              notes: [
                unverified(
                  'Ein dokumentierter Ablauf für Sicherheitsvorfälle (Erkennung, Zuständigkeit, Fristen) fehlt im Repository. Der Eigentümer legt ihn fest.',
                ),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '7. Unterauftragsverarbeiter',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'Der Auftraggeber erteilt eine allgemeine Genehmigung für Unterauftragsverarbeiter (Art. 28 Abs. 2 DSGVO). Die zum Beginn genehmigten stehen in Anlage 3.',
            },
            {
              text: 'Der Auftragnehmer informiert den Auftraggeber per E-Mail mit einer Mindestfrist vor dem Einsatz oder Austausch eines Unterauftragsverarbeiters. Der Auftraggeber kann innerhalb dieser Frist aus wichtigem datenschutzrechtlichem Grund widersprechen. Bei einem Widerspruch suchen die Parteien eine Lösung. Gelingt sie nicht, kann der Auftraggeber den Nutzungsvertrag zum Einsatztermin kündigen.',
              notes: [decision('Die Mindestfrist für die Information, zum Beispiel 30 Tage.')],
            },
            {
              text: 'Der Auftragnehmer verpflichtet jeden Unterauftragsverarbeiter vertraglich zu denselben Datenschutzpflichten wie in dieser Vereinbarung. Er haftet für dessen Pflichtverletzung wie für seine eigene.',
            },
            {
              text: 'Eine Verarbeitung durch den Auftragnehmer selbst auf eigener Hardware in Deutschland ist keine Unterauftragsverarbeitung. Es gibt keinen Hosting-Anbieter.',
              notes: [
                decision(
                  'Der Eigentümer bestätigt, dass die Hardware sich in seiner Verfügung befindet und in Deutschland steht.',
                ),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '8. Ort der Verarbeitung',
      blocks: [
        {
          type: 'p',
          text: 'Der Auftragnehmer verarbeitet die Daten in Deutschland, auf eigener Hardware. Eine Übermittlung in ein Drittland findet nicht statt.',
          notes: [
            decision(
              'Gilt auch für Sicherungen und für den SMTP-Dienst aus Anlage 3. Der Eigentümer bestätigt.',
            ),
          ],
        },
      ],
    },
    {
      title: '9. Löschung und Rückgabe',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'Nach dem Ende des Nutzungsvertrags gibt der Auftragnehmer die Daten auf Wunsch heraus und löscht sie dann, es sei denn, ein Gesetz verlangt die Speicherung (Art. 28 Abs. 3 lit. g DSGVO).',
            },
            {
              text: 'Der Auftraggeber kann Rechnungen als PDF und die EÜR als CSV selbst abrufen.',
              notes: [
                unverified(
                  'Einen vollständigen Export aller Daten eines Kontos gibt es im Code nicht. Der Eigentümer entscheidet, ob er ihn baut oder auf Anfrage liefert, und in welchem Format.',
                ),
              ],
            },
            {
              text: 'Der Dienst hat keinen Weg, ein Konto, einen Mandanten oder alle Daten eines Kontos zu löschen. Der Auftraggeber kann Entwürfe von Dokumenten, Ausgaben und sonstigen Einnahmen und einzelne Passkeys löschen. Kunden und Katalogartikel werden nur als gelöscht markiert. Ausgestellte Dokumente, gebuchte Zahlungen, gebuchte Ausgaben, gebuchte sonstige Einnahmen und hochgeladene oder erzeugte Dateien sind unveränderlich und werden von der Anwendung nie gelöscht.',
              notes: [
                unverified(
                  'Eine Löschung nach dem Vertragsende ist technisch nicht vorgesehen. Der Eigentümer entscheidet, wie und wann er löscht, auch mit Blick auf die Aufbewahrungspflichten des Auftraggebers (§ 147 AO, § 14b UStG), die ihn als Unternehmer treffen.',
                ),
              ],
            },
            {
              text: 'Sicherungen werden nach Ablauf einer Frist überschrieben.',
              notes: [
                decision('Frist.'),
                unverified('Rhythmus und Aufbewahrung der Sicherungen sind unbekannt.'),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '10. Nachweise und Kontrollen',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'Der Auftragnehmer stellt dem Auftraggeber die Informationen zur Verfügung, die zum Nachweis der Pflichten nach Art. 28 DSGVO nötig sind (Art. 28 Abs. 3 lit. h).',
            },
            {
              text: 'Der Auftraggeber darf die Einhaltung dieser Vereinbarung prüfen oder durch einen verpflichteten Dritten prüfen lassen. Er kündigt die Prüfung mit angemessener Frist an und stört den Betrieb nicht unverhältnismäßig.',
            },
            {
              text: 'Art der Prüfung:',
              notes: [
                decision(
                  'Ob die Prüfung zunächst über schriftliche Auskünfte und die Anlage 2 erfolgt und ein Vor-Ort-Besuch nur bei begründetem Anlass. Der Eigentümer legt das fest.',
                ),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '11. Haftung',
      blocks: [
        {
          type: 'p',
          text: 'Es gilt die Haftungsregelung der Nutzungsbedingungen. Die Haftung gegenüber Betroffenen bleibt unberührt (Art. 82 DSGVO).',
          notes: [
            decision(
              'Eine Rechtsanwältin oder ein Rechtsanwalt prüft das Verhältnis zur Haftungsklausel der Nutzungsbedingungen.',
            ),
          ],
        },
      ],
    },
    {
      title: '12. Schlussbestimmungen',
      blocks: [
        {
          type: 'ol',
          items: [
            { text: 'Änderungen und Nebenabreden brauchen die Textform.' },
            {
              text: 'Bei Widersprüchen zwischen dieser Vereinbarung und den Nutzungsbedingungen geht diese Vereinbarung für die Verarbeitung personenbezogener Daten vor.',
            },
            {
              text: 'Es gilt deutsches Recht. Die Vertragssprache ist Deutsch. Die englische Fassung dient der Verständlichkeit. Bei Abweichungen gilt die deutsche Fassung.',
            },
            { text: 'Unwirksame Bestimmungen berühren die übrigen nicht.' },
          ],
        },
      ],
    },
    {
      title: 'Anlage 1: Daten und Betroffene',
      blocks: [
        {
          type: 'p',
          text: 'Quelle: db/migrations, Stand des Repositorys. Der Auftraggeber entscheidet, welche Felder er ausfüllt. Die meisten Felder sind optional.',
        },
        {
          type: 'table',
          head: ['Datenbereich', 'Daten', 'Betroffene'],
          rows: [
            [
              'Kunden',
              'Name, E-Mail, USt-IdNr., Straße, PLZ, Ort, Land, weitere Dokumentfelder',
              'Kunden, Ansprechpersonen',
            ],
            [
              'Dokumente',
              'eingefrorene Rechnungs- und Angebotsdaten mit Kundenangaben, Positionen, Beträge, Nummern, Notizen (Freitext, bis 1000 Zeichen), Zahlungsbedingungen (Freitext, bis 1000 Zeichen), Kundenreferenz (Freitext, bis 200 Zeichen)',
              'Kunden',
            ],
            [
              'Zahlungen',
              'Beträge, Datum, Zahlart, Notiz (Freitext, bis 1000 Zeichen), Bezug zu Dokumenten',
              'Kunden',
            ],
            [
              'Ausgaben',
              'Lieferant (Freitext, bis 200 Zeichen), Beschreibung (Freitext, bis 1000 Zeichen), Beträge, Datum, Belegbezug',
              'Lieferanten',
            ],
            [
              'Sonstige Einnahmen',
              'Beträge, Beschreibung (Freitext, bis 1000 Zeichen), Datum',
              'beliebig, je nach Freitext',
            ],
            [
              'Dateien',
              'Zweck (Beleg, Logo, Originaldatei eines Imports, erzeugtes PDF eines Dokuments), Datei (PDF, Bild oder XML), Dateiname, Prüfsumme, Größe, Zeitpunkt, Aufbewahrungsfrist, Kennung des hochladenden Kontos',
              'beliebig, je nach Inhalt. Gespeicherte Rechnungs-PDFs enthalten Kundendaten.',
            ],
            ['Katalog', 'Artikel, Preise', 'keine'],
            [
              'Verkäuferprofil',
              'Name, Anschrift, Steuernummer, USt-IdNr., Bankverbindung, E-Mail, Telefon, Website',
              'der Auftraggeber selbst',
            ],
            ['Mandant', 'Name, Kennung (Slug)', 'der Auftraggeber selbst'],
            [
              'Konten des Auftraggebers',
              'E-Mail, Rolle, Status, Passwort-Hash, TOTP-Geheimnis, Passkey-Daten, OIDC-Subjekt',
              'Nutzer des Auftraggebers',
            ],
            [
              'Einladungen',
              'E-Mail, Rolle, Token-Hash, Ablaufzeit, Zeitpunkt der Einlösung, noch nicht bestätigtes TOTP-Geheimnis, Kennung des einladenden Kontos',
              'eingeladene Nutzer des Auftraggebers',
            ],
          ],
          notes: [
            unverified(
              'Die Liste folgt einer Durchsicht der Migrationen und nicht jeder Funktion des Codes. Anlagegüter, Zeiträume der Umsatzsteuerregelung und EÜR-Zuordnungen mit ihren Freitextfeldern fehlen noch. Vor der Veröffentlichung wird sie Feld für Feld gegen die Schemata abgeglichen.',
            ),
          ],
        },
      ],
    },
    {
      title: 'Anlage 2: Technische und organisatorische Maßnahmen',
      blocks: [
        {
          type: 'p',
          text: 'Jede Zeile nennt, woher die Aussage stammt. Eine Maßnahme ohne Nachweis im Repository ist als nicht geprüft markiert.',
        },
        { type: 'h3', text: 'Vertraulichkeit' },
        {
          type: 'ul',
          items: [
            {
              text: 'Mandantentrennung: Jede Tabelle mit einer Mandantenkennung hat eine Row Level Security. Die Tabelle tenants hat keine, denn eine Zeile dort ist ein Mandant und gehört keinem. Sie enthält nur Name und Kennung (Slug) des Mandanten. Die Anwendung löst den Slug auf, bevor ein Mandant gesetzt ist. Die Anwendung verbindet sich mit einer Rolle ohne Superuser und ohne BYPASSRLS. Nachweis: db/migrations, AGENTS.md, charts/solobill/README.md. Der Betrieb mit der richtigen Rolle kann das Chart nicht erzwingen.',
              notes: [unverified('Tatsächliche Rolle in Produktion.')],
            },
            {
              text: 'Zugangskontrolle: Passwörter werden als Argon2id-Hash gespeichert. Es gibt TOTP als zweiten Faktor, Passkeys und die Anmeldung über OIDC. Nachweis: internal/auth.',
              notes: [unverified('Argon2id-Parameter.')],
            },
            {
              text: 'Das TOTP-Geheimnis liegt im Klartext (Base32) in der Datenbank. Das gilt auch für das noch nicht bestätigte Geheimnis einer Einladung. Eine Verschlüsselung auf Anwendungsebene gibt es nicht. Nachweis: db/migrations/20261112233249_create_accounts.sql, db/migrations/20261112233253_create_invites.sql.',
            },
            {
              text: 'Sitzungen: ein Cookie mit einer zufälligen Kennung ohne eigene Bedeutung. Der Zustand der Sitzung liegt in einem Speicher auf dem Server. Das Cookie ist HttpOnly, Secure und hat in Produktion das Präfix __Host-. Nachweis: internal/config/config.go, govue session.',
            },
            {
              text: 'CSRF-Schutz für ändernde Anfragen. Nachweis: govue csrf, internal/httpapi.',
            },
            {
              text: 'Begrenzung von Anmeldeversuchen je Adresse und Konto. Nachweis: internal/httpapi/login_limits.go.',
            },
            {
              text: 'Verschlüsselte Übertragung: TLS am Ingress.',
              notes: [
                unverified(
                  'Das Chart enthält keine Zertifikatsverwaltung. Der Nachweis liegt im Infrastruktur-Repository.',
                ),
              ],
            },
            {
              text: 'Verschlüsselung ruhender Daten:',
              notes: [
                unverified(
                  'Datenträger, Datenbank und Objektspeicher sind nach dem Repository nicht verschlüsselt. Der Eigentümer nennt den Stand.',
                ),
              ],
            },
          ],
        },
        { type: 'h3', text: 'Integrität' },
        {
          type: 'ul',
          items: [
            {
              text: 'Ausgestellte Dokumente, ihre Positionen, Zahlungen, gebuchte Ausgaben, gebuchte sonstige Einnahmen und Dateidatensätze sind durch Trigger und Rechtevergabe unveränderlich. Nachweis: db/migrations, docs/concepts/solobill.md.',
            },
            {
              text: 'Belege tragen eine SHA-256-Prüfsumme. Beim Abruf wird sie neu berechnet. Nachweis: docs/concepts/solobill.md.',
            },
            {
              text: 'Der Objektspeicher soll Versionierung und Object Lock bekommen.',
              notes: [
                unverified(
                  'Das Konzept nennt beides als Betriebsanforderung. Ob es aktiv ist, steht nicht im Repository. Nach dem Konzept ist die Unterstützung durch SeaweedFS nicht gegen die eingesetzte Version geprüft.',
                ),
              ],
            },
          ],
        },
        { type: 'h3', text: 'Verfügbarkeit und Belastbarkeit' },
        {
          type: 'ul',
          items: [
            {
              text: 'Der Dienst läuft als eine Instanz der Anwendung. Ein Neustart meldet alle Nutzer ab. Nachweis: charts/solobill/README.md.',
            },
            {
              text: 'Sicherung der Datenbank und des Objektspeichers:',
              notes: [
                unverified(
                  'Das Konzept nennt die Sicherung des Clusters für die Metadaten und eine eigene Sicherung des Buckets. Rhythmus, Ort, Verschlüsselung und Wiederherstellungstest sind nicht belegt.',
                ),
              ],
            },
            {
              text: 'Gesundheitsendpunkte und Metriken: /healthz, /readyz, /metrics, nicht öffentlich geroutet. Nachweis: AGENTS.md.',
            },
          ],
        },
        { type: 'h3', text: 'Trennung' },
        {
          type: 'ul',
          items: [
            {
              text: 'Die Daten verschiedener Auftraggeber liegen in derselben Datenbank, getrennt durch Row Level Security. Es gibt keine getrennten Datenbanken je Auftraggeber.',
            },
            {
              text: 'Der Objektschlüssel enthält die Mandantenkennung. Nachweis: docs/concepts/solobill.md.',
            },
          ],
        },
        { type: 'h3', text: 'Überprüfung' },
        {
          type: 'ul',
          items: [
            {
              text: 'Tests, die die Mandantentrennung prüfen, laufen in der CI (task test:integration). Nachweis: AGENTS.md.',
            },
            {
              text: 'Regelmäßige Überprüfung der Maßnahmen und Penetrationstest:',
              notes: [unverified('Nicht belegt.')],
            },
            {
              text: 'Zugriffsprotokoll mit Zeit, Adresse, Route und Status. Ein Protokoll über Zugriffe auf einzelne Datensätze (Audit-Log) gibt es nicht.',
            },
          ],
        },
      ],
    },
    {
      title: 'Anlage 3: Unterauftragsverarbeiter',
      blocks: [
        {
          type: 'p',
          text: 'Zum Stand dieses Entwurfs gibt es keinen Unterauftragsverarbeiter.',
        },
        {
          type: 'ul',
          items: [
            {
              text: 'Hosting: Eigener Betrieb in Deutschland. Es gibt keinen Hosting-Anbieter.',
              notes: [decision('Bestätigen.')],
            },
            {
              text: 'E-Mail-Versand: Die Anwendung versendet im Stand des Repositorys keine E-Mail. Die geplante Registrierung (Issue 175) bringt einen Versand über SMTP.',
              notes: [
                decision(
                  'Name, Sitz und Betreiber des SMTP-Dienstes. Ist er ein eigener Mailserver, gibt es keinen Unterauftragsverarbeiter. Ist er ein Dienstleister, wird er hier eingetragen und braucht einen eigenen Vertrag.',
                ),
              ],
            },
            {
              text: 'Identitätsanbieter: Die Anmeldung über OIDC nutzt einen Identitätsanbieter (derzeit Keycloak).',
              notes: [
                decision(
                  'Wer ihn betreibt und ob er für Nutzer der Anwendung offen ist. Betreibt ihn ein Dritter, wird dieser hier für Nutzer eingetragen, die sich über OIDC anmelden.',
                ),
              ],
            },
            {
              text: 'Sicherungsspeicher:',
              notes: [
                decision(
                  'Ort und Betreiber. Liegt er bei einem Dritten, wird dieser hier eingetragen.',
                ),
              ],
            },
          ],
        },
      ],
    },
  ],
  stand: {
    text: 'Stand:',
    notes: [decision('Datum und Version der Vereinbarung')],
  },
}
