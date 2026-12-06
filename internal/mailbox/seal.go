// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package mailbox is the business logic behind a tenant's own mailbox
// (issue #46): the settings and their sealed credentials, and the connection
// test for the IMAP and the SMTP server. Nothing here is an HTTP handler.
//
// The mail passwords of a tenant are encrypted by the application, never by
// the database. Sealer holds the key, which comes from a secret file, and
// the repository stores only the sealed bytes. No password is returned by a
// read, logged, or part of an error message.
package mailbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"
)

// Purpose names the column a sealed value belongs to. It is part of what the
// seal authenticates, so the IMAP password cannot be moved into the SMTP
// column and the other way round.
type Purpose string

// The two columns that hold a sealed password.
const (
	PurposeIMAP Purpose = "imap"
	PurposeSMTP Purpose = "smtp"
)

// Errors of Sealer. They never carry key or password material.
var (
	// ErrKeyLength is returned for a key that is not KeyBytes long.
	ErrKeyLength = errors.New("mailbox: credential key has the wrong length")
	// ErrSealedFormat is returned for a value that is not a sealed value.
	ErrSealedFormat = errors.New("mailbox: sealed value has an unknown format")
	// ErrUnknownKey is returned when a sealed value names a key that this
	// installation no longer has: neither the current nor the previous one.
	ErrUnknownKey = errors.New("mailbox: sealed value belongs to an unknown key")
	// ErrCannotOpen is returned when a value does not authenticate: it was
	// changed, or it belongs to another tenant or column.
	ErrCannotOpen = errors.New("mailbox: sealed value cannot be opened")
)

const (
	// KeyBytes is the key length: AES-256.
	KeyBytes = 32

	formatVersion byte = 1
	keyIDBytes         = 4
	nonceBytes         = 12
	headerBytes        = 1 + keyIDBytes + nonceBytes
)

// Sealer encrypts and decrypts mail passwords with AES-256-GCM.
//
// A sealed value is the format version, the id of the key that sealed it,
// the nonce and the ciphertext with its tag. The id is a short fingerprint of
// the key and not a secret. It lets Open pick the current or the previous key
// during a key change. The tenant id and the Purpose are the additional
// authenticated data: they are not stored, and a value only opens for the
// tenant and column it was sealed for.
type Sealer struct {
	current  keyring
	previous *keyring
	random   io.Reader
}

type keyring struct {
	id   [keyIDBytes]byte
	aead cipher.AEAD
}

// NewSealer returns a Sealer that seals with current. previous, when not
// nil, only opens values sealed before a key change.
func NewSealer(current, previous []byte) (*Sealer, error) {
	cur, err := newKeyring(current)
	if err != nil {
		return nil, fmt.Errorf("current key: %w", err)
	}
	s := &Sealer{current: cur, random: rand.Reader}
	if previous != nil {
		prev, err := newKeyring(previous)
		if err != nil {
			return nil, fmt.Errorf("previous key: %w", err)
		}
		if prev.id == cur.id {
			return nil, errors.New("mailbox: previous key equals the current key")
		}
		s.previous = &prev
	}

	return s, nil
}

func newKeyring(key []byte) (keyring, error) {
	if len(key) != KeyBytes {
		return keyring{}, ErrKeyLength
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return keyring{}, fmt.Errorf("new cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return keyring{}, fmt.Errorf("new gcm: %w", err)
	}

	sum := sha256.Sum256(append([]byte("solobill mailbox key id\x00"), key...))
	k := keyring{aead: aead}
	copy(k.id[:], sum[:keyIDBytes])

	return k, nil
}

// Seal encrypts password for tenant and purpose under the current key.
func (s *Sealer) Seal(tenant uuid.UUID, purpose Purpose, password string) ([]byte, error) {
	out := make([]byte, headerBytes, headerBytes+len(password)+s.current.aead.Overhead())
	out[0] = formatVersion
	copy(out[1:], s.current.id[:])
	nonce := out[1+keyIDBytes : headerBytes]
	if _, err := io.ReadFull(s.random, nonce); err != nil {
		return nil, fmt.Errorf("mailbox: read nonce: %w", err)
	}

	return s.current.aead.Seal(out, nonce, []byte(password), additionalData(tenant, purpose)), nil
}

// Open decrypts a sealed value for tenant and purpose.
func (s *Sealer) Open(tenant uuid.UUID, purpose Purpose, sealed []byte) (string, error) {
	k, err := s.keyFor(sealed)
	if err != nil {
		return "", err
	}
	nonce := sealed[1+keyIDBytes : headerBytes]
	plain, err := k.aead.Open(nil, nonce, sealed[headerBytes:], additionalData(tenant, purpose))
	if err != nil {
		return "", ErrCannotOpen
	}

	return string(plain), nil
}

// NeedsRewrite reports whether sealed was sealed under the previous key, so
// the caller should seal it again under the current one.
func (s *Sealer) NeedsRewrite(sealed []byte) bool {
	k, err := s.keyFor(sealed)

	return err == nil && k != &s.current
}

func (s *Sealer) keyFor(sealed []byte) (*keyring, error) {
	if len(sealed) < headerBytes || sealed[0] != formatVersion {
		return nil, ErrSealedFormat
	}
	id := sealed[1 : 1+keyIDBytes]
	switch {
	case subtle.ConstantTimeCompare(id, s.current.id[:]) == 1:
		return &s.current, nil
	case s.previous != nil && subtle.ConstantTimeCompare(id, s.previous.id[:]) == 1:
		return s.previous, nil
	}

	return nil, ErrUnknownKey
}

// additionalData binds a sealed value to its tenant and column.
func additionalData(tenant uuid.UUID, purpose Purpose) []byte {
	ad := make([]byte, 0, len(tenant)+len(purpose)+1)
	ad = append(ad, tenant[:]...)
	ad = append(ad, 0)

	return append(ad, purpose...)
}
