// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import "testing"

func TestEncodeFolder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "ascii", in: "INBOX", want: "INBOX"},
		{name: "ascii with separator", in: "Invoices/2026", want: "Invoices/2026"},
		{name: "ampersand", in: "R&D", want: "R&-D"},
		{name: "umlaut", in: "Entwürfe", want: "Entw&APw-rfe"},
		{name: "outside the basic plane", in: "Mail 😀", want: "Mail &2D3eAA-"},
		{name: "empty", in: "", want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := encodeFolder(tc.in); got != tc.want {
				t.Fatalf("encodeFolder(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
