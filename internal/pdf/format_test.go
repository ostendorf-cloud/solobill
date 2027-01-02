// SPDX-License-Identifier: Elastic-2.0

package pdf

import (
	"math"
	"strings"
	"testing"
)

func TestFormatCents(t *testing.T) {
	cases := []struct {
		cents int64
		lang  string
		want  string
	}{
		{0, "de-DE", "0,00 EUR"},
		{5, "de-DE", "0,05 EUR"},
		{123456, "de-DE", "1.234,56 EUR"},
		{123456, "en-US", "1,234.56 EUR"},
		{100000000, "de-DE", "1.000.000,00 EUR"},
		{-2500, "de-DE", "-25,00 EUR"},
		{-123456, "en-US", "-1,234.56 EUR"},
		{99999, "de-DE", "999,99 EUR"},
		{math.MinInt64, "en-US", "-92,233,720,368,547,758.08 EUR"},
	}
	for _, c := range cases {
		if got := FormatCents(c.cents, "EUR", c.lang); got != c.want {
			t.Errorf("FormatCents(%d, %s) = %q, want %q", c.cents, c.lang, got, c.want)
		}
	}
}

func TestFormatEuro(t *testing.T) {
	nbsp := string(noBreakSpace)
	for cents, want := range map[int64]string{
		0: "€" + nbsp + "0,00", 108000: "€" + nbsp + "1.080,00", -5100: "-€" + nbsp + "51,00",
		999999999: "€" + nbsp + "9.999.999,99", math.MinInt64: "-€" + nbsp + "92.233.720.368.547.758,08",
	} {
		if got := formatEuro(cents, "de-DE"); got != want {
			t.Errorf("formatEuro(%d) = %q, want %q", cents, got, want)
		}
	}
}

func TestFormatQuantityAndPercent(t *testing.T) {
	nbsp := string(noBreakSpace)
	cases := []struct {
		got, want string
	}{
		{formatQuantity(1000, "de-DE"), "1"},
		{formatQuantity(1500, "de-DE"), "1,5"},
		{formatQuantity(12250, "en-US"), "12.25"},
		{formatQuantity(1, "de-DE"), "0,001"},
		{formatQuantity(1234000, "de-DE"), "1.234"},
		{formatPercent(1900, "de-DE"), "19" + nbsp + "%"},
		{formatPercent(700, "en-US"), "7%"},
		{formatPercent(1050, "de-DE"), "10,5" + nbsp + "%"},
		{formatPercent(0, "de-DE"), "0" + nbsp + "%"},
		{formatPercent(25, "en-US"), "0.25%"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestFormatDate(t *testing.T) {
	cases := []struct {
		in, lang, want string
	}{
		{"2026-12-05", "de-DE", "05.12.2026"},
		{"2026-12-05", "en-US", strings.ReplaceAll("5 December 2026", " ", string(noBreakSpace))},
		{"2026-01-31", "en-US", strings.ReplaceAll("31 January 2026", " ", string(noBreakSpace))},
		{"not a date", "de-DE", "not a date"},
	}
	for _, c := range cases {
		if got := formatDate(c.in, c.lang); got != c.want {
			t.Errorf("formatDate(%q, %s) = %q, want %q", c.in, c.lang, got, c.want)
		}
	}
}

func TestSplitLines(t *testing.T) {
	got := splitLines("a\r\nb\n\n")
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("splitLines = %q", got)
	}
	if got := splitLines(""); len(got) != 0 {
		t.Errorf("splitLines(\"\") = %q", got)
	}
}
