// SPDX-License-Identifier: Elastic-2.0

package auth

import (
	"bytes"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/oauth2"
)

// httpClientKey is where the library looks for the client that reaches the provider.
var httpClientKey = oauth2.HTTPClient //nolint:gochecknoglobals // A context key of another package.

// maxTokenAnswer bounds the answer of the token endpoint.
const maxTokenAnswer = 1 << 20

// providerTransport reaches the OpenID provider. It lets an answer of the token endpoint pass only
// when its ID token carries a verified address. The library verifies the signature of the same token
// afterwards, but does not look at the flag.
func (s *Service) providerTransport() http.RoundTripper {
	return roundTripper(func(r *http.Request) (*http.Response, error) {
		ctx := r.Context()
		r = r.Clone(ctx)
		if s.o.PlainProvider {
			r.URL.Scheme = "http"
		}
		if r.Method != http.MethodPost {
			return s.o.Transport.RoundTrip(r)
		}
		if s.names.plain {
			if err := plainRedirect(r); err != nil {
				return nil, err
			}
		}
		res, err := s.o.Transport.RoundTrip(r)
		if err != nil || res.StatusCode != http.StatusOK {
			return res, err
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, maxTokenAnswer))
		_ = res.Body.Close()
		if err != nil {
			return nil, err //nolint:wrapcheck // A transport hands on the error of the connection.
		}
		if !verifiedAddress(body) {
			s.o.Logger.WarnContext(ctx, "a sign-in failed: the provider sent no verified email address")
			body, res.StatusCode, res.Status = []byte(`{"error":"access_denied"}`), http.StatusForbidden, "403 Forbidden"
			res.Header.Del("Content-Length")
			res.ContentLength = int64(len(body))
		}
		res.Body = io.NopCloser(bytes.NewReader(body))
		return res, nil
	})
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// plainRedirect names the redirect address in the exchange as the browser knows it.
func plainRedirect(r *http.Request) error {
	raw, err := io.ReadAll(r.Body)
	_ = r.Body.Close()
	if err != nil {
		return err //nolint:wrapcheck // See above.
	}
	form, err := url.ParseQuery(string(raw))
	if err != nil {
		return err //nolint:wrapcheck // See above.
	}
	form.Set("redirect_uri", plain(form.Get("redirect_uri")))
	encoded := form.Encode()
	r.Body, r.ContentLength = io.NopCloser(strings.NewReader(encoded)), int64(len(encoded))
	r.Header.Set("Content-Length", strconv.Itoa(len(encoded)))
	r.GetBody = nil
	return nil
}

func plain(address string) string {
	if rest, ok := strings.CutPrefix(address, "https://"); ok {
		return "http://" + rest
	}
	return address
}

// verifiedAddress reads the ID token of an answer. Some providers send the flag as text. Names of
// claims are exact, and a name that comes twice or in another spelling makes the token unusable,
// because the library could read the other one.
func verifiedAddress(answer []byte) bool {
	var tokens struct {
		ID string `json:"id_token"`
	}
	if json.Unmarshal(answer, &tokens) != nil {
		return false
	}
	parts := strings.Split(tokens.ID, ".")
	if len(parts) != 3 {
		return false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var claims map[string]jsontext.Value
	if json.Unmarshal(payload, &claims) != nil {
		return false
	}
	for name := range claims {
		if name != "email" && strings.EqualFold(name, "email") {
			return false
		}
	}
	var email string
	if json.Unmarshal(claims["email"], &email) != nil || strings.TrimSpace(email) == "" {
		return false
	}
	flag := string(claims["email_verified"])
	return flag == "true" || flag == `"true"`
}
