// SPDX-License-Identifier: Elastic-2.0

package bank

import (
	"cmp"
	"iter"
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

// maxLetters is how many letters of names one request compares. Names that differ share few parts,
// so normal ones stay far below it. Beyond it names count as different: a transaction still finds its
// invoice by number or amount, or finds none. rank, for the detail of one transaction, has no limit.
const maxLetters = 200_000_000

// candidates are the open invoices, prepared once for all the transactions. An invoice is known by
// its index in open.
type candidates struct {
	open    []invoice.OpenInvoice
	names   []string
	numbers *numberTree
	// amounts holds the invoices of each open amount, incoming and refunds those of each sign.
	amounts           map[int64]*group
	incoming, refunds *group
	// letters is how many more letters of names may be compared.
	letters int
}

func prepare(open []invoice.OpenInvoice) *candidates {
	c := &candidates{
		open: open, names: make([]string, len(open)), numbers: &numberTree{},
		amounts: map[int64]*group{}, incoming: &group{}, refunds: &group{}, letters: maxLetters,
	}
	for i := range open {
		c.names[i] = plain(open[i].CustomerName)
		for _, n := range open[i].Numbers {
			c.numbers.add(numberLetters(n), i, open[i].OpenCents)
		}
		amount := open[i].OpenCents
		if c.amounts[amount] == nil {
			c.amounts[amount] = &group{}
		}
		c.amounts[amount].add(i)
		if amount > 0 {
			c.incoming.add(i)
		} else if amount < 0 {
			c.refunds.add(i)
		}
	}
	return c
}

type ranked struct {
	place int
	Suggestion
}

// rank returns the suggestions of a transaction, at most maxSuggestions: number with amount, number,
// booking with the same amount, amount with name, amount, name. Invoices with the same reasons keep
// their order. An invoice without a reason is no suggestion.
func (c *candidates) rank(t Row, bookings []bookkeeping.Booking) []ranked {
	list := make([]int, len(c.open))
	for i := range list {
		list[i] = i
	}
	return c.order(t, bookings, list, c.numbered(t))
}

// first returns the first suggestion of rank, or nil. It looks up the one invoice that can come
// first, so the work does not grow with the number of the invoices times that of the transactions.
// The booking is the first one, or nil.
func (c *candidates) first(t Row, booking *bookkeeping.Booking) *ranked {
	var bookings []bookkeeping.Booking
	if booking != nil {
		bookings = []bookkeeping.Booking{*booking}
	}
	var list, numbered []int
	if i := c.leadingNumber(t); i >= 0 {
		list, numbered = []int{i}, []int{i}
	} else if i := c.leading(t, booking != nil); i >= 0 {
		list = []int{i}
	}
	found := c.order(t, bookings, list, numbered)
	if len(found) == 0 {
		return nil
	}
	return &found[0]
}

// leadingNumber returns the first invoice that the purpose names, one with the amount before the
// others, -1 for none.
func (c *candidates) leadingNumber(t Row) int {
	if !concernsInvoices(t) {
		return -1
	}
	exact, first := -1, -1
	for at := range c.numbers.in(letters(t.Purpose)) {
		if i, ok := at.exact[t.RestCents]; ok && (exact < 0 || i < exact) {
			exact = i
		}
		if list := at.open(t.RestCents < 0); len(list) > 0 && (first < 0 || list[0] < first) {
			first = list[0]
		}
	}
	if exact >= 0 {
		return exact
	}
	return first
}

// leading returns the invoice that comes before all the others when the purpose names none, -1 when
// none has a reason or a booking comes first.
func (c *candidates) leading(t Row, booked bool) int {
	if booked || !concernsInvoices(t) {
		return -1
	}
	name := plain(t.CounterpartyName)
	if same := c.amounts[t.RestCents]; same != nil {
		if i := c.named(same, name); i >= 0 {
			return i
		}
		return same.invoices[0]
	}
	if t.RestCents < 0 {
		return c.named(c.refunds, name)
	}
	return c.named(c.incoming, name)
}

// numbered returns the invoices that the purpose of a transaction names, in their order.
func (c *candidates) numbered(t Row) []int {
	if !concernsInvoices(t) {
		return nil
	}
	out, seen := []int{}, map[*numberTree]bool{}
	for at := range c.numbers.in(letters(t.Purpose)) {
		if !seen[at] {
			seen[at] = true
			out = append(out, at.open(t.RestCents < 0)...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// order ranks the invoices of a list, and the bookings.
func (c *candidates) order(t Row, bookings []bookkeeping.Booking, list, numbered []int) []ranked {
	found := []ranked{}
	for i := range bookings {
		found = append(found, ranked{place: placeBooking, Suggestion: Suggestion{
			Reasons: []string{ReasonAmount}, AmountCents: bookings[i].GrossCents, Booking: &bookings[i],
		}})
	}
	if !concernsInvoices(t) {
		list = nil
	}
	other, rest := plain(t.CounterpartyName), max(t.RestCents, -t.RestCents)
	for _, i := range list {
		if !fits(c.open[i], t.RestCents < 0) {
			continue
		}
		_, number := slices.BinarySearch(numbered, i)
		exact, name := c.open[i].OpenCents == t.RestCents, sameName(c.names[i], other)
		reasons := []string{}
		if number {
			reasons = append(reasons, ReasonNumber)
		}
		if exact {
			reasons = append(reasons, ReasonAmount)
		}
		if name {
			reasons = append(reasons, ReasonName)
		}
		var place int
		switch {
		case number && exact:
			place = placeNumberAmount
		case number:
			place = placeNumber
		case exact && name:
			place = placeAmountName
		case exact:
			place = placeAmount
		case name:
			place = placeName
		default:
			continue
		}
		amount := max(c.open[i].OpenCents, -c.open[i].OpenCents)
		found = append(found, ranked{place: place, Suggestion: Suggestion{
			Reasons: reasons, AmountCents: min(amount, rest), Invoice: &c.open[i],
		}})
	}
	slices.SortStableFunc(found, func(a, b ranked) int { return cmp.Compare(a.place, b.place) })
	return found[:min(len(found), maxSuggestions)]
}

// fits reports whether an invoice waits for money, or for a refund.
func fits(i invoice.OpenInvoice, refund bool) bool {
	if refund {
		return i.OpenCents < 0
	}
	return i.OpenCents > 0
}

// group is invoices in their order, in which the first one of a payer is looked up.
type group struct {
	invoices []int
	// parts has the names with each part, made when the group is first asked.
	parts map[part]held
	// known is the answer for each name at the bank, one number each.
	known map[string]int
}

// held are the names with a part, each as the first invoice of that customer: all of them, and those
// for which no other part is in fewer names.
type held struct{ all, rarest []int }

func (g *group) add(i int) { g.invoices = append(g.invoices, i) }

func (g *group) index(names []string) {
	g.parts, g.known = map[part]held{}, map[string]int{}
	first, seen := []int{}, map[string]bool{}
	for _, i := range g.invoices {
		if seen[names[i]] {
			continue
		}
		seen[names[i]] = true
		first = append(first, i)
		for p := range parts(names[i]) {
			h := g.parts[p]
			// A name may have a part twice.
			if len(h.all) == 0 || h.all[len(h.all)-1] != i {
				h.all = append(h.all, i)
				g.parts[p] = h
			}
		}
	}
	for _, i := range first {
		var rarest part
		fewest := 0
		for p := range parts(names[i]) {
			if n := len(g.parts[p].all); fewest == 0 || n < fewest {
				rarest, fewest = p, n
			}
		}
		if fewest > 0 {
			h := g.parts[rarest]
			h.rarest = append(h.rarest, i)
			g.parts[rarest] = h
		}
	}
}

// named returns the first invoice of a group whose customer has the same name as the other one, -1
// for none. It compares only names that share a part: of two same names the longer one has every
// part of the shorter one, so it has the rarest too.
func (c *candidates) named(g *group, other string) int {
	if g.known == nil {
		g.index(c.names)
	}
	if i, ok := g.known[other]; ok {
		return i
	}
	found := -1
	look := func(list []int) {
		for _, i := range list {
			if c.letters <= 0 || (found >= 0 && i >= found) {
				return
			}
			c.letters -= len(c.names[i]) + len(other)
			if sameName(c.names[i], other) {
				found = i
				return
			}
		}
	}
	var fewest []int
	started := false
	for p := range parts(other) {
		h := g.parts[p]
		look(h.rarest)
		if !started || len(h.all) < len(fewest) {
			fewest, started = h.all, true
		}
	}
	look(fewest)
	g.known[other] = found
	return found
}

// part is as many letters of a name as the shortest name has.
type part [minName]rune

// parts returns the parts of a plain name, none for a name that is too short.
func parts(name string) iter.Seq[part] {
	return func(yield func(part) bool) {
		var p part
		n := 0
		for _, r := range name {
			copy(p[:], p[1:])
			p[minName-1] = r
			if n++; n >= minName && !yield(p) {
				return
			}
		}
	}
}

// numberTree holds the prepared numbers of the documents, one letter at each step.
type numberTree struct {
	next map[rune]*numberTree
	// incoming and refunds are the invoices whose number ends here, in their order. Many may, because
	// numbers that differ only in case or separators end at one place.
	incoming, refunds []int
	// exact is the first one of each open amount.
	exact map[int64]int
}

// open returns the invoices whose number ends here and that wait for money, or for a refund.
func (n *numberTree) open(refund bool) []int {
	if refund {
		return n.refunds
	}
	return n.incoming
}

func (n *numberTree) add(number []letter, i int, cents int64) {
	if len(number) == 0 || cents == 0 {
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
	if cents > 0 {
		n.incoming = append(n.incoming, i)
	} else {
		n.refunds = append(n.refunds, i)
	}
	if n.exact == nil {
		n.exact = map[int64]int{}
	}
	if _, ok := n.exact[cents]; !ok {
		n.exact[cents] = i
	}
}

// in returns the places where a number in a text ends, one again each time the text names it: without
// case, with at most 3 separators between two of its characters, and with no letter or digit right
// before or after it.
func (n *numberTree) in(text []letter) iter.Seq[*numberTree] {
	return func(yield func(*numberTree) bool) {
		for start := range text {
			if start > 0 && text[start].gap == 0 {
				continue
			}
			at := n
			for i := start; i < len(text) && (i == start || text[i].gap <= 3); i++ {
				if at = at.next[text[i].r]; at == nil {
					break
				}
				if at.exact != nil && (i+1 == len(text) || text[i+1].gap > 0) && !yield(at) {
					return
				}
			}
		}
	}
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
