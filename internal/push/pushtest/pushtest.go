// SPDX-License-Identifier: Elastic-2.0

// Package pushtest is a fake push service for tests. It stands for the push service of a browser
// vendor and for the browser: it takes a message over TLS and decrypts it (RFC 8291).
package pushtest

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Keys returns a VAPID key pair in base64url.
func Keys(t *testing.T) (public, private string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return encode(key.PublicKey().Bytes()), encode(key.Bytes())
}

func encode(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// Message is what a device received, decrypted.
type Message struct {
	Path string
	Kind string
	// Locale is the language the message asks for.
	Locale string
	// BusinessID is the business the message is about.
	BusinessID string
	// Payload is the whole decrypted text.
	Payload string
	// Sender is the subject of the VAPID token.
	Sender string
}

// Server is the fake push service. It is safe for concurrent use.
type Server struct {
	*httptest.Server

	key  *ecdh.PrivateKey
	auth []byte

	mu       sync.Mutex
	status   map[string]int
	received []Message
	requests int
}

// New starts a push service that ends with the test. It accepts every message until Answer says
// otherwise.
func New(t *testing.T) *Server {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{key: key, auth: make([]byte, 16), status: map[string]int{}}
	_, _ = rand.Read(s.auth)
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.requests++
		if status := s.status[r.URL.Path]; status != 0 {
			w.WriteHeader(status)
			return
		}
		message, err := s.decrypt(body)
		if err != nil {
			t.Errorf("decrypt the message: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		message.Path, message.Sender = r.URL.Path, sender(r.Header.Get("Authorization"))
		s.received = append(s.received, message)
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(s.Close)
	return s
}

// P256dh and Auth are the keys of the browser, as a subscription names them.
func (s *Server) P256dh() string { return encode(s.key.PublicKey().Bytes()) }

// Auth is the authentication secret of the browser.
func (s *Server) Auth() string { return encode(s.auth) }

// Answer makes the service answer this status for the device at path. Zero accepts again.
func (s *Server) Answer(path string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status[path] = status
}

// Received are the accepted messages.
func (s *Server) Received() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.received)
}

// Kinds are the kinds of the accepted messages, sorted.
func (s *Server) Kinds() []string {
	var out []string
	for _, m := range s.Received() {
		out = append(out, m.Kind)
	}
	slices.Sort(out)
	return out
}

// Requests counts every request, also a refused one.
func (s *Server) Requests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests
}

// sender reads the claim sub of the token in `vapid t=<token>, k=<key>`. It checks no signature.
func sender(header string) string {
	token, _, _ := strings.Cut(strings.TrimPrefix(header, "vapid t="), ",")
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Sub string `json:"sub"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil {
		return ""
	}
	return claims.Sub
}

// decrypt reads one aes128gcm record of web push.
func (s *Server) decrypt(body []byte) (Message, error) {
	// salt (16), record size (4), length of the key (1), key of the sender, ciphertext.
	if len(body) < 21 || len(body) < 21+int(body[20]) || binary.BigEndian.Uint32(body[16:20]) == 0 {
		return Message{}, errors.New("the record is too short")
	}
	salt, sender, sealed := body[:16], body[21:21+int(body[20])], body[21+int(body[20]):]
	public, err := ecdh.P256().NewPublicKey(sender)
	if err != nil {
		return Message{}, err
	}
	shared, err := s.key.ECDH(public)
	if err != nil {
		return Message{}, err
	}
	info := "WebPush: info\x00" + string(s.key.PublicKey().Bytes()) + string(sender)
	ikm, err := hkdf.Key(sha256.New, shared, s.auth, info, 32)
	if err != nil {
		return Message{}, err
	}
	key, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return Message{}, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return Message{}, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return Message{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return Message{}, err
	}
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return Message{}, err
	}
	// The text ends with the delimiter 2 and zeros.
	end := len(plain)
	for end > 0 && plain[end-1] == 0 {
		end--
	}
	if end == 0 || plain[end-1] != 2 {
		return Message{}, errors.New("no delimiter")
	}
	plain = plain[:end-1]
	var payload map[string]string
	if err := json.Unmarshal(plain, &payload); err != nil {
		return Message{}, err
	}
	return Message{Kind: payload["kind"], Locale: payload["locale"], BusinessID: payload["business_id"], Payload: string(plain)}, nil
}
