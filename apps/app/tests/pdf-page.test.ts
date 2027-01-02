// SPDX-License-Identifier: Elastic-2.0

import { readFile } from 'node:fs/promises'
import { getDocument } from 'pdfjs-dist/legacy/build/pdf.mjs'
import { describe, expect, it } from 'vitest'
import { rowBox, type PageText } from '../app/utils/pdf-page'

const row = (position: number, y: number, lines = 1): PageText[] => [
  { text: `${position}.`, x: 59.5, y },
  ...Array.from({ length: lines }, (_, i) => ({ text: 'Same text', x: 85, y: y - i * 13 })),
]

describe('rowBox', () => {
  const page = [...row(9, 600), ...row(10, 570, 3), ...row(11, 510), { text: 'Total', x: 340, y: 470 }]

  it('finds a row by its number and not by its text', () => {
    const boxes = [9, 10, 11].map((position) => rowBox(page, position)!)
    for (const [index, box] of boxes.entries())
      if (index > 0) expect(box[3]).toBeLessThan(boxes[index - 1]![1] + 3)
    expect(rowBox(page, 1)).toBeNull()
    expect(rowBox(page, 12)).toBeNull()
  })

  it('covers every line of a row, and not the totals below the last one', () => {
    const [, bottom, , top] = rowBox(page, 10)!
    expect(top).toBeGreaterThan(570)
    expect(bottom).toBeLessThan(544)
    expect(bottom).toBeGreaterThan(510)
    expect(rowBox(page, 11)![1]).toBeGreaterThan(480)
  })

  it('ignores a number that is not in the column of the positions', () => {
    expect(rowBox([{ text: '1.', x: 56.7, y: 600 }], 1)).toBeNull()
    expect(rowBox([{ text: '1.', x: 85, y: 600 }], 1)).toBeNull()
  })

  // The constants of rowBox belong to the template that printed this file.
  it('finds the rows of a page of the server', async () => {
    const data = new Uint8Array(await readFile(new URL('../e2e/samples/invoice.pdf', import.meta.url)))
    const pdf = await getDocument({ data, verbosity: 0 }).promise
    const { items } = await (await pdf.getPage(1)).getTextContent()
    const texts = items.flatMap((item) =>
      'str' in item
        ? [{ text: item.str, x: item.transform[4] as number, y: item.transform[5] as number }]
        : [],
    )
    for (const [position, name] of [
      [1, 'Wartung der Server'],
      [2, 'Einrichtung Backup'],
    ] as const) {
      const [left, bottom, right, top] = rowBox(texts, position)!
      const inside = texts.filter((t) => t.x >= left && t.x <= right && t.y > bottom && t.y < top)
      const printed = inside.map((t) => t.text).join('')
      expect(printed).toContain(name)
      expect(printed).not.toContain(position === 1 ? 'Einrichtung' : 'Summe')
    }
  })
})
