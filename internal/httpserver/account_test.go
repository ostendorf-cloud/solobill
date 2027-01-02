// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // The algorithm of the authenticator apps.
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	accounts "github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/auth"
)

const (
	signInPath = "/v1/sessions/oidc/start"
	deletePath = "/v1/accounts/current/deletion"
)

// rows runs a query as the owner of the schema and returns its first column.
func (f *fixture) rows(sql string, args ...any) []string {
	f.t.Helper()
	conn, err := pgx.Connect(f.t.Context(), f.database)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = conn.Close(f.t.Context()) }()
	// A connection without a business sees none of them, the owner sees all.
	r, err := conn.Query(f.t.Context(), sql, args...)
	if err != nil {
		f.t.Fatal(err)
	}
	out, err := pgx.CollectRows(r, pgx.RowTo[string])
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (p person) userID() string {
	p.f.t.Helper()
	return call[gen.Me](p, http.MethodGet, "/v1/me", nil, http.StatusOK).Id.String()
}

// problemCode reads the code of a refusal.
func problemCode(w *httptest.ResponseRecorder) string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &p)
	return p.Code
}

func TestTheOfferedMethods(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	var offered struct {
		Password   bool   `json:"password"`
		Passkey    bool   `json:"passkey"`
		Signup     bool   `json:"signup"`
		SignupMode string `json:"signup_mode"`
		Reset      bool   `json:"password_reset"`
		Email      bool   `json:"email_sign_in"`
		Providers  []struct {
			ID   string `json:"id"`
			Name string `json:"display_name"`
			Kind string `json:"kind"`
		} `json:"providers"`
	}
	w := f.do(request{method: http.MethodGet, path: "/v1/sign-in-methods"})
	if err := json.Unmarshal(w.Body.Bytes(), &offered); err != nil || w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("methods = %d %s, %v", w.Code, w.Body, err)
	}
	if !offered.Password || !offered.Passkey || offered.Signup || offered.SignupMode != "invitation_only" || offered.Reset || offered.Email ||
		len(offered.Providers) != 1 || offered.Providers[0].ID != auth.ProviderID || offered.Providers[0].Name != "Stub" || offered.Providers[0].Kind != "keycloak" {
		t.Errorf("methods = %+v", offered)
	}
	// Nobody makes an account with a password, and what is switched off does not exist.
	signup := object{"email": ada, "password": "a long enough password"}
	owner := f.person(ada)
	for _, r := range []request{
		{method: http.MethodPost, path: "/v1/accounts", body: signup},
		{method: http.MethodPost, path: "/v1/password-resets", body: object{"email": ada}},
		{method: http.MethodPost, path: "/v1/email-sign-ins", body: object{"email": ada}},
		{method: http.MethodPost, path: "/v1/invitations", body: object{}},
		{method: http.MethodGet, path: "/v1/auth/login"},
	} {
		r.origin, r.cookies = appURL, owner.cookies
		if w := f.do(r); w.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d %s", r.method, r.path, w.Code, w.Body)
		}
	}
	if got := f.rows("SELECT count(*)::text FROM accounts_go.accounts"); got[0] != "1" {
		t.Errorf("%s accounts", got[0])
	}
}

func TestTheCookies(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	first := f.person(ada)
	for _, c := range first.cookies {
		if !strings.HasPrefix(c.Name, "__Host-") || !c.Secure || c.Path != "/" || c.Domain != "" || c.HttpOnly == (c.Name == csrfName) {
			t.Errorf("cookie %+v", c)
		}
	}
	// A sign-in starts a session of its own, and an old one stays until it ends.
	second := f.person(ada)
	if first.userID() != second.userID() || first.cookies[0].Value == second.cookies[0].Value {
		t.Error("the second sign-in reused the session or made another person")
	}
	// The cookies of the sign-in before accounts-go open nothing and go away.
	old := jar{{Name: "__Host-session", Value: "old"}, {Name: "__Host-login_abc", Value: "old"}} //nolint:gosec // Cookies of a request have no attributes.
	w := f.do(request{method: http.MethodGet, path: "/v1/sign-in-methods", cookies: old})
	if left := old.keep(w); len(left) != 0 {
		t.Errorf("old cookies stay: %v", left)
	}
	if w := f.do(request{method: http.MethodGet, path: "/v1/me", cookies: old}); w.Code != http.StatusUnauthorized {
		t.Errorf("an old session = %d", w.Code)
	}
	// Two cookies of the name are not one session.
	if w := f.do(request{method: http.MethodGet, path: "/v1/me", cookies: append(slices.Clone(first.cookies), first.cookies...)}); w.Code != http.StatusUnauthorized {
		t.Errorf("a doubled session = %d", w.Code)
	}
	f.clock.Advance(801 * 24 * time.Hour)
	refused(first, http.MethodGet, "/v1/me", nil, http.StatusUnauthorized, gen.Unauthenticated)
}

func TestAProviderResultCountsOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	back, attempt, cookies := f.leave(nil, signInPath, claimsOf(ada, nil))
	results := request{method: http.MethodPost, path: "/v1/oidc/results", origin: appURL, body: object{"attempt_id": attempt}, cookies: cookies}
	callback := request{method: http.MethodGet, path: back, cookies: cookies}

	if w := f.do(request{method: http.MethodGet, path: back}); w.Code < 400 {
		t.Errorf("another browser got %d", w.Code)
	}
	if w := f.do(callback); w.Code != http.StatusSeeOther || w.Header().Get("Location") != auth.ReturnPath || strings.Contains(w.Header().Get("Location"), "code") {
		t.Fatalf("callback = %d to %q", w.Code, w.Header().Get("Location"))
	}
	if w := f.do(callback); w.Code < 400 {
		t.Errorf("the callback again = %d", w.Code)
	}
	foreign := results
	foreign.origin = "https://evil.example.com"
	if w := f.do(foreign); w.Code != http.StatusForbidden {
		t.Errorf("another origin = %d", w.Code)
	}
	if w := f.do(results); w.Code != http.StatusOK {
		t.Fatalf("result = %d %s", w.Code, w.Body)
	}
	if w := f.do(results); w.Code != http.StatusGone {
		t.Errorf("the result again = %d %s", w.Code, w.Body)
	}
	if strings.Contains(f.logs.String(), "code=") || strings.Contains(f.logs.String(), attempt) {
		t.Error("the log holds a part of the sign-in")
	}
}

func TestAChangedAddress(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.person(ada).shop()
	id := owner.userID()
	// The same identity comes with a new address. The account keeps its id and its business.
	cookies, w := f.signIn("ada.new@example.com", map[string]any{"sub": "sub-" + ada})
	if cookies == nil {
		t.Fatalf("sign-in with the new address = %d %s", w.Code, w.Body)
	}
	me := call[gen.Me](person{f, cookies}, http.MethodGet, "/v1/me", nil, http.StatusOK)
	if me.Id.String() != id || me.Email != "ada.new@example.com" || me.CanCreateBusinesses {
		t.Errorf("me = %+v", me)
	}
	want := []string{"ada.new@example.com"}
	for _, table := range []string{"users", "accounts_go.accounts"} {
		if diff := cmp.Diff(want, f.rows("SELECT email FROM "+table+" WHERE id = $1", id)); diff != "" {
			t.Errorf("%s:\n%s", table, diff)
		}
	}
	// The old address is free. Whoever has it now is somebody else.
	if other := f.person2(ada, "somebody else"); other.userID() == id {
		t.Error("an address moved an identity")
	}
	// An address that another account has is refused, and nobody is merged.
	if cookies, w := f.signIn(ada, map[string]any{"sub": "sub-" + ada}); cookies != nil || w.Code != http.StatusConflict {
		t.Errorf("a taken address = %d %s", w.Code, w.Body)
	}

	// An account off the list does not come in through the address it had.
	f.person(bob)
	if cookies, w := f.signIn("bob.new@example.com", map[string]any{"sub": "sub-" + bob}); cookies != nil || w.Code != http.StatusForbidden {
		t.Errorf("a new address off the list = %d %s", w.Code, w.Body)
	}
}

// person2 is a person with an identity that does not follow from the address.
func (f *fixture) person2(email, subject string) person {
	f.t.Helper()
	cookies, w := f.signIn(email, map[string]any{"sub": subject})
	if cookies == nil {
		f.t.Fatalf("%s did not sign in: %d %s", email, w.Code, w.Body)
	}
	return person{f, cookies}
}

func TestARevokedInvitationDuringTheSignIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.person(ada).shop()
	const guest = "guest@example.com"
	i := call[gen.Invitation](owner.person, http.MethodPost, owner.base+"/invitations", object{"email": guest, "role": "member"}, http.StatusCreated)
	back, attempt, cookies := f.leave(nil, signInPath, claimsOf(guest, nil))
	if w := f.do(request{method: http.MethodGet, path: back, cookies: cookies}); w.Code != http.StatusSeeOther {
		t.Fatalf("callback = %d", w.Code)
	}
	if w := owner.do(http.MethodPost, owner.base+"/invitations/"+i.Id.String()+"/revoke", nil); w.Code >= 300 {
		t.Fatalf("revoke = %d %s", w.Code, w.Body)
	}
	w := f.do(request{method: http.MethodPost, path: "/v1/oidc/results", origin: appURL, body: object{"attempt_id": attempt}, cookies: cookies})
	if w.Code != http.StatusForbidden || cookies.keep(w).signedIn() {
		t.Errorf("sign-in after the invitation was revoked = %d %s", w.Code, w.Body)
	}
	if members := call[gen.MemberList](owner.person, http.MethodGet, owner.base+"/members", nil, http.StatusOK); len(members.Items) != 1 {
		t.Errorf("members = %+v", members.Items)
	}
}

func TestTwoSignInsClaimAnInvitationOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.person(ada).shop()
	const guest = "guest@example.com"
	call[gen.Invitation](owner.person, http.MethodPost, owner.base+"/invitations", object{"email": guest, "role": "member"}, http.StatusCreated)
	type trip struct {
		attempt string
		cookies jar
	}
	var trips []trip
	for range 3 {
		back, attempt, cookies := f.leave(nil, signInPath, claimsOf(guest, nil))
		if w := f.do(request{method: http.MethodGet, path: back, cookies: cookies}); w.Code != http.StatusSeeOther {
			t.Fatalf("callback = %d", w.Code)
		}
		trips = append(trips, trip{attempt, cookies})
	}
	var done sync.WaitGroup
	for _, trip := range trips {
		done.Go(func() {
			w := f.do(request{method: http.MethodPost, path: "/v1/oidc/results", origin: appURL, body: object{"attempt_id": trip.attempt}, cookies: trip.cookies})
			// Two first sign-ins of one person at once may refuse one of them.
			if w.Code != http.StatusOK && w.Code != http.StatusConflict {
				t.Errorf("sign-in = %d %s", w.Code, w.Body)
			}
		})
	}
	done.Wait()
	if got := f.rows("SELECT role FROM memberships WHERE business_id = $1 AND role = 'member'", owner.id); len(got) != 1 {
		t.Errorf("%d memberships", len(got))
	}
	if got := f.rows("SELECT id::text FROM audit_events WHERE action = 'invitation.claimed'"); len(got) != 1 {
		t.Errorf("%d claims in the record", len(got))
	}
}

// An invitation can turn into a membership while another sign-in of the same person looks for both.
func TestAnInvitationClaimedDuringTheCheck(t *testing.T) {
	t.Parallel()
	const guest = "guest@example.com"
	for _, test := range []struct {
		name string
		// known says that the person had an account before.
		known bool
		// reads is how many of the two reads run before the invitation is claimed.
		reads int
		want  int
	}{
		{"between the reads of a known person", true, 1, http.StatusOK},
		{"before the reads of a known person", true, 0, http.StatusOK},
		{"between the reads of a new person", false, 1, http.StatusOK},
		// The other sign-in took the address, so this one can only try again.
		{"before the reads of a new person", false, 0, http.StatusConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			owner := f.person(ada).shop()
			if test.known {
				id := owner.join(guest, "member").userID()
				if w := owner.do(http.MethodDelete, owner.base+"/members/"+id, nil); w.Code >= 300 {
					t.Fatalf("removal = %d %s", w.Code, w.Body)
				}
			}
			call[gen.Invitation](owner.person, http.MethodPost, owner.base+"/invitations", object{"email": guest, "role": "member"}, http.StatusCreated)
			results := func() func() *httptest.ResponseRecorder {
				back, attempt, cookies := f.leave(nil, signInPath, claimsOf(guest, nil))
				if w := f.do(request{method: http.MethodGet, path: back, cookies: cookies}); w.Code != http.StatusSeeOther {
					t.Fatalf("callback = %d", w.Code)
				}
				return func() *httptest.ResponseRecorder {
					return f.do(request{method: http.MethodPost, path: "/v1/oidc/results", origin: appURL, body: object{"attempt_id": attempt}, cookies: cookies})
				}
			}
			late, early := results(), results()
			reads, claimed := 0, false
			f.queries.set(func(ctx context.Context, sql string) context.Context {
				if strings.Contains(sql, "name: EnsureUser ") {
					f.queries.set(nil) // The check is over.
				}
				if !strings.Contains(sql, "name: OpenInvitations ") && !strings.Contains(sql, "name: CountUserBusinesses ") {
					return ctx
				}
				if reads++; reads > test.reads {
					f.queries.set(nil)
					claimed = true
					if w := early(); w.Code != http.StatusOK {
						t.Errorf("the other sign-in = %d %s", w.Code, w.Body)
					}
				}
				return ctx
			})
			w := late()
			f.queries.set(nil)
			// With the invitation read first, one read is enough and nothing is left to disturb.
			if !claimed && test.reads == 0 {
				t.Fatal("the check did not ask")
			}
			if w.Code != test.want {
				t.Errorf("sign-in = %d %s, want %d", w.Code, w.Body, test.want)
			}
			if got := f.rows("SELECT m.role FROM memberships m JOIN users u ON u.id = m.user_id WHERE u.email = $1 AND m.removed_at IS NULL", guest); len(got) != 1 {
				t.Errorf("%d memberships", len(got))
			}
		})
	}
}

// A check that fails says nothing about the person, so the session stays.
func TestAFailedCheckKeepsTheSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.person(ada).shop()
	guest := owner.join("guest@example.com", "member")
	const current = "/v1/sessions/current"
	const query = "name: CountUserBusinesses "
	failed := false
	f.queries.set(func(ctx context.Context, sql string) context.Context {
		if !strings.Contains(sql, query) {
			return ctx
		}
		failed = true
		ctx, cancel := context.WithCancel(ctx)
		cancel()
		return ctx
	})
	w := guest.do(http.MethodGet, current, nil)
	f.queries.set(nil)
	if !failed || w.Code != http.StatusInternalServerError || problemCode(w) != "internal" {
		t.Errorf("%s: failed %t, %d %s", query, failed, w.Code, w.Body)
	}
	if w := guest.do(http.MethodGet, current, nil); w.Code != http.StatusOK {
		t.Fatalf("after the error = %d %s", w.Code, w.Body)
	}
	// A check that says no still ends the session.
	if w := owner.do(http.MethodDelete, owner.base+"/members/"+guest.userID(), nil); w.Code >= 300 {
		t.Fatalf("removal = %d %s", w.Code, w.Body)
	}
	if w := guest.do(http.MethodGet, current, nil); w.Code != http.StatusUnauthorized {
		t.Errorf("after the removal = %d %s", w.Code, w.Body)
	}
}

// code is the one of an authenticator app for the address it was set up with.
func code(t *testing.T, address string, now time.Time) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.TrimRight(u.Query().Get("secret"), "="))
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, key)
	_ = binary.Write(mac, binary.BigEndian, now.Unix()/30)
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[at:at+4])&0x7fffffff%1_000_000)
}

func TestTheSecondFactor(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.person(ada).shop()
	guest := owner.join("guest@example.com", "read_only")
	guestID := guest.userID()
	const password = "a long test password"
	call[struct{}](guest, http.MethodPost, "/v1/accounts/current/password", object{"new_password": password}, http.StatusNoContent)
	guest = f.person("guest@example.com")
	setup := call[map[string]string](guest, http.MethodPost, "/v1/accounts/current/totp-enrollments", object{}, http.StatusCreated)
	uri := ""
	for _, v := range setup {
		if strings.HasPrefix(v, "otpauth://") {
			uri = v
		}
	}
	if !strings.Contains(uri, "Solobill") {
		t.Fatalf("setup without an address of Solobill")
	}
	codes := call[map[string][]string](guest, http.MethodPost, "/v1/accounts/current/totp-enrollments/confirm",
		object{"totp_code": code(t, uri, f.clock.Now())}, http.StatusOK)
	var recovery string
	for _, list := range codes {
		recovery = list[0]
	}
	if stored := f.rows("SELECT e::text || c::text FROM accounts_go.totp_enrollments e, accounts_go.totp_recovery_codes c"); len(stored) == 0 || strings.Contains(strings.Join(stored, " "), recovery) {
		t.Errorf("%d stored secrets", len(stored))
	}

	// A second business invites the person. The provider alone does not claim it.
	other := f.person(bob).shop()
	call[gen.Invitation](other.person, http.MethodPost, other.base+"/invitations",
		object{"email": "guest@example.com", "role": "member"}, http.StatusCreated)
	// A password challenge remains separate even if the provider just confirmed the address.
	passwordLogin := call[map[string]any](person{f, nil}, http.MethodPost, "/v1/sessions", object{"email": "guest@example.com", "password": password}, http.StatusAccepted)
	call[struct{}](owner.person, http.MethodDelete, owner.base+"/members/"+guestID, nil, http.StatusNoContent)
	w, cookies := f.trip(nil, signInPath, claimsOf("guest@example.com", nil))
	var challenge struct {
		Kind      string `json:"kind"`
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &challenge); err != nil || w.Code != http.StatusAccepted || challenge.Kind != "login" || cookies.signedIn() {
		t.Fatalf("sign-in = %d %v", w.Code, err)
	}
	attempt := (person{f, nil}).do(http.MethodPost, "/v1/sessions/complete", object{"challenge": passwordLogin["challenge"], "recovery_code": recovery})
	if attempt.Code != http.StatusForbidden || problemCode(attempt) != "forbidden" {
		t.Fatalf("password challenge = %d", attempt.Code)
	}
	joined := func() int { return len(f.rows("SELECT role FROM memberships WHERE business_id = $1", other.id)) }
	if joined() != 1 {
		t.Error("the first factor alone claimed an invitation")
	}
	complete := func(proof object) *httptest.ResponseRecorder {
		proof["challenge"] = challenge.Challenge
		return f.do(request{method: http.MethodPost, path: "/v1/sessions/complete", origin: appURL, body: proof, cookies: cookies})
	}
	if w := complete(object{"totp_code": "000000"}); w.Code == http.StatusOK || cookies.keep(w).signedIn() {
		t.Errorf("a wrong code = %d", w.Code)
	}
	w = complete(object{"recovery_code": recovery})
	if w.Code != http.StatusOK {
		t.Fatalf("a recovery code = %d %s", w.Code, w.Body)
	}
	if joined() != 2 {
		t.Error("the whole proof did not claim the invitation")
	}
	if list := call[gen.BusinessList](person{f, cookies.keep(w)}, http.MethodGet, "/v1/businesses", nil, http.StatusOK); len(list.Items) != 1 {
		t.Errorf("businesses = %+v", list.Items)
	}
}

func TestLinkingAnIdentity(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.person(ada)
	const linkPath = "/v1/accounts/current/oidc/start"
	for name, claims := range map[string]map[string]any{
		"an unverified address": {"sub": "second", "email_verified": false},
		"no address":            {"sub": "second", "email": " "},
	} {
		if w, _ := f.trip(owner.cookies, linkPath, claimsOf(ada, claims)); w.Code < 400 {
			t.Errorf("%s was linked: %d", name, w.Code)
		}
	}
	if w, _ := f.trip(owner.cookies, linkPath, claimsOf("private@example.com", map[string]any{"sub": "second"})); w.Code != http.StatusNoContent {
		t.Fatalf("link = %d %s", w.Code, w.Body)
	}
	// The identity decides who it is, and the identity of another account stays there.
	if again := f.person2(ada, "second"); again.userID() != owner.userID() {
		t.Error("the linked identity is another person")
	}
	other := f.person(bob)
	if w, _ := f.trip(other.cookies, linkPath, claimsOf(bob, map[string]any{"sub": "second"})); w.Code < 400 {
		t.Errorf("an identity of another account = %d %s", w.Code, w.Body)
	}
}

func TestTheDownloadOfTheAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.person(ada).shop()
	other := owner.join("guest@example.com", "member")
	export := func(p person) (map[string]string, map[string]any) {
		t.Helper()
		w := p.do(http.MethodGet, "/v1/accounts/current/export", nil)
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
			t.Fatalf("export = %d %v", w.Code, w.Header())
		}
		files := unzip(t, w.Body.Bytes())
		var account map[string]any
		if err := json.Unmarshal([]byte(files["account.json"]), &account); err != nil {
			t.Fatal(err)
		}
		return files, account
	}
	files, account := export(owner.person)
	if diff := cmp.Diff(map[string]any{"id": owner.userID(), "email": ada, "display_name": nil}, account); diff != "" || len(files) != 1 {
		t.Errorf("%d files, an empty profile (-want +got):\n%s", len(files), diff)
	}

	const nick = "Invisible Nickname"
	call[object](owner.person, http.MethodPut, "/v1/accounts/current/profile", object{"display_name": nick}, http.StatusOK)
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 1200, 1200))); err != nil {
		t.Fatal(err)
	}
	put := httptest.NewRequestWithContext(t.Context(), http.MethodPut, appURL+"/v1/accounts/current/profile/picture", &picture)
	put.Header.Set("Origin", appURL)
	put.Header.Set("Content-Type", "image/png")
	owner.sign(put)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, put)
	var profile struct {
		ID      string `json:"account_id"`
		Version string `json:"picture_version"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &profile); err != nil || w.Code != http.StatusOK || profile.Version == "" {
		t.Fatalf("picture = %d %s", w.Code, w.Body)
	}
	address := "/v1/accounts/" + profile.ID + "/pictures/" + profile.Version
	shown := owner.do(http.MethodGet, address, nil)
	files, account = export(owner.person)
	if account["display_name"] != nick || files["picture.jpg"] != shown.Body.String() || http.DetectContentType([]byte(files["picture.jpg"])) != "image/jpeg" {
		t.Errorf("export: %v and a picture of %d bytes", account, len(files["picture.jpg"]))
	}

	// Nobody else sees them: not in the app, not in their download, not in the one of the business.
	if w := other.do(http.MethodGet, address, nil); w.Code < 400 {
		t.Errorf("another member sees the picture: %d", w.Code)
	}
	if files, account := export(other); len(files) != 1 || account["email"] != "guest@example.com" {
		t.Errorf("the download of another member: %v", account)
	}
	members := owner.do(http.MethodGet, owner.base+"/members", nil).Body.String()
	books := unzip(t, owner.do(http.MethodGet, owner.base+"/export", nil).Body.Bytes())
	books["members"] = members
	secret := owner.cookies[0].Value
	for name, content := range books {
		if strings.Contains(content, nick) || strings.Contains(content, files["picture.jpg"]) || strings.Contains(content, secret) {
			t.Errorf("%s shows the profile or the session", name)
		}
	}

	call[object](owner.person, http.MethodPut, "/v1/accounts/current/profile", object{"display_name": nil}, http.StatusOK)
	if w := owner.do(http.MethodDelete, "/v1/accounts/current/profile/picture", nil); w.Code >= 300 {
		t.Fatalf("remove the picture = %d", w.Code)
	}
	if files, account = export(owner.person); len(files) != 1 || account["display_name"] != nil {
		t.Errorf("a cleared profile: %d files, %v", len(files), account)
	}
}

// proveDeletion makes a trip to the provider and returns the challenge that allows the deletion.
func (p person) proveDeletion(email string) string {
	p.f.t.Helper()
	w, _ := p.f.trip(p.cookies, deletePath+"/oidc/start", claimsOf(email, nil))
	var c struct {
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil || w.Code != http.StatusAccepted || c.Challenge == "" {
		p.f.t.Fatalf("proof for the deletion = %d %s", w.Code, w.Body)
	}
	return c.Challenge
}

func TestDeletingAnAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.person(ada).shop()
	id := owner.userID()
	invoice := owner.issue(owner.draft(0))
	document := func() []byte {
		return f.do(request{method: http.MethodGet, path: owner.base + "/invoices/" + invoice.Id.String() + "/pdf", cookies: owner.cookies}).Body.Bytes()
	}
	pdf := document()
	const guest = "guest@example.com"
	member := owner.join(guest, "member")
	memberID := member.userID()
	amounts := owner.base + "/tax-years/2025/manual-amounts"
	call[gen.ManualAmount](owner.person, http.MethodPost, amounts, object{"key": "commute_costs", "amount_cents": 100, "note": "why"}, http.StatusCreated)
	if got := call[gen.ManualAmountList](member, http.MethodGet, amounts, nil, http.StatusOK).Items; len(got) != 1 || got[0].CreatedBy != ada {
		t.Errorf("before the deletion = %+v", got)
	}

	proof := object{"challenge": owner.proveDeletion(ada)}
	if w := owner.do(http.MethodPost, deletePath, object{}); w.Code == http.StatusAccepted {
		t.Fatal("deleted without a proof")
	}
	w := owner.do(http.MethodPost, deletePath, proof)
	if w.Code != http.StatusConflict || problemCode(w) != "deletion_refused" {
		t.Fatalf("the only owner = %d %s", w.Code, w.Body)
	}
	// Nothing is lost: the session works and so does the same proof after the transfer.
	call[gen.Member](owner.person, http.MethodPut, owner.base+"/members/"+memberID, object{"role": "owner"}, http.StatusOK)
	if w := owner.do(http.MethodPost, deletePath, proof); w.Code != http.StatusAccepted {
		t.Fatalf("after the transfer = %d %s", w.Code, w.Body)
	}
	refused(owner.person, http.MethodGet, "/v1/me", nil, http.StatusUnauthorized, gen.Unauthenticated)

	// Before any cleanup the deleted owner counts no more.
	refused(member, http.MethodPut, owner.base+"/members/"+memberID, object{"role": "member"}, http.StatusConflict, gen.LastOwner)
	w = member.do(http.MethodPost, deletePath, object{"challenge": member.proveDeletion(guest)})
	if w.Code != http.StatusConflict || problemCode(w) != "deletion_refused" {
		t.Errorf("the owner that is left = %d %s", w.Code, w.Body)
	}

	for range 2 { // The second run finds nothing to do.
		if err := f.auth.CleanUp(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.rows("SELECT concat(id, email, name) FROM users WHERE id = $1", id); len(got) != 1 || got[0] != id {
		t.Errorf("the person that stays = %q", got)
	}
	for _, sql := range []string{
		"SELECT id::text FROM accounts_go.accounts WHERE id = $1", "SELECT id::text FROM user_identities WHERE user_id = $1",
		"SELECT id::text FROM push_subscriptions WHERE user_id = $1", "SELECT id::text FROM web_sessions WHERE user_id = $1",
		"SELECT id::text FROM memberships WHERE user_id = $1 AND removed_at IS NULL",
	} {
		if got := f.rows(sql, id); len(got) != 0 {
			t.Errorf("%s: %v", sql, got)
		}
	}
	if got := call[gen.ManualAmountList](member, http.MethodGet, amounts, nil, http.StatusOK).Items; len(got) != 1 || got[0].CreatedBy != "" {
		t.Errorf("the name of the deleted person = %+v", got)
	}
	// The records keep who did what, and the document is the same.
	if got := f.rows("SELECT role FROM memberships WHERE user_id = $1", id); len(got) != 1 || got[0] != "owner" {
		t.Errorf("the role in the past = %v", got)
	}
	if got := f.rows("SELECT action FROM audit_events WHERE actor_id = $1 AND action = 'member.removed'", id); len(got) != 1 {
		t.Errorf("%d records of the end", len(got))
	}
	owner.cookies = member.cookies
	if again := document(); !bytes.Equal(pdf, again) || len(pdf) == 0 {
		t.Errorf("the PDF changed: %d and %d bytes", len(pdf), len(again))
	}
	// The same identity starts over as somebody else.
	if back := f.person(ada); back.userID() == id {
		t.Error("the deleted account came back")
	} else if list := call[gen.BusinessList](back, http.MethodGet, "/v1/businesses", nil, http.StatusOK); len(list.Items) != 0 {
		t.Errorf("a new account has %d businesses", len(list.Items))
	}
}

// waitingForLocks counts the connections to the database that wait for a lock.
const waitingForLocks = `SELECT count(DISTINCT l.pid)::text FROM pg_locks l JOIN pg_stat_activity a ON a.pid = l.pid
	WHERE a.datname = current_database() AND NOT l.granted`

func (f *fixture) waitForLocks(want string) {
	f.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; {
		got := f.rows(waitingForLocks)
		if got[0] == want {
			return
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("%s requests wait for a lock, want %s", got[0], want)
		}
	}
}

// The requests that wait for the locks of a deletion can hold every connection of the pool.
func TestADeletionNeedsNoFreeConnection(t *testing.T) {
	t.Parallel()
	const conns = 4
	f := newFixtureWithPool(t, conns)
	owner := f.person(ada).shop()
	other := owner.join("second@example.com", "owner")
	member := owner.join("third@example.com", "member").userID()
	proof := object{"challenge": owner.proveDeletion(ada)}

	admin, err := pgx.Connect(t.Context(), f.database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close(context.WithoutCancel(t.Context())) }()
	held, err := admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := held.Exec(t.Context(), "SELECT id FROM businesses WHERE id = $1 FOR UPDATE", owner.id); err != nil {
		t.Fatal(err)
	}
	// The deletion is the first in the row, and more writes than connections follow.
	deleted := make(chan int, 1)
	go func() { deleted <- owner.do(http.MethodPost, deletePath, proof).Code }()
	f.waitForLocks("1")
	const writes = conns + 2
	changed := make(chan int, writes)
	for range writes {
		go func() {
			changed <- other.do(http.MethodPut, owner.base+"/members/"+member, object{"role": "read_only"}).Code
		}()
	}
	f.waitForLocks(strconv.Itoa(conns))
	if err := held.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}

	timeout := time.After(20 * time.Second)
	for range writes + 1 {
		select {
		case code := <-deleted:
			if code != http.StatusAccepted {
				t.Errorf("deletion = %d", code)
			}
		case code := <-changed:
			if code != http.StatusOK {
				t.Errorf("role change = %d", code)
			}
		case <-timeout:
			t.Fatal("the deletion and the writes wait for each other")
		}
	}
}

// A sign-in that brings a new address and the deletion of the same account lock the same two rows.
func TestANewAddressDuringTheDeletion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	first := f.person(ada)
	proof := object{"challenge": first.proveDeletion(ada)}
	back, attempt, cookies := f.leave(nil, signInPath, claimsOf("ada.new@example.com", map[string]any{"sub": "sub-" + ada}))
	if w := f.do(request{method: http.MethodGet, path: back, cookies: cookies}); w.Code != http.StatusSeeOther {
		t.Fatalf("callback = %d", w.Code)
	}
	// The deletion has the account and the person when the sign-in starts.
	signedIn := make(chan int, 1)
	f.queries.set(func(ctx context.Context, sql string) context.Context {
		if !strings.Contains(sql, "name: LockSoleOwnerships ") {
			return ctx
		}
		f.queries.set(nil)
		go func() {
			signedIn <- f.do(request{method: http.MethodPost, path: "/v1/oidc/results", origin: appURL, body: object{"attempt_id": attempt}, cookies: cookies}).Code
		}()
		for deadline := time.Now().Add(20 * time.Second); f.rows(
			waitingForLocks)[0] != "1"; {
			if time.Now().After(deadline) {
				t.Error("the sign-in does not wait for the deletion")
				break
			}
		}
		return ctx
	})
	deleted := make(chan int, 1)
	go func() { deleted <- first.do(http.MethodPost, deletePath, proof).Code }()
	timeout := time.After(40 * time.Second)
	for range 2 {
		select {
		case code := <-deleted:
			if code != http.StatusAccepted {
				t.Errorf("deletion = %d", code)
			}
		case code := <-signedIn:
			if code == http.StatusOK {
				t.Error("signed in to a deleted account")
			}
		case <-timeout:
			t.Fatal("the deletion and the sign-in wait for each other")
		}
	}
}

// Whatever comes first, a business keeps an owner that is there.
func TestOwnersNeverAllLeaveAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const second = "second@example.com"
	for range 4 {
		first := f.person2(ada, "ada")
		s := first.shop()
		other := s.join(second, "owner")
		id, otherID := first.userID(), other.userID()
		proofs := []object{}
		for _, p := range []struct {
			person
			email, sub string
		}{{first, ada, "ada"}, {other, second, "sub-" + second}} {
			w, _ := f.trip(p.cookies, deletePath+"/oidc/start", claimsOf(p.email, map[string]any{"sub": p.sub}))
			var c object
			if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil || w.Code != http.StatusAccepted {
				t.Fatalf("proof = %d %s", w.Code, w.Body)
			}
			proofs = append(proofs, object{"challenge": c["challenge"]})
		}
		var done sync.WaitGroup
		done.Go(func() { first.do(http.MethodPost, deletePath, proofs[0]) })
		done.Go(func() { other.do(http.MethodPost, deletePath, proofs[1]) })
		done.Go(func() { first.do(http.MethodPut, s.base+"/members/"+otherID, object{"role": "member"}) })
		done.Go(func() { other.do(http.MethodDelete, s.base+"/members/"+id, nil) })
		done.Go(func() { first.do(http.MethodPost, "/v1/businesses", seller("kleinunternehmer")) })
		done.Wait()
		lost := f.rows(`SELECT b.id::text FROM businesses b WHERE NOT EXISTS (
			SELECT 1 FROM memberships m WHERE m.business_id = b.id AND m.role = 'owner' AND m.removed_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM accounts_go.account_deletions d WHERE d.account_id = m.user_id))`)
		if len(lost) != 0 {
			t.Fatalf("businesses without an owner: %v", lost)
		}
		if err := f.auth.CleanUp(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

// The contract copies the part of accounts-go that is switched on. Each of its routes has to be there.
func TestTheAccountRoutesOfTheContract(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.person(ada).shop()
	var tokens []string
	for _, scope := range []string{"quote-handover", "business-read", "business-draft", "business-full"} {
		_, secret := owner.token(scope)
		tokens = append(tokens, secret)
	}
	contract, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	path, method, routes := "", "", 0
	for line := range strings.Lines(string(contract)) {
		line = strings.TrimRight(line, "\n")
		switch name, isKey := strings.CutSuffix(strings.TrimSpace(line), ":"); {
		case strings.HasPrefix(line, "  /") && isKey:
			path, method = name, ""
		case strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "     ") && isKey:
			method = strings.ToUpper(name)
		case strings.TrimSpace(line) == "- accounts" || strings.TrimSpace(line) == "tags: [accounts]":
			routes++
			at := strings.NewReplacer("{provider}", auth.ProviderID, "{credentialId}", "AQID",
				"{id}", uuid.NewString(), "{account_id}", uuid.NewString(), "{picture_version}", uuid.NewString()).Replace(path)
			for _, secret := range tokens {
				if got := owner.bearer(secret, method, at, nil, false).Code; got != http.StatusUnauthorized {
					t.Errorf("%s %s with token = %d", method, path, got)
				}
			}
			w := f.do(request{method: method, path: at, origin: appURL, body: object{}, client: fmt.Sprintf("192.0.2.%d", routes)})
			if w.Code == http.StatusNotFound || w.Code == http.StatusMethodNotAllowed || w.Code >= 500 {
				t.Errorf("%s %s = %d %s", method, path, w.Code, w.Body)
			}
		}
	}
	if routes < 30 {
		t.Errorf("found %d routes", routes)
	}
}

type accountMailbox struct {
	messages   []accounts.Message
	full, fail bool
}

func (m *accountMailbox) Send(_ context.Context, msg accounts.Message) error {
	m.messages = append(m.messages, msg)
	if m.fail {
		return fmt.Errorf("delivery failed")
	}
	return nil
}

func (m *accountMailbox) submit(job func(context.Context)) bool {
	if m.full {
		return false
	}
	job(context.Background())
	return true
}

func (m *accountMailbox) token(t *testing.T, purpose accounts.MailPurpose) object {
	t.Helper()
	if len(m.messages) == 0 || m.messages[len(m.messages)-1].Purpose != purpose {
		t.Fatalf("missing message for %s", purpose)
	}
	return object{"token": m.messages[len(m.messages)-1].Token}
}

func (m *accountMailbox) fixture(t *testing.T) *fixture {
	t.Helper()
	return accountFixture(t, 0, &accounts.MailConfig{Mail: m, Submit: m.submit}, time.Time{})
}

func TestDeletionByMail(t *testing.T) {
	t.Parallel()
	m := &accountMailbox{}
	f := m.fixture(t)
	p := f.person(ada)
	other := f.person(bob)
	second := f.person(ada)
	me := call[gen.Me](p, http.MethodGet, "/v1/me", nil, http.StatusOK)
	if !me.DeletionNeedsConfirmedEmail || len(m.messages) != 0 {
		t.Fatal("the provider claim confirmed the mailbox or sign-in sent mail")
	}
	proof := object{"challenge": p.proveDeletion(ada)}
	refusal := call[object](p, http.MethodPost, deletePath, proof, http.StatusConflict)
	if refusal["reason"] != "email_unconfirmed" || len(m.messages) != 0 {
		t.Fatal("an unconfirmed address could request deletion")
	}
	if w := p.do(http.MethodPost, "/v1/accounts/current/email-confirmation", nil); w.Code != http.StatusAccepted {
		t.Fatalf("confirmation = %d", w.Code)
	}
	if w := other.do(http.MethodPost, "/v1/email-confirmations/confirm", m.token(t, accounts.Confirmation)); w.Code != http.StatusNoContent {
		t.Fatalf("verify = %d", w.Code)
	}
	requestLink := func() object {
		t.Helper()
		proof["challenge"] = p.proveDeletion(ada)
		if got := call[object](p, http.MethodPost, deletePath, proof, http.StatusAccepted); got["status"] != "confirmation_pending" {
			t.Fatal(got)
		}
		return m.token(t, accounts.DeletionConfirmation)
	}
	first := requestLink()
	if got := call[object](p, http.MethodGet, deletePath, nil, http.StatusOK); got["pending"] != true {
		t.Fatal(got)
	}
	for _, person := range []person{p, second} {
		person.userID()
	}
	const confirm = "/v1/account-deletions/confirm"
	const preview = "/v1/account-deletions/preview"
	call[object](other, http.MethodPost, preview, first, http.StatusOK)
	if w := p.do(http.MethodDelete, deletePath, nil); w.Code != http.StatusNoContent {
		t.Fatal(w.Code)
	}
	call[object](other, http.MethodPost, confirm, first, http.StatusBadRequest)
	link := requestLink()
	proof["challenge"] = p.proveDeletion(ada)
	proof["business_ids"] = []string{uuid.NewString()}
	if got := call[object](p, http.MethodPost, deletePath, proof, http.StatusConflict); got["reason"] != "businesses_changed" {
		t.Fatal(got)
	}
	call[object](other, http.MethodPost, preview, link, http.StatusOK)
	delete(proof, "business_ids")
	link = requestLink()
	p.shop()
	if got := call[object](other, http.MethodPost, confirm, link, http.StatusConflict); got["reason"] != "businesses_changed" {
		t.Fatal(got)
	}
	p.userID()
}

func TestConfirmDeletionOfAnotherSession(t *testing.T) {
	t.Parallel()
	m := &accountMailbox{}
	f := m.fixture(t)
	p := f.person(ada)
	other := f.person(bob)
	f.rows("UPDATE accounts_go.accounts SET email_verified_at=now() WHERE id=$1 RETURNING id::text", p.userID())
	proof := object{"challenge": p.proveDeletion(ada)}
	call[object](p, http.MethodPost, deletePath, proof, http.StatusAccepted)
	link := m.token(t, accounts.DeletionConfirmation)
	if got := call[object](other, http.MethodPost, "/v1/account-deletions/confirm", link, http.StatusAccepted); got["status"] != "accepted" {
		t.Fatal(got)
	}
	call[object](other, http.MethodPost, "/v1/account-deletions/confirm", link, http.StatusBadRequest)
	other.userID()
	refused(p, http.MethodGet, "/v1/me", nil, http.StatusUnauthorized, gen.Unauthenticated)
}

func TestDeleteSoleBusiness(t *testing.T) {
	t.Parallel()
	f := newClosingFixture(t)
	owner := f.person(ada).taxed()
	invoice := owner.issue(owner.draft(1900))
	owner.pay(invoice, invoice.Totals.GrossCents)
	owner.pdf(invoice)
	owner.spent("2025-03-02", "goods", 1900, 1190)
	owner.record(older("linear", "2024-07-01", 36, 360000, 2025, 300000))
	owner.closeYear(2025)
	owner.reopen(2025)
	owner.closeYear(2025)
	call[gen.Business](owner.person, http.MethodPut, owner.base+"/logo", upload{name: "l.png", content: picture(t, 3)}, http.StatusOK)
	files := map[string][]byte{}
	for _, id := range f.rows("SELECT id::text FROM files WHERE business_id=$1", owner.id) {
		content, err := os.ReadFile(owner.stored(id))
		if err != nil {
			t.Fatal(err)
		}
		files[id] = content
	}
	if len(files) < 2 {
		t.Fatal("expected a stored receipt and logo")
	}
	other := f.person(bob).shop()
	impact := call[gen.DeletionImpact](owner.person, http.MethodGet, "/v1/accounts/current/deletion-impact", nil, http.StatusOK)
	if len(impact.Businesses) != 1 || impact.Businesses[0].Id.String() != owner.id || impact.Businesses[0].Effect != gen.Delete {
		t.Fatal(impact)
	}
	proof := object{"challenge": owner.proveDeletion(ada)}
	for _, tc := range []struct {
		ids    any
		status int
		reason string
	}{
		{nil, 409, "businesses_unconfirmed"},
		{[]string{}, 409, "businesses_changed"},
		{[]string{other.id}, 409, "businesses_changed"},
		{[]string{owner.id, other.id}, 409, "businesses_changed"},
		{[]string{owner.id, owner.id}, 400, ""},
	} {
		if tc.ids != nil {
			proof["business_ids"] = tc.ids
		}
		got := call[object](owner.person, http.MethodPost, deletePath, proof, tc.status)
		if tc.reason != "" && got["reason"] != tc.reason {
			t.Fatal(got)
		}
	}
	proof["business_ids"] = []string{owner.id}
	call[object](owner.person, http.MethodPost, deletePath, proof, http.StatusAccepted)
	for range 2 {
		if err := f.auth.CleanUp(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.rows("SELECT id::text FROM businesses"); len(got) != 1 || got[0] != other.id {
		t.Fatal(got)
	}
	for id, before := range files {
		after, err := os.ReadFile(owner.stored(id))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("stored object %s changed: %v", id, err)
		}
	}
	other.userID()
}

func TestDeletionDeliveryFailures(t *testing.T) {
	t.Parallel()
	m := &accountMailbox{}
	f := m.fixture(t)
	p := f.person(ada)
	f.rows("UPDATE accounts_go.accounts SET email_verified_at=now() WHERE id=$1 RETURNING id::text", p.userID())
	requestLink := func(status int) {
		t.Helper()
		call[object](p, http.MethodPost, deletePath, object{"challenge": p.proveDeletion(ada)}, status)
	}
	const preview = "/v1/account-deletions/preview"
	requestLink(http.StatusAccepted)
	old := m.token(t, accounts.DeletionConfirmation)
	m.full = true
	requestLink(http.StatusTooManyRequests)
	call[object](p, http.MethodPost, preview, old, http.StatusBadRequest)
	m.full, m.fail = false, true
	requestLink(http.StatusAccepted)
	call[object](p, http.MethodPost, preview, m.token(t, accounts.DeletionConfirmation), http.StatusBadRequest)
	m.fail = false
	requestLink(http.StatusAccepted)
	f.clock.Advance(31 * time.Minute)
	call[object](p, http.MethodPost, preview, m.token(t, accounts.DeletionConfirmation), http.StatusBadRequest)
	p.userID()
}

func TestTwoOwnersConfirmDeletion(t *testing.T) {
	t.Parallel()
	m := &accountMailbox{}
	f := m.fixture(t)
	first := f.person(ada).shop()
	second := first.join(bob, "owner")
	var links []object
	for _, person := range []struct {
		person
		address string
	}{{first.person, ada}, {second, bob}} {
		f.rows("UPDATE accounts_go.accounts SET email_verified_at=now() WHERE id=$1 RETURNING id::text", person.userID())
		call[object](person.person, http.MethodPost, deletePath, object{"challenge": person.proveDeletion(person.address)}, http.StatusAccepted)
		links = append(links, m.token(t, accounts.DeletionConfirmation))
	}
	var done sync.WaitGroup
	results := make([]int, 2)
	for i, link := range links {
		done.Go(func() {
			results[i] = f.do(request{method: http.MethodPost, path: "/v1/account-deletions/confirm", origin: appURL, body: link}).Code
		})
	}
	done.Wait()
	slices.Sort(results)
	if !slices.Equal(results, []int{http.StatusAccepted, http.StatusConflict}) {
		t.Fatal(results)
	}
}

func TestNewAddressInvalidatesDeletionLink(t *testing.T) {
	t.Parallel()
	m := &accountMailbox{}
	f := m.fixture(t)
	owner := f.person(ada).shop()
	f.rows("UPDATE accounts_go.accounts SET email_verified_at=now() WHERE id=$1 RETURNING id::text", owner.userID())
	proof := object{"challenge": owner.proveDeletion(ada), "business_ids": []string{owner.id}}
	call[object](owner.person, http.MethodPost, deletePath, proof, http.StatusAccepted)
	link := m.token(t, accounts.DeletionConfirmation)
	cookies, w := f.signIn("ada.new@example.com", map[string]any{"sub": "sub-" + ada})
	if cookies == nil {
		t.Fatalf("new address = %d", w.Code)
	}
	p := person{f, cookies}
	call[object](p, http.MethodPost, "/v1/account-deletions/preview", link, http.StatusBadRequest)
	if !call[gen.Me](p, http.MethodGet, "/v1/me", nil, http.StatusOK).DeletionNeedsConfirmedEmail {
		t.Fatal("new address has old confirmation")
	}
}

func TestInvitationCannotReopenDeletedBusiness(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.person(ada).shop()
	call[gen.Invitation](owner.person, http.MethodPost, owner.base+"/invitations", object{"email": bob, "role": "owner"}, http.StatusCreated)
	proof := object{"challenge": owner.proveDeletion(ada), "business_ids": []string{owner.id}}
	call[object](owner.person, http.MethodPost, deletePath, proof, http.StatusAccepted)
	other := f.person(bob)
	if got := f.rows("SELECT user_id::text FROM memberships WHERE business_id=$1 AND user_id=$2", owner.id, other.userID()); len(got) != 0 {
		t.Fatal("invitation reopened the business")
	}
	if err := f.auth.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentCleanupOfTwoBusinesses(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.person(ada)
	first, second := p.shop(), p.shop()
	shared := p.shop()
	other := shared.join(bob, "owner")
	issued := shared.issue(shared.draft(0))
	before := shared.pdf(issued)
	proof := object{"challenge": p.proveDeletion(ada), "business_ids": []string{second.id, first.id}}
	call[object](p, http.MethodPost, deletePath, proof, http.StatusAccepted)
	var done sync.WaitGroup
	for range 2 {
		done.Go(func() {
			if err := f.auth.CleanUp(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	done.Wait()
	if got := f.rows("SELECT id::text FROM businesses"); !slices.Equal(got, []string{shared.id}) {
		t.Fatal(got)
	}
	shared.person = other
	if !bytes.Equal(before, shared.pdf(issued)) {
		t.Fatal("the shared invoice changed")
	}
}

func TestCleanupRetriesOnlyFailedBusiness(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.person(ada)
	var ids []string
	for range 11 {
		ids = append(ids, p.shop().id)
	}
	slices.Sort(ids)
	impact := call[gen.DeletionImpact](p, http.MethodGet, deletePath+"-impact", nil, http.StatusOK)
	if len(impact.Businesses) != len(ids) {
		t.Fatal("incomplete impact")
	}
	call[object](p, http.MethodPost, deletePath, object{"challenge": p.proveDeletion(ada), "business_ids": ids}, http.StatusAccepted)
	f.rows("ALTER TABLE memberships ADD CONSTRAINT fail_leave CHECK (removed_at IS NULL OR business_id <> '" + ids[0] + "')")
	if err := f.auth.CleanUp(t.Context()); err == nil {
		t.Fatal("cleanup did not report the failed membership")
	}
	if got := f.rows("SELECT id::text FROM businesses"); !slices.Equal(got, ids[:1]) {
		t.Fatal(got)
	}
	f.rows("ALTER TABLE memberships DROP CONSTRAINT fail_leave")
	if err := f.auth.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := f.rows("SELECT id::text FROM businesses"); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestInvitationDuringAccountDeletion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.person(ada).shop()
	call[gen.Invitation](owner.person, http.MethodPost, owner.base+"/invitations", object{"email": bob, "role": "owner"}, http.StatusCreated)
	proof := object{"challenge": owner.proveDeletion(ada), "business_ids": []string{owner.id}}
	var status int
	var other person
	var done sync.WaitGroup
	done.Go(func() { status = owner.do(http.MethodPost, deletePath, proof).Code })
	done.Go(func() { other = f.person(bob) })
	done.Wait()
	joined := len(f.rows("SELECT user_id::text FROM memberships WHERE business_id=$1 AND user_id=$2", owner.id, other.userID())) != 0
	if joined && status != http.StatusConflict || !joined && status != http.StatusAccepted {
		t.Fatalf("joined = %v, deletion = %d", joined, status)
	}
	if err := f.auth.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if exists := len(f.rows("SELECT id::text FROM businesses WHERE id=$1", owner.id)) != 0; exists != joined {
		t.Fatal("unexpected business after cleanup")
	}
}

const keysPath = "/v1/accounts/current/api-keys"

func TestHandoverKeys(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := f.person(ada).shop()
	input := object{"name": "Casecount", "scope": "quote-handover:" + s.id}
	if w := s.do(http.MethodPost, keysPath, object{"name": "Casecount", "scope": "quote-handover:" + uuid.NewString()}); w.Code != http.StatusForbidden {
		t.Fatalf("grant outside the business = %d", w.Code)
	}
	w := s.do(http.MethodPost, keysPath, input)
	var grant struct {
		Key    struct{ ID string }
		Secret string
	}
	if w.Code != http.StatusCreated || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &grant) != nil || grant.Secret == "" || grant.Key.ID == "" {
		t.Fatalf("grant = %d %s", w.Code, problemCode(w))
	}
	list := s.do(http.MethodGet, keysPath, nil)
	if list.Code != http.StatusOK || strings.Contains(list.Body.String(), grant.Secret) || !strings.Contains(list.Body.String(), grant.Key.ID) {
		t.Error("expected key metadata only")
	}
	if got := s.do(http.MethodDelete, keysPath+"/"+grant.Key.ID, nil).Code; got != http.StatusNoContent {
		t.Fatalf("revoke = %d", got)
	}
	if strings.Contains(s.do(http.MethodGet, keysPath, nil).Body.String(), grant.Key.ID) {
		t.Error("revoked key still listed")
	}
}

func TestHandoverProofAndExpiry(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := f.person(ada).shop()
	input := object{"name": "Casecount", "scope": "quote-handover:" + s.id, "expires_at": f.clock.Now().Add(time.Minute)}
	for _, r := range []request{
		{origin: appURL}, {cookies: s.cookies, origin: "https://other.example.com"}, {cookies: s.cookies, origin: appURL, csrf: "invalid"},
	} {
		r.method, r.path, r.body = http.MethodPost, keysPath, input
		if got := f.do(r).Code; got != 401 && got != 403 {
			t.Fatalf("unproven key creation = %d", got)
		}
	}
	var grant struct{ Secret string }
	w := s.do(http.MethodPost, keysPath, input)
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &grant) != nil || grant.Secret == "" {
		t.Fatalf("create expiring key = %d", w.Code)
	}
	f.clock.Advance(time.Minute)
	if got := s.handover(grant.Secret, uuid.NewString(), []byte("{}")).Code; got != 401 {
		t.Fatalf("expired key = %d", got)
	}
	f.clock.Advance(time.Hour)
	delete(input, "expires_at")
	w = s.do(http.MethodPost, keysPath, input)
	if w.Code != 403 || problemCode(w) != "fresh_authentication_required" {
		t.Errorf("stale proof = %d %s", w.Code, problemCode(w))
	}
}
