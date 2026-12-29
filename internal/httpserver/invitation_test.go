// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fxamacker/cbor/v2"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
)

func TestInvitationsNeedTheProvider(t *testing.T) {
	t.Parallel()
	for _, method := range []string{"password", "passkey"} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			const email = "guest@example.com"
			owner := f.person(ada).shop()
			guest := owner.join(email, "member")
			id := guest.userID()
			want, problem := http.StatusForbidden, "forbidden"
			var login func() *httptest.ResponseRecorder
			if method == "password" {
				const password = "a long test password"
				call[struct{}](guest, http.MethodPost, "/v1/accounts/current/password", object{"new_password": password}, http.StatusNoContent)
				login = func() *httptest.ResponseRecorder {
					return (person{f, nil}).do(http.MethodPost, "/v1/sessions", object{"email": email, "password": password})
				}
			} else {
				want, problem = http.StatusUnauthorized, "unauthorized"
				login = registerPasskey(t, guest)
			}
			other := f.person(bob).shop()
			call[gen.Invitation](other.person, http.MethodPost, other.base+"/invitations", object{"email": email, "role": "member"}, http.StatusCreated)
			w := login()
			if w.Code != http.StatusOK {
				t.Fatalf("sign-in = %d %s", w.Code, w.Body)
			}
			current := person{f, jar(nil).keep(w)}
			if list := call[gen.BusinessList](current, http.MethodGet, "/v1/businesses", nil, http.StatusOK); len(list.Items) != 1 {
				t.Errorf("member sees %d businesses", len(list.Items))
			}
			call[struct{}](owner.person, http.MethodDelete, owner.base+"/members/"+id, nil, http.StatusNoContent)
			if w := login(); w.Code != want || problemCode(w) != problem || jar(nil).keep(w).signedIn() {
				t.Errorf("without a business = %d", w.Code)
			}
			if list := call[gen.BusinessList](f.person(email), http.MethodGet, "/v1/businesses", nil, http.StatusOK); len(list.Items) != 1 {
				t.Error("the provider did not claim the invitation")
			}
		})
	}
}

// registerPasskey acts as a browser with a discoverable credential for this account.
func registerPasskey(t *testing.T, p person) func() *httptest.ResponseRecorder {
	t.Helper()
	var handle string
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	encode := base64.RawURLEncoding.EncodeToString
	exchange := func(path string, register bool) *httptest.ResponseRecorder {
		t.Helper()
		browser := person{p.f, nil}
		var body any
		kind := "webauthn.get"
		flags := byte(5)
		if register {
			browser = p
			body = object{}
			kind = "webauthn.create"
			flags |= 64
		}
		begin := browser.do(http.MethodPost, path+"/begin", body)
		var options struct {
			PublicKey struct {
				Challenge string
				User      struct{ ID string }
			}
		}
		if begin.Code != http.StatusOK || json.Unmarshal(begin.Body.Bytes(), &options) != nil {
			t.Fatalf("begin = %d %s", begin.Code, begin.Body)
		}
		browser.cookies = browser.cookies.keep(begin)
		client, err := json.Marshal(object{"type": kind, "challenge": options.PublicKey.Challenge, "origin": appURL})
		if err != nil {
			t.Fatal(err)
		}
		rp := sha256.Sum256([]byte("app.example.com"))
		data := binary.BigEndian.AppendUint32(append(rp[:], flags), 0)
		response := object{"clientDataJSON": encode(client)}
		if register {
			handle = options.PublicKey.User.ID
			pub, err := cbor.Marshal(map[int]any{1: 1, 3: -8, -1: 6, -2: []byte(key.Public().(ed25519.PublicKey))})
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, make([]byte, 16)...)
			data = append(data, 0, 3, 1, 2, 3)
			att, err := cbor.Marshal(object{"fmt": "none", "attStmt": object{}, "authData": append(data, pub...)})
			if err != nil {
				t.Fatal(err)
			}
			response["attestationObject"] = encode(att)
			response["transports"] = []string{"internal"}
		} else {
			hash := sha256.Sum256(client)
			response["signature"] = encode(ed25519.Sign(key, append(data, hash[:]...)))
			response["authenticatorData"] = encode(data)
			response["userHandle"] = handle
		}
		return browser.do(http.MethodPost, path+"/finish", object{"type": "public-key", "id": "AQID", "rawId": "AQID", "response": response, "clientExtensionResults": object{}})
	}
	if w := exchange("/v1/accounts/current/passkeys/registration", true); w.Code != http.StatusCreated {
		t.Fatalf("registration = %d %s", w.Code, w.Body)
	}
	return func() *httptest.ResponseRecorder { return exchange("/v1/sessions/passkeys", false) }
}
