// SPDX-License-Identifier: Elastic-2.0

// Package enablebanking reads a bank through the Enable Banking API. None of the types of the
// library leaves the package. No error holds a key, a code, a session id or anything about an
// account.
package enablebanking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	eb "github.com/ostendorf-cloud/enablebanking-go"

	"github.com/ostendorf-cloud/solobill/internal/secret"
)

const (
	service = "AIS"
	// defaultConsent is asked for when the bank names no maximum.
	defaultConsent = 90 * 24 * time.Hour
	// consentMargin keeps the asked end below the limit when clocks differ a little.
	consentMargin = time.Minute
	// maxPages bounds one transaction read.
	maxPages = 1000
	// timeout bounds one request.
	timeout = 20 * time.Second
)

// The kinds of account holder a consent can be asked for.
const (
	PSUBusiness = "business"
	PSUPersonal = "personal"
)

// The errors the client answers with. Every other error means that the request failed.
var (
	// ErrConsentExpired says that the consent of the session has ended.
	ErrConsentExpired = errors.New("the consent has expired")
	// ErrConsentRevoked says that the bank or the person closed the session.
	ErrConsentRevoked = errors.New("the consent was revoked")
	// ErrRateLimited says that the bank allows no further request for now.
	ErrRateLimited = errors.New("the bank limits the requests")
	// ErrRejected says that the provider does not accept the application id and key.
	ErrRejected = errors.New("the provider rejects the application")
	// ErrUnknownBank says that the list of the country has no bank of that name for this kind of
	// account.
	ErrUnknownBank = errors.New("unknown bank")
	// ErrUnreadable says that the bank sent an entry that cannot be read.
	ErrUnreadable = errors.New("an entry of the bank cannot be read")
)

// Credentials are the own application of a business at the provider.
type Credentials struct {
	ApplicationID string
	// PrivateKey is an RSA key in PEM.
	PrivateKey secret.String
}

// Bank is a bank that can be connected.
type Bank struct {
	Name    string
	Country string
	// PSUTypes are the kinds of account holder the bank offers, PSUBusiness and PSUPersonal.
	PSUTypes []string
}

// ConsentRequest starts a consent.
type ConsentRequest struct {
	Bank, Country, PSUType string
	State                  string
	RedirectURL            string
}

// Session is a given consent.
type Session struct {
	ID secret.String
	// ValidUntil is when the consent ends. It is zero when the provider names no end.
	ValidUntil time.Time
	Accounts   []Account
}

// Account is one account of a session.
type Account struct {
	// UID names the account in this session only.
	UID string
	// IdentificationHash stays the same across sessions. It can be empty.
	IdentificationHash string
	IBAN               string
	Name               string
	// Currency has three capital letters.
	Currency string
}

// Transaction is one booked entry of an account.
type Transaction struct {
	// Reference is the entry reference of the bank. It can be empty or repeat.
	Reference string
	// BookingDate is YYYY-MM-DD. ValueDate can be empty.
	BookingDate string
	ValueDate   string
	// Amount is a signed decimal. Negative is spent.
	Amount           string
	Currency         string
	CounterpartyName string
	CounterpartyIBAN string
	Purpose          string
	BankCode         string
	// Raw is the entry as the provider sent it.
	Raw json.RawMessage
}

// Provider makes the client of one application.
type Provider struct {
	baseURL string
	http    *http.Client
	now     func() time.Time
}

// New returns a Provider for the API at baseURL. An empty baseURL means the production API and a
// nil httpClient a client with a timeout. Redirects are never followed. Plain http is accepted for
// a loopback host and for a host name without a dot, such as a Compose service.
func New(baseURL string, httpClient *http.Client) *Provider {
	if baseURL == "" {
		baseURL = eb.ProductionURL
	}

	h := &http.Client{Timeout: timeout}
	if httpClient != nil {
		copied := *httpClient
		h = &copied
	}
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	// The library takes plain http for loopback names only, so a service name is swapped in below.
	if u, err := url.Parse(baseURL); err == nil && u.Scheme == "http" && isServiceName(u.Hostname()) {
		next := h.Transport
		if next == nil {
			next = http.DefaultTransport
		}
		h.Transport = hostRewrite{host: u.Host, next: next}
		u.Host = "localhost"
		baseURL = u.String()
	}

	return &Provider{baseURL: baseURL, http: h, now: time.Now}
}

func isServiceName(host string) bool {
	return host != "" && host != "localhost" && !strings.ContainsAny(host, ".:")
}

type hostRewrite struct {
	host string
	next http.RoundTripper
}

func (t hostRewrite) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Host, r.Host = t.host, t.host

	return t.next.RoundTrip(r)
}

// Client calls the provider with one application.
type Client struct {
	api *eb.Client
	now func() time.Time
}

// Client returns ErrRejected when the key cannot be read. It sends no request.
func (p *Provider) Client(c Credentials) (*Client, error) {
	signer, err := eb.NewSigner(c.ApplicationID, []byte(c.PrivateKey.Reveal()))
	if err != nil {
		return nil, fmt.Errorf("enablebanking: read key: %w", ErrRejected)
	}

	api, err := eb.New(signer, eb.WithBaseURL(p.baseURL), eb.WithHTTPClient(p.http))
	if err != nil {
		return nil, errors.New("enablebanking: invalid base URL")
	}

	return &Client{api: api, now: p.now}, nil
}

var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)

// aspsps lists the banks of a country for every kind of account holder.
func (c *Client) aspsps(ctx context.Context, country string) ([]eb.ASPSP, error) {
	if !countryPattern.MatchString(country) {
		return nil, errors.New("enablebanking: list banks: invalid country")
	}

	list, err := c.api.ListASPSPs(ctx, eb.ListASPSPsOptions{Country: country, Service: service})
	if err != nil {
		return nil, mapError(err)
	}

	return list, nil
}

// psuTypes keeps the kinds a consent can be asked for.
func psuTypes(in []string) []string {
	out := []string{}
	for _, t := range []string{PSUBusiness, PSUPersonal} {
		if slices.Contains(in, t) {
			out = append(out, t)
		}
	}

	return out
}

// Banks lists the banks of a country.
func (c *Client) Banks(ctx context.Context, country string) ([]Bank, error) {
	list, err := c.aspsps(ctx, country)
	if err != nil {
		return nil, err
	}

	out := make([]Bank, 0, len(list))
	for _, a := range list {
		if types := psuTypes(a.PSUTypes); len(types) > 0 {
			out = append(out, Bank{Name: a.Name, Country: a.Country, PSUTypes: types})
		}
	}

	return out, nil
}

// Authorize starts a consent that lasts as long as the bank allows and returns the address the
// person has to open.
func (c *Client) Authorize(ctx context.Context, r ConsentRequest) (string, error) {
	if !countryPattern.MatchString(r.Country) {
		return "", ErrUnknownBank
	}

	list, err := c.aspsps(ctx, r.Country)
	if err != nil {
		return "", err
	}

	for _, a := range list {
		if a.Name != r.Bank || a.Country != r.Country || !slices.Contains(a.PSUTypes, r.PSUType) {
			continue
		}

		validity := a.MaximumConsentValidity
		if validity <= 0 {
			validity = defaultConsent
		}
		if validity > 2*consentMargin {
			validity -= consentMargin
		}

		resp, err := c.api.StartAuth(ctx, eb.StartAuthRequest{
			ASPSP:       eb.ASPSPRef{Name: a.Name, Country: a.Country},
			State:       r.State,
			RedirectURL: r.RedirectURL,
			ValidUntil:  c.now().UTC().Add(validity),
			PSUType:     r.PSUType,
		})
		if err != nil {
			return "", mapError(err)
		}

		// The person's browser opens this address, so no other scheme passes.
		if u, err := url.Parse(resp.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return "", errors.New("enablebanking: start auth: invalid address")
		}

		return resp.URL, nil
	}

	return "", ErrUnknownBank
}

// CreateSession trades the code of the redirect for a session.
func (c *Client) CreateSession(ctx context.Context, code string) (Session, error) {
	s, err := c.api.CreateSession(ctx, code)
	if err != nil {
		return Session{}, mapError(err)
	}

	out := Session{ID: secret.String(s.ID), ValidUntil: s.ValidUntil, Accounts: []Account{}}
	for _, a := range s.Accounts {
		// Without a uid the bank gives no access to the account.
		if a.UID == "" {
			continue
		}
		out.Accounts = append(out.Accounts, mapAccount(a))
	}

	return out, nil
}

// EndSession ends a consent.
func (c *Client) EndSession(ctx context.Context, sessionID secret.String) error {
	if err := c.api.DeleteSession(ctx, sessionID.Reveal()); err != nil {
		return mapError(err)
	}

	return nil
}

// Transactions calls yield once per page with its booked entries. from is YYYY-MM-DD, or empty for
// the longest history the bank gives. An error of yield ends the read and is returned.
func (c *Client) Transactions(ctx context.Context, uid, from string, yield func([]Transaction) error) error {
	req := eb.TransactionsRequest{AccountUID: uid}
	if from == "" {
		req.Strategy = eb.StrategyLongest
	} else {
		day, err := time.Parse(time.DateOnly, from)
		if err != nil {
			return errors.New("enablebanking: get transactions: invalid start date")
		}
		req.DateFrom = day
	}

	seen := map[string]bool{}
	for range maxPages {
		page, err := c.api.GetTransactions(ctx, req)
		if err != nil {
			return mapError(err)
		}

		rows, err := mapPage(page.Transactions, from)
		if err != nil {
			return err
		}

		if err := yield(rows); err != nil {
			return err
		}

		if page.ContinuationKey == "" {
			return nil
		}
		if seen[page.ContinuationKey] {
			break
		}
		seen[page.ContinuationKey] = true
		req.ContinuationKey = page.ContinuationKey
	}

	return errors.New("enablebanking: get transactions: the pages do not end")
}
