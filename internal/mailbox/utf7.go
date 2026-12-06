// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"encoding/base64"
	"strings"
	"unicode/utf16"
)

// mutf7 is the base 64 alphabet of the modified UTF-7 of RFC 3501 section
// 5.1.3: standard base 64 with "," in place of "/", and no padding.
var mutf7 = base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+,").WithPadding(base64.NoPadding)

// encodeFolder returns a folder name in the modified UTF-7 an IMAP server
// expects. Printable ASCII stays as it is, "&" becomes "&-", and every other
// run is a base 64 block of UTF-16 between "&" and "-".
func encodeFolder(name string) string {
	var b strings.Builder
	var run []uint16
	flush := func() {
		if len(run) == 0 {
			return
		}
		raw := make([]byte, 0, len(run)*2)
		for _, u := range run {
			raw = append(raw, byte(u>>8), byte(u))
		}
		b.WriteByte('&')
		b.WriteString(mutf7.EncodeToString(raw))
		b.WriteByte('-')
		run = run[:0]
	}
	for _, r := range name {
		switch {
		case r == '&':
			flush()
			b.WriteString("&-")
		case r >= 0x20 && r <= 0x7e:
			flush()
			b.WriteRune(r)
		default:
			run = append(run, utf16.Encode([]rune{r})...)
		}
	}
	flush()

	return b.String()
}
