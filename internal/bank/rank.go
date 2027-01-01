// SPDX-License-Identifier: Elastic-2.0

package bank

import (
	"slices"
	"strings"
	"unicode"

	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
)

// minName is the shortest name that says anything.
const minName = 4

// The places of a suggestion, the best one first.
const (
	placeNumberAmount = iota
	placeNumber
	placeBooking
	placeAmountName
	placeAmount
	placeName
)

// candidates are the open invoices, prepared once for all the transactions. A transaction looks up
// the invoices that can fit, so the work does not grow with their number times that of the
// transactions. An invoice is known by its index in open.
type candidates struct {
	open    []invoice.OpenInvoice
	numbers *numberTree
	// amounts holds the invoices of each open amount.
	amounts map[int64][]int
	// names are the different names of the customers, nameOf the one of each invoice and invoicesOf
	// the invoices of each name.
	names      []string
	nameOf     []int
	invoicesOf [][]int
	// holding has the names with a part, rarest each name once, under its part that the fewest have.
	holding, rarest map[part][]int
	payers          map[payerKey]payer
}

func prepare(open []invoice.OpenInvoice) *candidates {
	c := &candidates{
		open: open, numbers: &numberTree{}, amounts: map[int64][]int{}, nameOf: make([]int, len(open)),
		holding: map[part][]int{}, rarest: map[part][]int{}, payers: map[payerKey]payer{},
	}
	known := map[string]int{}
	for i := range open {
		name := plain(open[i].CustomerName)
		id, ok := known[name]
		if !ok {
			id = len(c.names)
			known[name] = id
			c.names, c.invoicesOf = append(c.names, name), append(c.invoicesOf, nil)
		}
		c.nameOf[i], c.invoicesOf[id] = id, append(c.invoicesOf[id], i)
		c.amounts[open[i].OpenCents] = append(c.amounts[open[i].OpenCents], i)
		for _, n := range open[i].Numbers {
			c.numbers.add(numberLetters(n), i)
		}
	}
	for id, name := range c.names {
		for _, p := range parts(name) {
			c.holding[p] = append(c.holding[p], id)
		}
	}
	for id, name := range c.names {
		if all := parts(name); len(all) > 0 {
			p := slices.MinFunc(all, func(a, b part) int { return len(c.holding[a]) - len(c.holding[b]) })
			c.rarest[p] = append(c.rarest[p], id)
		}
	}
	return c
}

type ranked struct {
	place int
	Suggestion
}

// rank returns the first suggestions of a transaction, at most limit: number with amount, number,
// booking with the same amount, amount with name, amount, name. Invoices with the same reasons keep
// their order. An invoice without a reason is no suggestion.
func (c *candidates) rank(t Row, bookings []bookkeeping.Booking, limit int) []ranked {
	found := []ranked{}
	add := func(place, i int, reasons ...string) {
		amount := max(c.open[i].OpenCents, -c.open[i].OpenCents)
		found = append(found, ranked{place: place, Suggestion: Suggestion{
			Reasons: reasons, AmountCents: min(amount, max(t.RestCents, -t.RestCents)), Invoice: &c.open[i],
		}})
	}
	var who payer
	var numbered []int
	if concernsInvoices(t) {
		who = c.payer(payerKey{name: plain(t.CounterpartyName), refund: t.RestCents < 0})
		numbered = slices.DeleteFunc(c.numbers.in(letters(t.Purpose)), func(i int) bool { return !fits(c.open[i], t.RestCents < 0) })
	}
	exact := func(i int) bool { return c.open[i].OpenCents == t.RestCents }
	same := func(i int) bool { return who.names[c.nameOf[i]] }
	for _, i := range numbered {
		if !exact(i) {
			continue
		}
		if same(i) {
			add(placeNumberAmount, i, ReasonNumber, ReasonAmount, ReasonName)
		} else {
			add(placeNumberAmount, i, ReasonNumber, ReasonAmount)
		}
	}
	for _, i := range numbered {
		if exact(i) {
			continue
		}
		if same(i) {
			add(placeNumber, i, ReasonNumber, ReasonName)
		} else {
			add(placeNumber, i, ReasonNumber)
		}
	}
	for i := range bookings {
		found = append(found, ranked{place: placeBooking, Suggestion: Suggestion{
			Reasons: []string{ReasonAmount}, AmountCents: bookings[i].GrossCents, Booking: &bookings[i],
		}})
	}
	if !concernsInvoices(t) {
		return found[:min(len(found), limit)]
	}
	// Each list below ends as soon as there are enough. What it skips is already in found, so it
	// skips only a few.
	from := func(list []int, place int, fits func(i int) bool, reasons ...string) {
		for _, i := range list {
			if len(found) >= limit {
				return
			}
			if _, known := slices.BinarySearch(numbered, i); !known && fits(i) {
				add(place, i, reasons...)
			}
		}
	}
	amounts := c.amounts[t.RestCents]
	both := amounts
	if len(who.open) < len(both) {
		both = who.open
	}
	from(both, placeAmountName, func(i int) bool { return exact(i) && same(i) }, ReasonAmount, ReasonName)
	from(amounts, placeAmount, func(i int) bool { return !same(i) }, ReasonAmount)
	from(who.open, placeName, func(i int) bool { return !exact(i) }, ReasonName)
	return found[:min(len(found), limit)]
}

// fits reports whether an invoice waits for money, or for a refund.
func fits(i invoice.OpenInvoice, refund bool) bool {
	if refund {
		return i.OpenCents < 0
	}
	return i.OpenCents > 0
}

// payerKey is the plain name at the bank, and whether the money went out.
type payerKey struct {
	name   string
	refund bool
}

// payer is which names of customers are the same as one at the bank, and their invoices in order.
type payer struct {
	names map[int]bool
	open  []int
}

// payer compares a name at the bank once, and only with the names that share a part with it. Of two
// same names the longer one has every part of the shorter one, so it has the rarest too.
func (c *candidates) payer(key payerKey) payer {
	if known, ok := c.payers[key]; ok {
		return known
	}
	out := payer{names: map[int]bool{}}
	compare := func(ids []int) {
		for _, id := range ids {
			if !out.names[id] && sameName(c.names[id], key.name) {
				out.names[id] = true
				out.open = append(out.open, slices.DeleteFunc(slices.Clone(c.invoicesOf[id]), func(i int) bool { return !fits(c.open[i], key.refund) })...)
			}
		}
	}
	if all := parts(key.name); len(all) > 0 {
		fewest := c.holding[all[0]]
		for _, p := range all {
			compare(c.rarest[p])
			if held := c.holding[p]; len(held) < len(fewest) {
				fewest = held
			}
		}
		compare(fewest)
	}
	slices.Sort(out.open)
	c.payers[key] = out
	return out
}

// part is as many letters of a name as the shortest name has.
type part [minName]rune

// parts returns the different parts of a plain name, none for a name that is too short.
func parts(name string) []part {
	text := []rune(name)
	out, known := []part{}, map[part]bool{}
	for i := 0; i+minName <= len(text); i++ {
		if p := part(text[i : i+minName]); !known[p] {
			known[p] = true
			out = append(out, p)
		}
	}
	return out
}

// numberTree holds the prepared numbers of the documents, one letter at each step.
type numberTree struct {
	next map[rune]*numberTree
	// open are the invoices whose number ends here.
	open []int
}

func (n *numberTree) add(number []letter, i int) {
	if len(number) == 0 {
		return
	}
	for _, l := range number {
		if n.next == nil {
			n.next = map[rune]*numberTree{}
		}
		if n.next[l.r] == nil {
			n.next[l.r] = &numberTree{}
		}
		n = n.next[l.r]
	}
	n.open = append(n.open, i)
}

// in returns the invoices whose number is in a text, in their order: without case, with at most 3
// separators between two of its characters, and with no letter or digit right before or after it.
func (n *numberTree) in(text []letter) []int {
	out := []int{}
	for start := range text {
		if start > 0 && text[start].gap == 0 {
			continue
		}
		at := n
		for i := start; i < len(text) && (i == start || text[i].gap <= 3); i++ {
			if at = at.next[text[i].r]; at == nil {
				break
			}
			if i+1 == len(text) || text[i+1].gap > 0 {
				out = append(out, at.open...)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// letter is a letter or digit of a text in one case, with how many other characters are before it.
type letter struct {
	r   rune
	gap int
}

// letters prepares a text once for all the numbers that are searched in it.
func letters(text string) []letter {
	out, gap := []letter{}, 0
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			gap++
			continue
		}
		out = append(out, letter{r: unicode.ToLower(unicode.ToUpper(r)), gap: gap})
		gap = 0
	}
	return out
}

// numberLetters prepares the number of a document for the search in a text.
func numberLetters(number string) []letter {
	return slices.DeleteFunc(letters(number), func(l letter) bool { return !unicode.IsLetter(l.r) && !unicode.IsDigit(l.r) })
}

// plain is a name in small letters without punctuation, its words separated by one space.
func plain(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return strings.Join(words, " ")
}

// sameName reports whether one plain name holds the other one.
func sameName(a, b string) bool {
	if len([]rune(a)) > len([]rune(b)) {
		a, b = b, a
	}
	return len([]rune(a)) >= minName && strings.Contains(b, a)
}
