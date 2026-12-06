// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// testKey returns a deterministic test key. It is no real key.
func testKey(fill byte) []byte {
	return bytes.Repeat([]byte{fill}, KeyBytes)
}

const placeholderPassword = "placeholder mailbox password"

func mustSealer(t *testing.T, current, previous []byte) *Sealer {
	t.Helper()

	s, err := NewSealer(current, previous)
	if err != nil {
		t.Fatalf("NewSealer: %v", err)
	}

	return s
}

func TestNewSealer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		current  []byte
		previous []byte
		wantErr  error
	}{
		{name: "current only", current: testKey(1)},
		{name: "current and previous", current: testKey(1), previous: testKey(2)},
		{name: "nil current", wantErr: ErrKeyLength},
		{name: "short current", current: testKey(1)[:31], wantErr: ErrKeyLength},
		{name: "short previous", current: testKey(1), previous: testKey(2)[:16], wantErr: ErrKeyLength},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := NewSealer(tc.current, tc.previous)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}

	t.Run("equal keys", func(t *testing.T) {
		t.Parallel()

		if _, err := NewSealer(testKey(1), testKey(1)); err == nil {
			t.Fatal("want an error for equal keys")
		}
	})
}

func TestSealer_roundTrip(t *testing.T) {
	t.Parallel()

	tenant := uuid.New()
	s := mustSealer(t, testKey(1), nil)

	for _, pw := range []string{placeholderPassword, "", "ünïcode päss", strings.Repeat("x", 4096)} {
		sealed, err := s.Seal(tenant, PurposeIMAP, pw)
		if err != nil {
			t.Fatalf("Seal: %v", err)
		}
		if pw != "" && bytes.Contains(sealed, []byte(pw)) {
			t.Fatal("the sealed value contains the plain password")
		}
		got, err := s.Open(tenant, PurposeIMAP, sealed)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		if got != pw {
			t.Fatalf("round trip changed the password")
		}
	}
}

func TestSealer_freshNonce(t *testing.T) {
	t.Parallel()

	tenant := uuid.New()
	s := mustSealer(t, testKey(1), nil)

	a, err := s.Seal(tenant, PurposeSMTP, placeholderPassword)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Seal(tenant, PurposeSMTP, placeholderPassword)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a, b) {
		t.Fatal("two seals of one password are equal, the nonce is reused")
	}
}

func TestSealer_Open_refusals(t *testing.T) {
	t.Parallel()

	tenant := uuid.New()
	s := mustSealer(t, testKey(1), nil)
	sealed, err := s.Seal(tenant, PurposeIMAP, placeholderPassword)
	if err != nil {
		t.Fatal(err)
	}

	flipped := bytes.Clone(sealed)
	flipped[len(flipped)-1] ^= 0x01
	badVersion := bytes.Clone(sealed)
	badVersion[0] = 99

	other := mustSealer(t, testKey(9), nil)

	tests := []struct {
		name    string
		sealer  *Sealer
		tenant  uuid.UUID
		purpose Purpose
		sealed  []byte
		wantErr error
	}{
		{name: "other tenant", sealer: s, tenant: uuid.New(), purpose: PurposeIMAP, sealed: sealed, wantErr: ErrCannotOpen},
		{name: "other column", sealer: s, tenant: tenant, purpose: PurposeSMTP, sealed: sealed, wantErr: ErrCannotOpen},
		{name: "changed ciphertext", sealer: s, tenant: tenant, purpose: PurposeIMAP, sealed: flipped, wantErr: ErrCannotOpen},
		{name: "unknown version", sealer: s, tenant: tenant, purpose: PurposeIMAP, sealed: badVersion, wantErr: ErrSealedFormat},
		{name: "too short", sealer: s, tenant: tenant, purpose: PurposeIMAP, sealed: sealed[:headerBytes-1], wantErr: ErrSealedFormat},
		{name: "nil", sealer: s, tenant: tenant, purpose: PurposeIMAP, sealed: nil, wantErr: ErrSealedFormat},
		{name: "unknown key", sealer: other, tenant: tenant, purpose: PurposeIMAP, sealed: sealed, wantErr: ErrUnknownKey},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := tc.sealer.Open(tc.tenant, tc.purpose, tc.sealed)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestSealer_keyChange(t *testing.T) {
	t.Parallel()

	tenant := uuid.New()
	oldKey, newKey := testKey(1), testKey(2)

	oldSealer := mustSealer(t, oldKey, nil)
	sealedOld, err := oldSealer.Seal(tenant, PurposeIMAP, placeholderPassword)
	if err != nil {
		t.Fatal(err)
	}

	// After the change the new key seals and the old key only opens.
	changed := mustSealer(t, newKey, oldKey)
	got, err := changed.Open(tenant, PurposeIMAP, sealedOld)
	if err != nil {
		t.Fatalf("Open with the previous key: %v", err)
	}
	if got != placeholderPassword {
		t.Fatal("the previous key opened a different password")
	}
	if !changed.NeedsRewrite(sealedOld) {
		t.Fatal("a value under the previous key must need a rewrite")
	}

	sealedNew, err := changed.Seal(tenant, PurposeIMAP, got)
	if err != nil {
		t.Fatal(err)
	}
	if changed.NeedsRewrite(sealedNew) {
		t.Fatal("a value under the current key must not need a rewrite")
	}

	// Once the previous key is dropped, the rewritten value still opens and
	// the old one does not.
	final := mustSealer(t, newKey, nil)
	if _, err := final.Open(tenant, PurposeIMAP, sealedNew); err != nil {
		t.Fatalf("Open after dropping the previous key: %v", err)
	}
	if _, err := final.Open(tenant, PurposeIMAP, sealedOld); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("err = %v, want ErrUnknownKey", err)
	}
	if final.NeedsRewrite(sealedOld) {
		t.Fatal("an unknown key is not a rewrite candidate")
	}
}
