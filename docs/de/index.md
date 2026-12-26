---
title: solobill
description: Rechnungen für Einzelunternehmer in Deutschland, auf deinem eigenen Server.
icon: lucide:house
---

solobill schreibt Rechnungen für Einzelunternehmer in Deutschland. Du betreibst es auf deinem eigenen Server. Du pflegst deine Kunden, schreibst einen Entwurf und stellst ihn aus. Die ausgestellte Rechnung hat eine lückenlose Nummer und ein PDF, das gleich bleibt.

- [solobill starten](/getting-started/run-solobill), auf deinem Rechner mit Compose.
- [solobill mit Helm installieren](/getting-started/install-with-helm), auf einem Kubernetes-Cluster.
- [Ein Unternehmen einrichten](/guides/set-up-a-business).
- [Eine Rechnung schreiben und ausstellen](/guides/write-and-issue-an-invoice).
- [Ein Angebot schreiben und daraus eine Rechnung machen](/guides/write-a-quote).
- [Eine Rechnung korrigieren oder stornieren](/guides/correct-or-cancel-an-invoice).
- [Zahlungen erfassen](/guides/record-payments).
- [Sonstige Einnahmen erfassen](/guides/record-other-income).
- [Ausgaben erfassen](/guides/record-expenses), mit ihren Belegen.
- [Bankumsätze importieren](/guides/import-bank-transactions) und zuordnen.
- [Eine Bank verbinden](/guides/connect-a-bank), damit sie von selbst ankommen.
- [Mitteilungen bekommen](/guides/get-notifications), wenn eine Bank-Zustimmung endet oder Abrufe wiederholt fehlschlagen.
- [Das Anlagenverzeichnis führen](/guides/keep-the-asset-register) und die Abschreibung je Jahr sehen.
- [E-Rechnungen senden und empfangen](/guides/e-invoices), als ZUGFeRD und XRechnung.
- [Ein Jahr abschließen](/guides/close-a-year), mit den Zahlen der Anlage EÜR.
- [Frühere Jahre importieren](/guides/import-earlier-years) ab 2024 und mit den eingereichten Werten vergleichen.
- [Daten für eine Betriebsprüfung exportieren](/guides/export-data-for-a-tax-audit).
- [Die Verfahrensdokumentation schreiben](/guides/write-your-procedure-documentation).
- [Was eine Steuerberatung prüfen muss](/concepts/what-a-tax-advisor-must-check), bevor du dich darauf verlässt.

solobill gibt keine Steuerberatung. Keine Behörde zertifiziert Software dieser Art, und niemand hat solobill geprüft.

## Grenzen

- Eine ausgestellte Rechnung lässt sich nicht ändern. Eine [Korrektur oder Stornierung](/guides/correct-or-cancel-an-invoice) ist ein neues Dokument.
- Die einzige Währung ist der Euro.
- solobill rechnet die Zahlen der Anlage EÜR und der Anlage AVEÜR aus und übermittelt nichts an das Finanzamt.
- Belege und Logos brauchen einen [S3-Speicher mit Objektsperre](/operations/file-store).
- Es verschickt keine Mails.
- Es gibt keinen gehosteten Dienst.
