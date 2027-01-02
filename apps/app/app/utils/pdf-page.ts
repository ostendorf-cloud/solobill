// SPDX-License-Identifier: Elastic-2.0

/** A piece of text on a page of a PDF: where its baseline starts, in points from the bottom left. */
export interface PageText {
  text: string
  x: number
  y: number
}

/** A box on the page in points, from the bottom left corner. */
export type PageBox = [left: number, bottom: number, right: number, top: number]

// The table of the current templates in internal/pdf/templates, in points. A template that moves its
// table changes these, and then no row is marked. Nothing else prints at the left edge of the text in
// the column of the positions, which is indented by 1 mm.
const mm = 72 / 25.4
const table = { left: 20 * mm, right: 190 * mm, position: 21 * mm }
// From the baseline to the edge of the row: the ascender or descender of Open Sans and the inset.
const above = 1.069 * 9.6 + 1.6 * mm
const below = 0.293 * 9.6 + 1.6 * mm
/** Two lines of one row are closer than this, and the totals are further away from the last row. */
const lineGap = 17

/**
 * The box of the row that prints `position`, a number counted from 1, or null when this page does not
 * have it. Rows are told apart by their number: two can have the same text.
 */
export function rowBox(texts: PageText[], position: number): PageBox | null {
  const isPosition = (item: PageText) =>
    Math.abs(item.x - table.position) < 1 && /^\d{1,3}\.$/.test(item.text.trim())
  const start = texts.find((item) => isPosition(item) && item.text.trim() === `${position}.`)
  if (!start) return null
  const next = Math.max(-Infinity, ...texts.filter((i) => isPosition(i) && i.y < start.y - 1).map((i) => i.y))
  let bottom = start.y
  for (const y of texts.map((item) => item.y).sort((a, b) => b - a))
    if (y < bottom && y > next + 1 && bottom - y < lineGap) bottom = y
  return [table.left, bottom - below, table.right, start.y + above]
}
