// SPDX-License-Identifier: Elastic-2.0

/** Joins the objects of a PDF, numbered from 1, with the first as its catalog. */
function file(objects: string[]) {
  let pdf = '%PDF-1.7\n'
  let index = `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n`
  for (const [i, object] of objects.entries()) {
    index += String(pdf.length).padStart(10, '0') + ' 00000 n \n'
    pdf += `${i + 1} 0 obj\n${object}\nendobj\n`
  }
  const end = `trailer\n<< /Size ${objects.length + 1} /Root 1 0 R >>\nstartxref\n${pdf.length}\n%%EOF\n`
  return Buffer.from(pdf + index + end, 'latin1')
}

const linesPerPage = 20

/**
 * An A4 PDF of the input of a form. Its texts are where the templates of the server put them, so the
 * numbers of the lines are in the same column.
 */
export function draftDocument(draft: {
  title: string
  introduction?: string
  notes?: string
  lines: { description: string }[]
}) {
  const write = (text: string, x: number, y: number, size = 9.6) => {
    const safe = text.replace(/[\\()]/g, '\\$&').replace(/[^\x20-\xff]/g, '?')
    return `BT /F1 ${size} Tf 1 0 0 1 ${x} ${y} Tm (${safe}) Tj ET`
  }
  const count = Math.max(1, Math.ceil(draft.lines.length / linesPerPage))
  const pages = Array.from({ length: count }, (_, page) => {
    const rows = draft.lines.slice(page * linesPerPage, (page + 1) * linesPerPage)
    const first =
      page === 0 ? [write(draft.title, 56.7, 760, 17), write(draft.introduction ?? '', 56.7, 640)] : []
    const end = 600 - rows.length * 22
    return [
      ...first,
      ...rows.flatMap((row, index) => [
        write(`${page * linesPerPage + index + 1}.`, 59.53, 600 - index * 22),
        write(row.description, 85, 600 - index * 22),
      ]),
      ...(page === count - 1 ? [write(draft.notes ?? '', 56.7, end - 40)] : []),
    ].join('\n')
  })
  return file([
    '<< /Type /Catalog /Pages 2 0 R >>',
    `<< /Type /Pages /Count ${count} /Kids [${pages.map((_, i) => `${4 + i * 2} 0 R`).join(' ')}] >>`,
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>',
    ...pages.flatMap((text, i) => [
      `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595.28 841.89] /Resources << /Font << /F1 3 0 R >> >> /Contents ${5 + i * 2} 0 R >>`,
      `<< /Length ${text.length} >>\nstream\n${text}\nendstream`,
    ]),
  ])
}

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
  return file(objects)
}

export function softwareReceipt() {
  const text = `BT /F1 20 Tf 40 698 Td (Muster Software GmbH) Tj /F1 12 Tf 290 0 Td (Rechnung MS-4711) Tj
 -290 -75 Td (Jahreslizenz Editor) Tj 330 0 Td (74,79 EUR) Tj
 -165 -60 Td (Umsatzsteuer 19 %) Tj 165 0 Td (14,21 EUR) Tj
 -165 -36 Td (Gesamt) Tj 165 0 Td (89,00 EUR) Tj ET`
  return file([
    '<< /Type /Catalog /Pages 2 0 R >>',
    '<< /Type /Pages /Count 1 /Kids [3 0 R] >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 540 764] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>',
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>',
    `<< /Length ${text.length} >>\nstream\n${text}\nendstream`,
  ])
}
