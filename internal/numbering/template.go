// SPDX-License-Identifier: Elastic-2.0

// Package numbering parses, checks and renders the format of invoice numbers, and checks every
// display number. Pure: no database, no clock, no I/O.
//
// Grammar of a format:
//
//   - {year} is the four digit year of the number, {yy} its last two digits.
//   - {seq} is the counter without padding, {seq:N} padded with zeros to at least N digits. N is
//     one digit from 1 to 9.
//   - {{ and }} are a literal { and }.
//   - Every other character is an ASCII letter, a digit, "-", "_", "." or "/".
//   - Exactly one sequence token and exactly one year token.
//   - The format starts with a literal prefix that begins with a letter, a digit or "_".
//   - The literal text never holds ".." or "//".
//
// A rendered number is at most MaxRendered characters, so the suffix of a correction still fits.
package numbering

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// MaxDisplay is the longest display number solobill stores, corrections
// included.
const MaxDisplay = 40

// MaxRendered is the longest number a template may render, and the
// longest original number an import may bring in, leaving room for a
// correction suffix of up to four characters.
const MaxRendered = MaxDisplay - 4

// worstSeq is the counter value a template is checked against at save:
// nine digits, far beyond any real yearly count.
const worstSeq = 999_999_999

// ErrTemplate wraps every template validation error.
var ErrTemplate = errors.New("numbering: invalid template")

// ErrNumber wraps every display number validation error.
var ErrNumber = errors.New("numbering: invalid display number")

type tokenKind int

const (
	literal tokenKind = iota
	year
	yearShort
	seq
)

type part struct {
	kind  tokenKind
	text  string
	width int
}

// Template is a parsed, valid template.
type Template struct {
	raw    string
	parts  []part
	prefix string
}

// Prefix is the literal text before the first token.
func (t Template) Prefix() string { return t.prefix }

// body is the template after its prefix, in a form that compares two
// templates' tokens and literals.
func (t Template) body() string {
	var b strings.Builder
	for _, p := range t.parts[1:] {
		switch p.kind {
		case literal:
			b.WriteString("L(" + p.text + ")")
		case year:
			b.WriteString("{year}")
		case yearShort:
			b.WriteString("{yy}")
		case seq:
			fmt.Fprintf(&b, "{seq:%d}", p.width)
		}
	}

	return b.String()
}

// Parse validates raw and returns the parsed template. Every error wraps
// ErrTemplate and names the position.
func Parse(raw string) (Template, error) {
	t := Template{raw: raw}
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			t.parts = append(t.parts, part{kind: literal, text: lit.String()})
			lit.Reset()
		}
	}

	seqs, years := 0, 0
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c == '{' && i+1 < len(raw) && raw[i+1] == '{':
			lit.WriteByte('{')
			i++
		case c == '}' && i+1 < len(raw) && raw[i+1] == '}':
			lit.WriteByte('}')
			i++
		case c == '{':
			end := strings.IndexByte(raw[i:], '}')
			if end < 0 {
				return Template{}, fmt.Errorf("%w: unclosed { at %d", ErrTemplate, i)
			}
			flush()
			p, err := parseToken(raw[i+1 : i+end])
			if err != nil {
				return Template{}, fmt.Errorf("%w: %w at %d", ErrTemplate, err, i)
			}
			if p.kind == seq {
				seqs++
			} else {
				years++
			}
			t.parts = append(t.parts, p)
			i += end
		case c == '}':
			return Template{}, fmt.Errorf("%w: single } at %d, write }} for a literal brace", ErrTemplate, i)
		case allowed(c):
			lit.WriteByte(c)
		default:
			return Template{}, fmt.Errorf("%w: character %q at %d is not allowed", ErrTemplate, c, i)
		}
	}
	flush()

	if seqs != 1 {
		return Template{}, fmt.Errorf("%w: needs exactly one {seq} or {seq:N}, has %d", ErrTemplate, seqs)
	}
	if years != 1 {
		return Template{}, fmt.Errorf("%w: needs exactly one {year} or {yy}, has %d", ErrTemplate, years)
	}
	if len(t.parts) == 0 || t.parts[0].kind != literal {
		return Template{}, fmt.Errorf("%w: must start with a literal prefix", ErrTemplate)
	}
	t.prefix = t.parts[0].text
	if !startsWell(t.prefix[0]) {
		return Template{}, fmt.Errorf("%w: must not start with %q", ErrTemplate, t.prefix[0])
	}
	for _, p := range t.parts {
		if p.kind == literal && (strings.Contains(p.text, "..") || strings.Contains(p.text, "//")) {
			return Template{}, fmt.Errorf("%w: must not contain \"..\" or \"//\"", ErrTemplate)
		}
	}

	worst, err := t.render(2026, worstSeq)
	if err != nil {
		return Template{}, err
	}
	if len(worst) > MaxRendered {
		return Template{}, fmt.Errorf("%w: renders up to %d characters, at most %d allowed", ErrTemplate, len(worst), MaxRendered)
	}

	return t, nil
}

func parseToken(name string) (part, error) {
	switch {
	case name == "year":
		return part{kind: year}, nil
	case name == "yy":
		return part{kind: yearShort}, nil
	case name == "seq":
		return part{kind: seq}, nil
	case strings.HasPrefix(name, "seq:"):
		width := strings.TrimPrefix(name, "seq:")
		if len(width) != 1 || width[0] < '1' || width[0] > '9' {
			return part{}, fmt.Errorf("{%s}: the width must be one digit from 1 to 9", name)
		}

		return part{kind: seq, width: int(width[0] - '0')}, nil
	default:
		return part{}, fmt.Errorf("unknown token {%s}", name)
	}
}

// allowed is the character set of a literal and of every display number.
func allowed(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	case c == '-', c == '_', c == '.', c == '/':
		return true
	default:
		return false
	}
}

func startsWell(c byte) bool {
	return allowed(c) && c != '-' && c != '.' && c != '/'
}

// Render renders the number of counter value n in numberYear.
func (t Template) Render(numberYear int, n int64) (string, error) {
	s, err := t.render(numberYear, n)
	if err != nil {
		return "", err
	}
	if len(s) > MaxRendered {
		return "", fmt.Errorf("numbering: %q is longer than %d characters", s, MaxRendered)
	}

	return s, nil
}

// Match reads the year and the counter value back from a number that the template rendered, and is
// false for any other text. The year has a fixed width, so there is one reading. A year of two
// digits means 20yy.
func (t Template) Match(number string) (numberYear int, n int64, ok bool) {
	var pattern strings.Builder
	pattern.WriteString("^")
	short := false
	for _, p := range t.parts {
		switch p.kind {
		case literal:
			pattern.WriteString(regexp.QuoteMeta(p.text))
		case year:
			pattern.WriteString("(?P<year>[0-9]{4})")
		case yearShort:
			short = true
			pattern.WriteString("(?P<year>[0-9]{2})")
		case seq:
			pattern.WriteString("(?P<seq>[0-9]+)")
		}
	}
	pattern.WriteString("$")
	re := regexp.MustCompile(pattern.String())
	found := re.FindStringSubmatch(number)
	if found == nil {
		return 0, 0, false
	}
	numberYear, errYear := strconv.Atoi(found[re.SubexpIndex("year")])
	n, errSeq := strconv.ParseInt(found[re.SubexpIndex("seq")], 10, 64)
	if short {
		numberYear += 2000
	}
	if errYear != nil || errSeq != nil {
		return 0, 0, false
	}
	// Only what renders to the same text was rendered: this refuses a wrong padding.
	if again, err := t.Render(numberYear, n); err != nil || again != number {
		return 0, 0, false
	}
	return numberYear, n, true
}

func (t Template) render(numberYear int, n int64) (string, error) {
	if numberYear < 1000 || numberYear > 9999 {
		return "", fmt.Errorf("numbering: year %d is not four digits", numberYear)
	}
	if n < 1 {
		return "", fmt.Errorf("numbering: counter value %d must be positive", n)
	}

	var b strings.Builder
	for _, p := range t.parts {
		switch p.kind {
		case literal:
			b.WriteString(p.text)
		case year:
			b.WriteString(strconv.Itoa(numberYear))
		case yearShort:
			fmt.Fprintf(&b, "%02d", numberYear%100)
		case seq:
			fmt.Fprintf(&b, "%0*d", p.width, n)
		}
	}

	return b.String(), nil
}

// ValidNumber checks a display number that does not come from a
// template, above all an imported original number: not empty, at most
// MaxRendered characters, only the allowed character set, and not
// starting with ".", "-" or "/".
func ValidNumber(s string) error {
	if s == "" {
		return fmt.Errorf("%w: empty", ErrNumber)
	}
	if len(s) > MaxRendered {
		return fmt.Errorf("%w: %d characters, at most %d allowed", ErrNumber, len(s), MaxRendered)
	}
	if !startsWell(s[0]) {
		return fmt.Errorf("%w: must not start with %q", ErrNumber, s[0])
	}
	for i := 0; i < len(s); i++ {
		if !allowed(s[i]) {
			return fmt.Errorf("%w: character %q at %d is not allowed", ErrNumber, s[i], i)
		}
	}

	return nil
}

// ValidateChange checks a changed format once an invoice is issued. Only the prefix may change, and the new prefix
// must not overlap the old one: then no new number can equal an old one,
// because the two differ within the shorter prefix. Changing the tokens
// or the literals after the prefix is refused, because "RE-{year}{seq}"
// and "RE-{seq}{year}" can render the same string. The unique index on
// documents.display_number stays the last guard.
func ValidateChange(old, next Template) error {
	if old.raw == next.raw {
		return nil
	}
	if old.body() != next.body() {
		return fmt.Errorf("%w: after the first issued document only the prefix may change, %q to %q changes more",
			ErrTemplate, old.raw, next.raw)
	}
	if overlap(old.Prefix(), next.Prefix()) {
		return fmt.Errorf("%w: the new prefix %q overlaps the old prefix %q", ErrTemplate, next.Prefix(), old.Prefix())
	}

	return nil
}

// Default is the format of a business that saved none.
const Default = "RE-{year}{seq:4}"

// The default formats of quotes. A business whose invoice format starts with the letter of the
// first one gets the second, so the two prefixes never overlap.
const (
	defaultQuote      = "AN-{year}{seq:4}"
	defaultQuoteOther = "Q-{year}{seq:4}"
)

// MaxCorrectionSeq is the highest sequence of a correction: its suffix has at most four characters.
const MaxCorrectionSeq = 999

// DefaultQuote is the quote format of a business that saved none.
func DefaultQuote(invoiceFormat string) string {
	if strings.HasPrefix(invoiceFormat, defaultQuote[:1]) {
		return defaultQuoteOther
	}

	return defaultQuote
}

// PrefixesOverlap reports whether two formats could render the same number, because one prefix is
// the beginning of the other.
func PrefixesOverlap(a, b Template) bool { return overlap(a.Prefix(), b.Prefix()) }

// Correction is the number of the correction with the sequence seq: the number of the original,
// "-" and seq.
func Correction(original string, seq int) string { return original + "-" + strconv.Itoa(seq) }

// ValidCorrection checks the number of a correction against its original and its sequence.
func ValidCorrection(number, original string, seq int) error {
	if err := ValidNumber(original); err != nil {
		return err
	}
	if seq < 1 || seq > MaxCorrectionSeq {
		return fmt.Errorf("%w: sequence %d is not 1 to %d", ErrNumber, seq, MaxCorrectionSeq)
	}
	if number != Correction(original, seq) {
		return fmt.Errorf("%w: %q is not the number of correction %d of %q", ErrNumber, number, seq, original)
	}

	return nil
}

// FileName is the display number as a file name: every character outside
// the allowed set, and "/", becomes "_", and ".pdf" is appended. Every
// stored number already passes ValidNumber; this is defense in depth, so
// a quoted Content-Disposition filename can never be broken. An empty
// number becomes "document.pdf".
func FileName(display string) string {
	if display == "" {
		return "document.pdf"
	}
	b := []byte(display)
	for i, c := range b {
		if !allowed(c) || c == '/' {
			b[i] = '_'
		}
	}

	return string(b) + ".pdf"
}

func overlap(a, b string) bool {
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}
