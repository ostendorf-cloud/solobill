// SPDX-License-Identifier: Elastic-2.0
// Print strings only as data. The invisible marked copies check cell overflow.
#let d = json("data.json")

// The XML of the e-invoice, which internal/pdf writes next to this file. Its name is fixed here:
// no value of the data is a path.
#if d.at("attachment", default: "") != "" {
  pdf.attach(
    "factur-x.xml",
    relationship: "alternative",
    mime-type: "text/xml",
    description: "Factur-X/ZUGFeRD invoice",
  )
}

#let muted = luma(115)
#let rule = luma(190)
#let text-width = 170mm

#set document(title: d.document_title, author: d.seller_name, keywords: (d.template_version,))
// A line's box spans the font's ascender to its descender, so a clipping
// cell never cuts a glyph; the leading is smaller to match. No
// punctuation hangs past the end of a line (overhang), so a character
// ends where its advance ends.
#set text(
  font: "Open Sans",
  size: 9.6pt,
  lang: d.lang.slice(0, 2),
  top-edge: "ascender",
  bottom-edge: "descender",
  overhang: false,
)
#set par(leading: 0.15em, spacing: 0.9em)

#let fit-counter = counter("fit")

// marked prints s with a mark after every character, naming its cell and
// field. A mark is a zero width metadata element. The closing empty box
// keeps the last mark off the paragraph's end, where Typst places a
// trailing element at the line start instead of after the last glyph.
#let marked(id, path, s) = {
  let mark = metadata((id: id, path: path))
  [#s.clusters().map(c => if c == " " { c } else { [#c#mark<fit-char>] }).join()#box()]
}

// fit sets the content body(mark) builds into the full width of its cell.
// mark(path, text) prints a data string. The visible text carries no
// mark. A hidden, left aligned copy of it with a mark after every
// character lies on top: its line breaks are the visible text's, and
// overflow, whatever the alignment, shows as a mark right of the cell.
// (Typst positions marks inside an overflowing right aligned line
// wrongly, so the copy is left aligned.)
#let fit(flush-right: false, body) = {
  fit-counter.step()
  context {
    let id = fit-counter.get().first()
    let visible = body((path, s) => s)
    block(width: 100%, breakable: false, clip: true, {
      place(top + left, layout(size => context {
        let p = here().position()
        [#metadata((id: id, page: p.page, x: p.x, y: p.y, w: size.width))<fit-cell>]
      }))
      place(top + left, hide(block(width: 100%, body((path, s) => marked(id, path, s)))))
      if flush-right { align(right, visible) } else { visible }
    })
  }
}

// lines-of marks each line with its own field path.
#let lines-of(mark, paths, arr) = arr.enumerate().map(((i, s)) => mark(paths.at(i), s)).join(linebreak())

#let footer-body = {
  set text(size: 6.3pt)
  set par(leading: 0.1em)
  place(top + left, dx: -20mm, line(length: 210mm, stroke: 0.8pt + rule))
  v(4mm, weak: false)
  grid(columns: (44mm, 44mm, 1fr, 23mm), column-gutter: 2mm,
    ..d.footer.enumerate().map(((i, col)) => if col.len() == 0 { [] } else { fit(mark => {
      text(weight: "bold", mark(d.footer_paths.at(i).first(), col.first()))
      if col.len() > 1 {
        linebreak()
        lines-of(mark, d.footer_paths.at(i).slice(1), col.slice(1))
      }
    }) }),
    fit(flush-right: true, mark => context {
      mark("page", d.page_label + " " + str(counter(page).get().first()) + " " + d.page_of_label + " " + str(counter(page).final().first()))
    }),
  )
  if d.footer_text.len() > 0 {
    fit(mark => d.footer_text.map(s => mark("seller.footer_text", s)).join(linebreak()))
  }
}
#show: body => context {
  let height = measure(block(width: text-width, footer-body)).height
  set page(paper: "a4", margin: (left: 20mm, right: 20mm, top: 18mm, bottom: calc.max(34mm, height + 14mm)),
    footer: footer-body, footer-descent: 9mm,
    background: {
      for y in (105mm, 148.5mm, 210mm) {
        place(top + left, dy: y, line(length: 5mm, stroke: 0.4pt + rule))
      }
      if d.draft {rotate(-40deg, text(size: 95pt, weight: "bold", fill: luma(232), d.watermark))}
    },
  )
  body
}

#place(top + left, dy: -13mm, context {
  if d.at("logo", default: "") != "" {
    let natural = measure(image(d.logo))
    let scale = calc.min(95mm / natural.width, 30mm / natural.height)
    image(d.logo, width: natural.width * scale, height: natural.height * scale, alt: d.seller_name)
  } else {
    block(width: 170mm, fit(mark => text(size: 14pt, weight: "bold", mark("seller.legal_name", d.seller_name))))
  }
})
#place(top + left, dy: 26mm, block(width: 170mm, fit(flush-right: true, mark => text(size: 17pt, mark("title", d.title)))))
#v(37mm, weak: false)
#let address-width = 85mm
#let sender(mark, size) = text(size: size, {
  for (i, part) in d.at("sender", default: ()).enumerate() {
    if i > 0 {h(1.2mm); text(fill: rule, "|"); h(1.2mm)}
    text(weight: if i == 0 {"bold"} else {"regular"}, mark("seller.address", part))
  }
})
#let address = block(width: address-width, {
  fit(mark => context {
    let size = (7.4pt, 7.1pt, 6.8pt).find(size =>
      measure(sender((_, s) => s, size)).width <= address-width
    )
    sender(mark, if size == none { 6.5pt } else { size })
  })
  v(1mm)
  fit(mark => lines-of(mark, d.recipient_paths, d.recipient_lines))
})
#context {
  block(height: calc.max(48mm, measure(address).height), address)
}
#let meta-label(m, mark) = text(size: 8.6pt, weight: "bold", mark("template.meta", m.label))
#let meta-value(m, mark) = text(size: 8.6pt, mark(m.path, m.value))
#let data-row(pairs) = if pairs.len() > 0 {
  context {
    let has-subject = pairs.first().path == "subject"
    let widths = pairs.enumerate().map(((i, m)) => {
      if i == 0 { return 1fr }
      let limit = if m.path == "number" { 38mm }
        else if m.path == "customer.number" { 30mm }
        else if m.path == "issue_date" { 32mm }
        else if m.path.starts-with("service_period") or m.path == "valid_until" { 39mm }
        else { return 1fr }
      if not has-subject { return limit }
      // Give the subject what the other columns do not need.
      let plain = (_, s) => s
      calc.min(limit, calc.max(measure(meta-label(m, plain)).width, measure(meta-value(m, plain)).width) + 1mm)
    })
    grid(columns: widths, column-gutter: 2mm,
      ..pairs.enumerate().map(((i, m)) => fit(flush-right: i == pairs.len()-1 and i != 0, mark => {
        meta-label(m, mark)
        linebreak()
        meta-value(m, mark)
      })))
  }
}
#data-row(d.meta)
#data-row(d.at("references", default: ()))

// What a correction or a cancellation replaces.
#if d.at("intro", default: "") != "" {
  v(1mm)
  fit(mark => mark("corrects", d.intro))
}

// The introduction, kept together above the items.
#if d.at("introduction", default: ()).len() > 0 {
  v(2mm)
  block(breakable: false, fit(mark => d.introduction.map(line => mark("introduction", line)).join(linebreak())))
}

#v(3mm)

// Items. Every column but the description has a fixed width. The header
// row repeats on every page the table continues on.
#let vat-col(x) = if d.show_vat { (x,) } else { () }
#let head = (
  (d.columns.position, d.columns.description, d.columns.quantity, d.columns.unit)
    + vat-col(d.columns.vat_rate)
    + (d.columns.unit_price, d.columns.amount)
)
#let aligns = (left, left, right, left) + vat-col(right) + (right, right)
#let fields = ("position", "description", "quantity_thousandths", "unit") + vat-col(
  "vat_rate_permyriad",
) + ("unit_price_cents", "net_after_line_discount_cents")

// A cancellation has no items and no table.
#if d.lines.len() > 0 {
  set text(size: 9.6pt)
  table(
    columns: (9mm, 1fr, 17mm, 22mm) + vat-col(14mm) + (26mm, 25mm),
    align: (x, y) => aligns.at(x) + top,
    stroke: none, fill: (x,y) => if y == 0 {luma(224)},
    inset: (x: 1mm, y: 1.6mm),
    table.header(
      ..head
        .enumerate()
        .map(((i, h)) => fit(flush-right:aligns.at(i) == right, mark => text(weight: "bold", mark("template.columns", h)))),
    ),
    ..d
      .lines
      .enumerate()
      .map(((n, l)) => {
        let path(f) = "lines[" + str(n) + "]." + f
        let values = (l.position, none, l.quantity, l.unit) + vat-col(l.vat_rate) + (l.unit_price, l.amount)
        values
          .enumerate()
          .map(((i, v)) => table.cell(breakable: false, fit(flush-right:aligns.at(i) == right, mark => {
            if i == 0 {
              text(fill: muted, weight: "bold", mark(path("position"), v + "."))
            } else if i == 1 {
              l.description.enumerate().map(((j,s)) => text(size: if j == 0 {9.6pt} else {8.6pt}, fill: if j == 0 {black} else {muted}, mark(path("description"),s))).join(linebreak())
              if l.discount != "" {
                linebreak()
                text(size: 8pt, fill: muted, mark(path(l.discount_path), l.discount))
              }
            } else {
              mark(path(fields.at(i)), v)
            }
          })))
      })
      .flatten(),
  )
}

// Totals, kept together on one page.
#v(3mm)
#line(length: 100%, stroke: 0.4pt + rule)
#v(4mm)
// The label column grows to the widest label, so that a label and its amount share one line. The
// label of the document discount can hold a reason a person wrote: it does not count and may wrap.
#context {
  let size-of(t) = measure(if t.strong { text(size: 11pt, weight: "bold", t.label) } else { t.label }).width
  let labels = d.totals.filter(t => t.path != "totals.document_discount_cents")
  let label-width = calc.min(calc.max(56mm, ..labels.map(size-of)) + 0.1mm, 126mm)
  align(right, block(breakable: false, width: label-width + 44mm, grid(
    columns: (1fr, 40mm),
    column-gutter: 4mm,
    inset: (y: 0.9mm),
    align: (left, right),
    ..d
      .totals
      .map(t => {
        if t.strong {
          (
            grid.cell(inset: (top: 1.8mm, bottom: 0.9mm), fit(mark => text(
              size: 11pt,
              weight: "bold",
              mark(t.path, t.label),
            ))),
            grid.cell(inset: (top: 1.8mm, bottom: 0.9mm), fit(flush-right:true, mark => text(
              size: 11pt,
              weight: "bold",
              mark(t.path, t.value),
            ))),
          )
        } else {
          (fit(mark => mark(t.path, t.label)), fit(flush-right:true, mark => mark(t.path, t.value)))
        }
      })
      .flatten(),
  )))
}

// Tax note, payment terms and notes, each kept together on one page.
#for s in d.sections {
  v(3mm)
  block(breakable: false, fit(mark => {
    if s.title != "" {
      text(weight: "bold", mark("template.sections", s.title))
      linebreak()
    }
    s.lines.map(line => mark(s.path, line)).join(linebreak())
  }))
}

// The check: every marked character lies inside its cell, else the
// compile fails and names the field.
#context {
  let cells = (:)
  for c in query(<fit-cell>) {
    let point = c.location().position()
    cells.insert(str(point.page)+"-"+str(c.value.id), (x:point.x, w:c.value.w))
  }
  for m in query(<fit-char>) {
    let c = cells.at(str(m.location().position().page)+"-"+str(m.value.id))
    let x = m.location().position().x
    assert(x <= c.x + c.w + 0.05pt and x >= c.x - 0.05pt, message: "overflow: " + m.value.path)
  }
}
