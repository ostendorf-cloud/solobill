// SPDX-License-Identifier: Elastic-2.0

package dataimport

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// maxAmount is the largest amount, as everywhere in the books.
const maxAmount = 1_000_000_000_000

var amountPattern = regexp.MustCompile(`^(-)?([0-9]{1,13})(?:[.,]([0-9]{1,2}))?$`)

// parseDate reads "2025-03-31" or "31.03.2025", of this or the last century.
func parseDate(s string) (time.Time, bool) {
	for _, layout := range []string{time.DateOnly, "02.01.2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, t.Year() >= 1900 && t.Year() <= 2999
		}
	}
	return time.Time{}, false
}

// parseAmount reads "1234.56" or "1234,56" as cents, with at most two decimals and without a
// thousands separator.
func parseAmount(s string) (int64, bool) {
	m := amountPattern.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	units, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil {
		return 0, false
	}
	cents, err := strconv.ParseInt((m[3] + "00")[:2], 10, 64)
	if err != nil {
		return 0, false
	}
	cents += units * 100
	if cents > maxAmount {
		return 0, false
	}
	if m[1] == "-" {
		cents = -cents
	}
	return cents, true
}

// parseRate reads "0", "7" or "19" as permyriad, with or without a percent sign.
func parseRate(s string) (int32, bool) {
	switch strings.TrimSpace(strings.TrimSuffix(s, "%")) {
	case "0":
		return 0, true
	case "7":
		return 700, true
	case "19":
		return 1900, true
	default:
		return 0, false
	}
}
