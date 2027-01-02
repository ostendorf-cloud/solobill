// SPDX-License-Identifier: Elastic-2.0

/** A two-page PDF with a standard font and distinct page content. */
export function sampleDocument() {
  const objects = [
    '<< /Type /Catalog /Pages 2 0 R >>',
    '<< /Type /Pages /Count 2 /Kids [3 0 R 4 0 R] >>',
    ...[6, 7].map(
      (n) =>
        `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 540 680] /Resources << /Font << /F1 5 0 R >> >> /Contents ${n} 0 R >>`,
    ),
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>',
    ...['Workshop materials', 'Details'].map((title, i) => {
      const text = `0.08 0.21 0.32 rg 0 555 540 125 re f 1 1 1 rg BT /F1 24 Tf 38 607 Td (${title}) Tj ET
 0.08 0.21 0.32 rg BT /F1 12 Tf 38 505 Td (Sample document    /    2026-03-04) Tj 0 -70 Td (Reference  100${i + 1}) Tj 0 -40 Td (Net amount) Tj 350 0 Td (EUR 100.00) Tj -350 -30 Td (VAT 19%) Tj 350 0 Td (EUR   19.00) Tj -350 -55 Td /F1 16 Tf (Total) Tj 350 0 Td (EUR 119.00) Tj ET
 0.5 0.6 0.7 rg 38 340 464 1 re f`
      return `<< /Length ${text.length} >>\nstream\n${text}\nendstream`
    }),
  ]
  return pdfFile(objects)
}

export function softwareReceipt() {
  const text = `BT /F1 20 Tf 40 698 Td (Muster Software GmbH) Tj /F1 12 Tf 290 0 Td (Rechnung MS-4711) Tj
 -290 -75 Td (Jahreslizenz Editor) Tj 330 0 Td (74,79 EUR) Tj
 -165 -60 Td (Umsatzsteuer 19 %) Tj 165 0 Td (14,21 EUR) Tj
 -165 -36 Td (Gesamt) Tj 165 0 Td (89,00 EUR) Tj ET`
  return pdfFile([
    '<< /Type /Catalog /Pages 2 0 R >>',
    '<< /Type /Pages /Count 1 /Kids [3 0 R] >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 540 764] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>',
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>',
    `<< /Length ${text.length} >>\nstream\n${text}\nendstream`,
  ])
}

function pdfFile(objects: string[]) {
  let pdf = '%PDF-1.7\n'
  const count = objects.length + 1
  let index = `xref\n0 ${count}\n0000000000 65535 f \n`
  for (const [i, object] of objects.entries()) {
    index += String(pdf.length).padStart(10, '0') + ' 00000 n \n'
    pdf += `${i + 1} 0 obj\n${object}\nendobj\n`
  }
  return Buffer.from(
    pdf + index + `trailer\n<< /Size ${count} /Root 1 0 R >>\nstartxref\n${pdf.length}\n%%EOF\n`,
  )
}
