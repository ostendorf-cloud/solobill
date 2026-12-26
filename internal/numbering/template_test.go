// SPDX-License-Identifier: Elastic-2.0

package numbering_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/solobill/internal/numbering"
)

func mustParse(t *testing.T, raw string) numbering.Template {
	t.Helper()

	tpl, err := numbering.Parse(raw)
	if err != nil {
		t.Fatalf("Parse(%q) error = %v", raw, err)
	}

	return tpl
}

func TestRender(t *testing.T) {
	t.Parallel()

	tests := []struct {
		template string
		year     int
		n        int64
		want     string
	}{
		{"RE-{year}{seq:4}", 2026, 9, "RE-20260009"},
		{"RE-{year}{seq:4}", 2026, 12345, "RE-202612345"},
		{"AN-{yy}/{seq}", 2026, 7, "AN-26/7"},
		{"R{{X}}-{year}-{seq:3}", 2026, 5, "R{X}-2026-005"},
		{"INV.{seq:2}_{year}", 2027, 3, "INV.03_2027"},
		{"_{year}{seq:9}", 2026, 1, "_2026000000001"},
	}

	for _, tt := range tests {
		t.Run(tt.template, func(t *testing.T) {
			t.Parallel()

			got, err := mustParse(t, tt.template).Render(tt.year, tt.n)
			if err != nil {
				t.Fatalf("Render() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Render() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderRefuses(t *testing.T) {
	t.Parallel()

	tpl := mustParse(t, "RE-{year}{seq}")
	for name, args := range map[string]struct {
		year int
		n    int64
	}{
		"three digit year": {999, 1},
		"five digit year":  {10000, 1},
		"zero counter":     {2026, 0},
		"negative counter": {2026, -1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := tpl.Render(args.year, args.n); err == nil {
				t.Errorf("Render(%d, %d) error = nil", args.year, args.n)
			}
		})
	}

	// A prefix of 23 characters plus "2026" and nine digits is exactly 36;
	// a ten digit counter renders 37 and is refused at render time.
	edge := mustParse(t, strings.Repeat("A", 23)+"{year}{seq}")
	if got, err := edge.Render(2026, 999_999_999); err != nil || len(got) != numbering.MaxRendered {
		t.Errorf("Render(nine digits) = %q, %v, want %d characters", got, err, numbering.MaxRendered)
	}
	if _, err := edge.Render(2026, 1_000_000_000); err == nil {
		t.Error("Render(ten digits) beyond MaxRendered error = nil")
	}
}

func TestParseLengthBoundary(t *testing.T) {
	t.Parallel()

	if _, err := numbering.Parse(strings.Repeat("A", 23) + "{year}{seq}"); err != nil {
		t.Errorf("Parse(renders 36) error = %v, want nil", err)
	}
	if _, err := numbering.Parse(strings.Repeat("A", 24) + "{year}{seq}"); !errors.Is(err, numbering.ErrTemplate) {
		t.Errorf("Parse(renders 37) error = %v, want ErrTemplate", err)
	}
}

func TestParseRefuses(t *testing.T) {
	t.Parallel()

	tests := map[string]string{ //nolint:gosec // A number format, no credential.
		"no sequence":           "RE-{year}",
		"two sequences":         "RE-{year}{seq}{seq:2}",
		"no year":               "RE-{seq:4}",
		"two years":             "RE-{year}{yy}{seq}",
		"unknown token":         "RE-{month}{year}{seq}",
		"width zero":            "RE-{year}{seq:0}",
		"width ten":             "RE-{year}{seq:10}",
		"width leading zero":    "RE-{year}{seq:04}",
		"width with sign":       "RE-{year}{seq:+4}",
		"width negative":        "RE-{year}{seq:-4}",
		"width empty":           "RE-{year}{seq:}",
		"width letter":          "RE-{year}{seq:a}",
		"no prefix":             "{year}-{seq}",
		"starts with dot":       ".RE{year}{seq}",
		"starts with hyphen":    "-RE{year}{seq}",
		"starts with slash":     "/RE{year}{seq}",
		"double dot":            "RE..{year}{seq}",
		"double slash":          "RE//{year}{seq}",
		"space":                 "RE {year}{seq}",
		"quote":                 `RE"{year}{seq}`,
		"backslash":             `RE\{year}{seq}`,
		"control character":     "RE\t{year}{seq}",
		"non ASCII":             "RÉ-{year}{seq}",
		"unclosed brace":        "RE-{year{seq}",
		"single closing brace":  "RE}-{year}{seq}",
		"empty":                 "",
		"literal brace no year": "RE{{year}}{seq}",
	}

	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := numbering.Parse(raw); !errors.Is(err, numbering.ErrTemplate) {
				t.Errorf("Parse(%q) error = %v, want ErrTemplate", raw, err)
			}
		})
	}
}

func TestValidateChange(t *testing.T) {
	t.Parallel()

	old := mustParse(t, "RE-{year}{seq}")
	tests := []struct {
		next string
		ok   bool
	}{
		{"RE-{year}{seq}", true},
		{"RG-{year}{seq}", true},
		{"RE-{seq}{year}", false},      // can render "RE-20261" from both
		{"RE-{year}{seq:4}", false},    // padding is not the prefix
		{"RE-{year}-{seq}", false},     // a literal after the prefix
		{"RE-1{year}{seq}", false},     // old prefix is a prefix of the new one
		{"R{year}{seq}", false},        // new prefix is a prefix of the old one
		{"INV-{year}{seq}", true},      // a fully different prefix
		{"INV-{yy}{seq}", false},       // year token changed
		{"RE-{year}{{x}}{seq}", false}, // literal brace added
	}

	for _, tt := range tests {
		t.Run(tt.next, func(t *testing.T) {
			t.Parallel()

			err := numbering.ValidateChange(old, mustParse(t, tt.next))
			if tt.ok && err != nil {
				t.Errorf("ValidateChange() error = %v, want nil", err)
			}
			if !tt.ok && !errors.Is(err, numbering.ErrTemplate) {
				t.Errorf("ValidateChange() error = %v, want ErrTemplate", err)
			}
		})
	}
}

func TestValidNumber(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"RE-2024-017", "R1234", "GS_2024/3", strings.Repeat("A", numbering.MaxRendered)} {
		if err := numbering.ValidNumber(ok); err != nil {
			t.Errorf("ValidNumber(%q) error = %v", ok, err)
		}
	}

	for name, bad := range map[string]string{
		"empty":            "",
		"too long":         strings.Repeat("A", numbering.MaxRendered+1),
		"space and quotes": `RE 2024 "17"`,
		"backslash":        `RE\17`,
		"semicolon":        "RE;17",
		"newline":          "RE\n17",
		"non ASCII":        "RÉ17",
		"leading dot":      ".RE17",
		"leading hyphen":   "-RE17",
		"leading slash":    "/RE17",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if err := numbering.ValidNumber(bad); !errors.Is(err, numbering.ErrNumber) {
				t.Errorf("ValidNumber(%q) error = %v, want ErrNumber", bad, err)
			}
		})
	}
}

func TestFileName(t *testing.T) {
	t.Parallel()

	tests := map[string]string{ //nolint:gosec // A number format, no credential.
		"AN-26/7":            "AN-26_7.pdf",
		"RE-20260009-1":      "RE-20260009-1.pdf",
		`RE 2024 "17"`:       "RE_2024__17_.pdf",
		"RE17\r\nX-Evil: 1":  "RE17__X-Evil__1.pdf",
		`a\b;c'd`:            "a_b_c_d.pdf",
		"":                   "document.pdf",
		"R{X}-2026-005":      "R_X_-2026-005.pdf",
		"../../etc/passwd":   ".._.._etc_passwd.pdf",
		"RÉ":                 "R__.pdf",
		"<script>x</script>": "_script_x__script_.pdf",
	}

	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			t.Parallel()

			got := numbering.FileName(in)
			if got != want {
				t.Errorf("FileName(%q) = %q, want %q", in, got, want)
			}
			for _, bad := range []string{`"`, `\`, "\r", "\n", ";", " ", "/"} {
				if strings.Contains(got, bad) {
					t.Errorf("FileName(%q) = %q still contains %q", in, got, bad)
				}
			}
		})
	}
}

func TestDefaultQuote(t *testing.T) {
	t.Parallel()

	for format, want := range map[string]string{
		numbering.Default: "AN-{year}{seq:4}",
		"A-{year}{seq}":   "Q-{year}{seq:4}",
		"AN-{year}{seq}":  "Q-{year}{seq:4}",
		"a-{year}{seq}":   "AN-{year}{seq:4}",
	} {
		got := numbering.DefaultQuote(format)
		if got != want {
			t.Errorf("DefaultQuote(%q) = %q, want %q", format, got, want)
		}
		if numbering.PrefixesOverlap(mustParse(t, format), mustParse(t, got)) {
			t.Errorf("%q and %q overlap", format, got)
		}
	}
}

func TestPrefixesOverlap(t *testing.T) {
	t.Parallel()

	if !numbering.PrefixesOverlap(mustParse(t, "R{year}{seq}"), mustParse(t, "RE-{year}{seq}")) {
		t.Error("R and RE- overlap")
	}
	if numbering.PrefixesOverlap(mustParse(t, "RE-{year}{seq}"), mustParse(t, "AN-{year}{seq}")) {
		t.Error("RE- and AN- do not overlap")
	}
}

func TestValidCorrection(t *testing.T) {
	t.Parallel()

	longest := strings.Repeat("R", numbering.MaxRendered)
	for name, tt := range map[string]struct {
		number, original string
		seq              int
		ok               bool
	}{
		"first":            {"RE-20260009-1", "RE-20260009", 1, true},
		"40 characters":    {longest + "-999", longest, 999, true},
		"other sequence":   {"RE-20260009-2", "RE-20260009", 1, false},
		"no suffix":        {"RE-20260009", "RE-20260009", 1, false},
		"other original":   {"RE-20260008-1", "RE-20260009", 1, false},
		"sequence 0":       {"RE-20260009-0", "RE-20260009", 0, false},
		"sequence 1000":    {"RE-20260009-1000", "RE-20260009", 1000, false},
		"original is long": {longest + "R-1", longest + "R", 1, false},
	} {
		err := numbering.ValidCorrection(tt.number, tt.original, tt.seq)
		if (err == nil) != tt.ok {
			t.Errorf("%s: ValidCorrection = %v, want ok %t", name, err, tt.ok)
		}
		if err != nil && !errors.Is(err, numbering.ErrNumber) {
			t.Errorf("%s: error = %v, want ErrNumber", name, err)
		}
	}
}

func TestMatch(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		template, number string
		year             int
		n                int64
		ok               bool
	}{
		{"RE-{year}{seq:4}", "RE-20250009", 2025, 9, true},
		{"RE-{year}{seq:4}", "RE-202512345", 2025, 12345, true},
		{"AN-{yy}/{seq}", "AN-24/7", 2024, 7, true},
		{"R{{X}}-{year}-{seq:3}", "R{X}-2026-005", 2026, 5, true},
		{"RE.{seq}-{year}", "RE.41-2024", 2024, 41, true},
		{"RE{seq:2}{year}", "RE1232024", 2024, 123, true},
		{"RE-{year}{seq:4}", "RE-2025009", 0, 0, false},
		{"RE-{year}{seq:4}", "RE-202500009", 0, 0, false},
		{"RE-{year}{seq}", "RE-20250", 0, 0, false},
		{"RE-{year}{seq}", "RE-2025", 0, 0, false},
		{"RE-{year}{seq}", "RG-20251", 0, 0, false},
		{"RE-{year}{seq}", "RE-20251-1", 0, 0, false},
		{"RE.{year}{seq}", "REx20251", 0, 0, false},
		{"RE-{year}{seq}", "RE-202599999999999999999999", 0, 0, false},
	} {
		year, n, ok := mustParse(t, tt.template).Match(tt.number)
		if year != tt.year || n != tt.n || ok != tt.ok {
			t.Errorf("Match(%q, %q) = %d, %d, %v", tt.template, tt.number, year, n, ok)
		}
	}
}
