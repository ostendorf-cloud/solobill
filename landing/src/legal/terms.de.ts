/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import type { TermsText } from './terms'

// Entwurf der Nutzungsbedingungen. Verbindlich ist diese deutsche Fassung.
// Jede Anmerkung des Eigentümers ist ein Eintrag mit kind "decision" oder
// "unverified". Die Liste steht in docs/legal/terms/README.md.
export const termsDe: TermsText = {
  title: 'Allgemeine Geschäftsbedingungen',
  sections: [
    {
      title: '1. Geltungsbereich und Vertragspartner',
      items: [
        {
          text: 'Diese Bedingungen gelten für die Nutzung der Webanwendung solobill unter app.solobill.de (der "Dienst").',
        },
        {
          text: 'Anbieter und Vertragspartner ist {operator}, E-Mail {email} (der "Anbieter").',
          notes: [
            {
              kind: 'decision',
              text: 'Der Eigentümer bestätigt, dass diese Angaben für den Dienst gelten. Sie stammen aus dem Impressum der Webseite solobill.de, dem Impressum der Landingpage (Pull Request 192).',
            },
          ],
        },
        {
          text: 'Nutzer ist, wer ein Konto im Dienst hat.',
          notes: [
            {
              kind: 'decision',
              text: 'Der Dienst richtet sich an Selbstständige und Einzelunternehmer (Unternehmer im Sinne von § 14 BGB). Der Eigentümer entscheidet, ob auch Verbraucher zugelassen sind, siehe Issue 28. Davon hängen Widerrufsrecht, Haftung und Preisangaben ab. Wird nur an Unternehmer verkauft, braucht der Dienst eine Bestätigung bei der Registrierung, dass der Nutzer als Unternehmer handelt.',
            },
          ],
        },
        {
          text: 'Abweichende Bedingungen des Nutzers gelten nicht, auch wenn der Anbieter ihnen nicht ausdrücklich widerspricht.',
        },
        {
          text: 'Die Bedingungen von ostendorf.tech gelten für den Dienst nicht.',
        },
      ],
    },
    {
      title: '2. Leistung',
      items: [
        {
          text: 'solobill unterstützt die Buchführung eines Einzelunternehmers. Der Dienst erstellt Angebote und Rechnungen, erfasst Zahlungen, Ausgaben und sonstige Einnahmen, führt ein Anlagenverzeichnis mit Abschreibungsplan, verwaltet Belege und rechnet eine Einnahmen-Überschuss-Rechnung (EÜR) aus den Buchungen des Nutzers.',
        },
        {
          text: 'Der Dienst ist Software, die der Anbieter über das Internet bereitstellt. Der Nutzer erhält kein Recht an Quelltext oder Software. Er erhält ein einfaches, nicht übertragbares Recht, den Dienst für seine eigenen Zwecke zu nutzen, solange der Vertrag besteht.',
        },
        {
          text: 'Der Umfang folgt der Beschreibung des Dienstes zum Zeitpunkt der Registrierung. Der Anbieter darf den Dienst weiterentwickeln und Funktionen ändern, wenn der Kern der Leistung erhalten bleibt und die Änderung dem Nutzer zumutbar ist.',
        },
        {
          text: 'Der Anbieter schuldet keinen bestimmten Erfolg, zum Beispiel keine bestimmte steuerliche Behandlung.',
        },
      ],
    },
    {
      title: '3. Keine Steuer- und Rechtsberatung',
      items: [
        {
          text: 'Der Dienst unterstützt die Buchführung. Er ersetzt keine Steuerberatung und keine Rechtsberatung. Der Anbieter berät nicht.',
        },
        {
          text: 'Die Auswertungen, insbesondere die EÜR, werden aus den Eingaben des Nutzers berechnet. Der Nutzer prüft jeden Wert, bevor er ihn in eine Steuererklärung oder einen Beleg übernimmt.',
        },
        {
          text: 'Die Pflichten zur ordnungsmäßigen Buchführung, zur Aufbewahrung, zur Abgabe von Steuer- und Umsatzsteuererklärungen und zur Richtigkeit von Rechnungsangaben bleiben beim Nutzer. Der Nutzer ist für Inhalt und Richtigkeit seiner Rechnungen und Buchungen selbst verantwortlich.',
        },
      ],
    },
    {
      title: '4. Registrierung und Konto',
      items: [
        {
          text: 'Die Nutzung setzt ein Konto voraus.',
          notes: [
            {
              kind: 'unverified',
              text: 'Eine öffentliche Registrierung gibt es im Code noch nicht. Konten entstehen derzeit durch Einladung. Wer sich registrieren darf und wie, hängt von Issue 28 und Issue 175 ab.',
            },
          ],
        },
        {
          text: 'Der Nutzer macht bei der Registrierung wahrheitsgemäße Angaben und hält sie aktuell.',
        },
        {
          text: 'Jeder Nutzer hat ein eigenes Konto. Die Zugangsdaten sind geheim zu halten und dürfen nicht an Dritte gegeben werden. Der Nutzer verwendet ein starkes Passwort und, soweit angeboten, eine zweite Stufe (TOTP) oder einen Passkey.',
        },
        {
          text: 'Der Nutzer informiert den Anbieter unverzüglich, wenn er einen Missbrauch seines Kontos vermutet.',
        },
        {
          text: 'Mit der Registrierung bestätigt der Nutzer diese Bedingungen. Der Anbieter hält die Version der Bedingungen und den Zeitpunkt der Bestätigung fest.',
          notes: [
            {
              kind: 'unverified',
              text: 'Das Speichern von Version und Zeitpunkt ist im Konzept für die Registrierung vorgesehen (docs/concepts/self-registration.md), aber nicht umgesetzt.',
            },
          ],
        },
      ],
    },
    {
      title: '5. Preis und Zahlung',
      notes: [
        {
          kind: 'decision',
          text: 'Das Preismodell steht nicht fest. Der Eigentümer legt fest: kostenlos oder kostenpflichtig, Preis, Abrechnungszeitraum, Zahlungsart, Umsatzsteuer, Verzug und eine Testphase. Bis dahin sieht der Entwurf keine Entgeltklausel vor.',
        },
        {
          kind: 'decision',
          text: 'Nach der Regel für Webseiten gibt es Bedingungen nur für einen Dienst, der etwas verkauft. Bleibt der Dienst kostenlos, entscheidet der Eigentümer, ob diese Seite und der Fußzeilenlink bleiben.',
        },
      ],
      items: [],
    },
    {
      title: '6. Verfügbarkeit und Wartung',
      items: [
        {
          text: 'Der Anbieter bemüht sich um einen störungsfreien Betrieb. Eine bestimmte Verfügbarkeit schuldet er nicht.',
          notes: [
            {
              kind: 'decision',
              text: 'Der Eigentümer entscheidet, ob er eine Verfügbarkeit in Prozent zusagt.',
            },
          ],
        },
        {
          text: 'Wartungsarbeiten, Updates und Störungen außerhalb des Einflussbereichs des Anbieters können den Dienst zeitweise unterbrechen. Der Anbieter kündigt geplante Wartung nach Möglichkeit an.',
        },
        {
          text: 'Der Dienst läuft derzeit mit einer einzigen Instanz der Anwendung. Sitzungen liegen im Arbeitsspeicher. Ein Neustart, zum Beispiel für ein Update, meldet alle Nutzer ab. Gespeicherte Daten bleiben erhalten.',
          notes: [
            {
              kind: 'unverified',
              text: 'Der Stand folgt charts/solobill/README.md und ändert sich, wenn der Betrieb auf mehrere Instanzen wechselt.',
            },
          ],
        },
      ],
    },
    {
      title: '7. Daten des Nutzers, Export, Aufbewahrung',
      items: [
        {
          text: 'Die Daten, die der Nutzer im Dienst erfasst, bleiben seine Daten. Der Anbieter nutzt sie nur, um den Dienst zu erbringen. Die Datenschutzerklärung und der Auftragsverarbeitungsvertrag des Dienstes regeln die Einzelheiten.',
          notes: [
            {
              kind: 'unverified',
              text: 'Die Datenschutzerklärung und der Auftragsverarbeitungsvertrag des Dienstes sind Entwürfe (Issue 165) und noch nicht im Dienst verlinkt.',
            },
          ],
        },
        {
          text: 'Ausgestellte Rechnungen, gebuchte Ausgaben und Zahlungen sowie hochgeladene Belege sind unveränderlich, damit die Unterlagen den Grundsätzen ordnungsmäßiger Buchführung entsprechen. Der Nutzer korrigiert sie durch eine neue Buchung, zum Beispiel eine Korrekturrechnung, nicht durch Änderung oder Löschung. Der Nutzer kann deshalb ausgestellte Dokumente und Belege nicht auf Verlangen löschen, solange die gesetzliche Aufbewahrungsfrist läuft.',
        },
        {
          text: 'Der Nutzer ist für die Aufbewahrung seiner Unterlagen selbst verantwortlich (§ 147 AO: zehn Jahre für Bücher, acht Jahre für Buchungsbelege, § 14b UStG: acht Jahre für Rechnungen). Der Anbieter empfiehlt, Rechnungen und Auswertungen regelmäßig selbst zu sichern.',
          notes: [
            {
              kind: 'decision',
              text: 'Eine Rechtsanwältin oder ein Rechtsanwalt prüft die Fristen gegen den aktuellen Gesetzestext. Sie stammen aus dem Konzept des Dienstes und sind nicht am Gesetz geprüft.',
            },
          ],
        },
        {
          text: 'Export: Der Nutzer kann Rechnungen als PDF abrufen und die EÜR eines Jahres als CSV exportieren.',
          notes: [
            {
              kind: 'unverified',
              text: 'Einen vollständigen Export aller Daten eines Kontos gibt es im Code nicht. Der Eigentümer entscheidet, ob und wie er ihn bis zur Registrierung baut oder den Export auf Anfrage zusagt.',
            },
          ],
        },
        {
          text: '[Regelung zu Sicherungen der Datenbank]',
          notes: [
            {
              kind: 'decision',
              text: 'Es gibt in diesem Repository keinen Nachweis über Sicherungen. Der Eigentümer entscheidet, ob der Anbieter Sicherungen zusagt, und nennt Rhythmus, Aufbewahrung der Sicherungen und Wiederherstellung. Bis dahin gibt der Entwurf keine Zusage zu Sicherungen oder zur Wiederherstellung.',
            },
          ],
        },
        {
          text: 'Der Nutzer darf keine rechtswidrigen Inhalte hochladen und keine Schadsoftware. Belege sind Bilder (JPEG oder PNG) oder PDF-Dokumente, die der Nutzer zur Buchführung braucht.',
        },
      ],
    },
    {
      title: '8. Pflichten des Nutzers, zulässige Nutzung',
      items: [
        {
          text: 'Der Nutzer nutzt den Dienst nur im Rahmen der Gesetze und dieser Bedingungen.',
        },
        {
          text: 'Nicht erlaubt sind:',
          bullets: [
            'Angriffe auf den Dienst, das Umgehen von Schutzmaßnahmen und das Überlasten des Dienstes',
            'automatisierte Massenabfragen',
            'der Zugriff auf Daten anderer Nutzer oder der Versuch dazu',
            'die Weitergabe des Zugangs an Dritte',
            'die Nutzung für Rechnungen, die gegen Gesetze verstoßen',
          ],
        },
        {
          text: 'Bei einem Verstoß darf der Anbieter das Konto sperren, nach Möglichkeit nach vorheriger Abmahnung.',
        },
      ],
    },
    {
      title: '9. Haftung',
      notes: [
        {
          kind: 'decision',
          text: 'Der Eigentümer und eine Rechtsanwältin oder ein Rechtsanwalt legen den Wortlaut fest. Der Entwurf nennt den üblichen Rahmen für Verträge mit Unternehmern. Für Verbraucher gelten engere Grenzen, siehe Abschnitt 1 Absatz 3.',
        },
      ],
      items: [
        {
          text: 'Der Anbieter haftet unbeschränkt bei Vorsatz und grober Fahrlässigkeit, bei Verletzung von Leben, Körper und Gesundheit, nach dem Produkthaftungsgesetz und soweit er eine Garantie übernommen hat.',
        },
        {
          text: 'Bei leichter Fahrlässigkeit haftet der Anbieter nur für die Verletzung einer wesentlichen Vertragspflicht. Das sind Pflichten, deren Erfüllung die ordnungsgemäße Durchführung des Vertrags erst möglich macht und auf die der Nutzer regelmäßig vertrauen darf. Die Haftung ist dann auf den vorhersehbaren, vertragstypischen Schaden begrenzt.',
        },
        {
          text: 'Die Haftung nach Absatz 2 ist der Höhe nach begrenzt.',
          notes: [
            {
              kind: 'decision',
              text: 'Höchstbetrag der Haftung, zum Beispiel das Entgelt eines Jahres. Ohne Preismodell nicht bestimmbar.',
            },
          ],
        },
        {
          text: 'Der Anbieter haftet nicht für steuerliche Folgen, die sich aus Eingaben des Nutzers oder aus der Übernahme von Auswertungen ohne Prüfung ergeben, außer in den Fällen von Absatz 1.',
        },
        {
          text: 'Für den Verlust von Daten haftet der Anbieter nur, wenn der Nutzer seine Daten regelmäßig selbst gesichert hat und der Schaden bei dieser Sicherung nicht eingetreten wäre.',
          notes: [
            {
              kind: 'decision',
              text: 'Dieser Absatz ist besonders genau zu prüfen, auch auf seine Wirksamkeit. Er soll nicht die Pflichten aus Abschnitt 7 aushöhlen.',
            },
          ],
        },
        {
          text: 'Die persönliche Haftung der Mitarbeiter und Erfüllungsgehilfen des Anbieters folgt Absatz 1 bis 5.',
        },
      ],
    },
    {
      title: '10. Laufzeit und Kündigung',
      items: [
        {
          text: 'Der Vertrag läuft auf unbestimmte Zeit. Der Nutzer kann jederzeit kündigen, bei einem Entgelt zum Ende des laufenden Abrechnungszeitraums. Der Anbieter kann mit einer Frist von [Frist] kündigen.',
          notes: [
            {
              kind: 'decision',
              text: 'Laufzeit und Kündigungsfristen hängen vom Preismodell ab. Der Eigentümer nennt die Frist für den Anbieter. Der Absatz ist ein Vorschlag.',
            },
          ],
        },
        {
          text: 'Das Recht zur Kündigung aus wichtigem Grund bleibt unberührt.',
        },
        {
          text: 'Nach dem Ende des Vertrags kann der Nutzer seine Daten [Frist] exportieren. Danach löscht der Anbieter das Konto und die Daten, soweit er sie nicht nach Gesetz aufbewahren muss.',
          notes: [
            {
              kind: 'decision',
              text: 'Der Eigentümer nennt die Frist für den Export, zum Beispiel 30 Tage, und entscheidet, wann gesetzlich aufzubewahrende Buchführungsdaten gelöscht werden.',
            },
            {
              kind: 'unverified',
              text: 'Der Code kennt keine Löschung eines Kontos und keinen Löschweg für Belege im Objektspeicher. Siehe die Datenschutzerklärung des Dienstes.',
            },
          ],
        },
      ],
    },
    {
      title: '11. Änderungen der Bedingungen',
      items: [
        {
          text: 'Der Anbieter darf diese Bedingungen ändern, wenn ein sachlicher Grund besteht, zum Beispiel eine geänderte Rechtslage, neue Funktionen oder eine Lücke im Text.',
        },
        {
          text: 'Er teilt die Änderung mindestens [Frist] vor ihrem Inkrafttreten per E-Mail mit und weist auf das Recht zum Widerspruch und die Folgen hin.',
          notes: [
            {
              kind: 'decision',
              text: 'Der Eigentümer nennt die Frist, zum Beispiel sechs Wochen.',
            },
          ],
        },
        {
          text: 'Widerspricht der Nutzer nicht innerhalb der Frist, gelten die neuen Bedingungen. Widerspricht er, können beide Seiten den Vertrag zum Inkrafttreten kündigen.',
          notes: [
            {
              kind: 'decision',
              text: 'Eine Rechtsanwältin oder ein Rechtsanwalt prüft diese Zustimmungsfiktion. Sie ist bei Verbrauchern nur eingeschränkt zulässig.',
            },
          ],
        },
      ],
    },
    {
      title: '12. Schlussbestimmungen',
      items: [
        {
          text: 'Es gilt deutsches Recht unter Ausschluss des UN-Kaufrechts. Gegenüber Verbrauchern gilt diese Rechtswahl nur, soweit ihnen nicht der Schutz zwingender Vorschriften ihres Aufenthaltsstaats entzogen wird.',
          notes: [
            {
              kind: 'decision',
              text: 'Eine Rechtsanwältin oder ein Rechtsanwalt prüft den Satz zu Verbrauchern. Sind Verbraucher ausgeschlossen, entfällt er.',
            },
          ],
        },
        {
          text: 'Gerichtsstand ist, soweit der Nutzer Kaufmann, juristische Person des öffentlichen Rechts oder öffentlich-rechtliches Sondervermögen ist, Aachen.',
          notes: [
            {
              kind: 'decision',
              text: 'Der Eigentümer bestätigt den Gerichtsstand.',
            },
          ],
        },
        {
          text: 'Sollte eine Bestimmung unwirksam sein, bleibt der Rest wirksam. An die Stelle der unwirksamen Bestimmung tritt die gesetzliche Regelung.',
        },
        {
          text: 'Die Vertragssprache ist Deutsch. Die englische Fassung dient der Verständlichkeit. Bei Abweichungen gilt die deutsche Fassung.',
        },
      ],
    },
  ],
  stand: {
    text: 'Stand: [Datum und Version]',
    notes: [
      {
        kind: 'decision',
        text: 'Der Eigentümer legt Datum und Version fest. Die Version ist der Wert, den die Registrierung zusammen mit der Bestätigung speichert.',
      },
    ],
  },
}
