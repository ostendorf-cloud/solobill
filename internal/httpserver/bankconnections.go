// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/solobill/internal/connection"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/page"
	"github.com/ostendorf-cloud/solobill/internal/secret"
)

// The operations of the bank connection, and the return from a bank.

// utc is a time of an answer, nil without one.
func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func applicationOf(a connection.Application) gen.BankApplication {
	return gen.BankApplication{ApplicationId: a.ApplicationID, CreatedAt: a.CreatedAt.UTC()}
}

func bankConnectionOf(c connection.Connection) gen.BankConnection {
	out := gen.BankConnection{
		Id: c.ID, BankName: c.BankName, Country: c.BankCountry, PsuType: gen.BankConnectionPsuType(c.PsuType),
		State: gen.BankConnectionState(c.State), ConsentExpiresAt: utc(c.ConsentExpiresAt), ConsentByMember: c.ConsentByMember,
		LastSyncedAt: utc(c.LastSyncedAt), NextSyncAt: utc(c.NextSync), NextScheduledAt: utc(c.NextScheduled),
		Accounts: make([]gen.BankConnectionAccount, len(c.Accounts)),
	}
	for i, a := range c.Accounts {
		out.Accounts[i] = gen.BankConnectionAccount{
			Id: a.ID, Iban: a.Iban, Name: a.Name, Currency: a.Currency, MoneyAccountId: a.MoneyAccountID, SyncedUntil: dateOf(a.SyncedUntil),
		}
	}
	if r := c.LastRun; r != nil {
		out.LastSync = &gen.BankSync{
			State: gen.BankSyncState(r.State), ErrorCode: r.ErrorCode, AddedCount: r.AddedCount,
			CreatedAt: r.CreatedAt.UTC(), FinishedAt: utc(r.FinishedAt),
		}
	}
	return out
}

// GetBankApplication implements gen.StrictServerInterface.
func (a *api) GetBankApplication(ctx context.Context, req gen.GetBankApplicationRequestObject) (gen.GetBankApplicationResponseObject, error) {
	v, err := a.connections.Setup(ctx, req.BusinessId, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	out := gen.GetBankApplication200JSONResponse{Enabled: v.Enabled, RedirectUrl: v.RedirectURL}
	if v.Application != nil {
		app := applicationOf(*v.Application)
		out.Application = &app
	}
	return out, nil
}

// AddBankApplication implements gen.StrictServerInterface.
func (a *api) AddBankApplication(ctx context.Context, req gen.AddBankApplicationRequestObject) (gen.AddBankApplicationResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.connections.AddApplication(ctx, req.BusinessId, userFrom(ctx).ID, b.ApplicationId, secret.String(b.PrivateKey))
	if err != nil {
		return nil, err
	}
	return gen.AddBankApplication201JSONResponse(applicationOf(v)), nil
}

// RemoveBankApplication implements gen.StrictServerInterface.
func (a *api) RemoveBankApplication(ctx context.Context, req gen.RemoveBankApplicationRequestObject) (gen.RemoveBankApplicationResponseObject, error) {
	if err := a.connections.RemoveApplication(ctx, req.BusinessId, userFrom(ctx).ID); err != nil {
		return nil, err
	}
	return gen.RemoveBankApplication204Response{}, nil
}

// ListBanks implements gen.StrictServerInterface.
func (a *api) ListBanks(ctx context.Context, req gen.ListBanksRequestObject) (gen.ListBanksResponseObject, error) {
	p, err := pageOf(req.Params.Limit, nil)
	if err != nil {
		return nil, err
	}
	found, err := a.connections.Banks(ctx, req.BusinessId, userFrom(ctx).ID, req.Params.Country)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(found, func(x, y enablebanking.Bank) int { return strings.Compare(x.Name, y.Name) })
	// The cursor is the name of the last bank of the page before.
	after := value(req.Params.Cursor)
	items, next := []gen.Bank{}, ""
	for _, b := range found {
		if after != "" && b.Name <= after {
			continue
		}
		if len(items) == p.Limit {
			next = items[len(items)-1].Name
			break
		}
		types := make([]gen.BankPsuTypes, len(b.PSUTypes))
		for i, t := range b.PSUTypes {
			types[i] = gen.BankPsuTypes(t)
		}
		items = append(items, gen.Bank{Name: b.Name, Country: b.Country, PsuTypes: types})
	}
	return gen.ListBanks200JSONResponse{Items: items, NextCursor: next}, nil
}

// ListBankConnections implements gen.StrictServerInterface.
func (a *api) ListBankConnections(ctx context.Context, req gen.ListBankConnectionsRequestObject) (gen.ListBankConnectionsResponseObject, error) {
	p, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	found, err := a.connections.Connections(ctx, req.BusinessId, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	// The ids follow the time, so the oldest comes first.
	found = slices.DeleteFunc(found, func(c connection.Connection) bool { return p.Cursor != uuid.Nil && c.ID.String() <= p.Cursor.String() })
	found, next := page.Cut(p, found, func(c connection.Connection) uuid.UUID { return c.ID })
	items := make([]gen.BankConnection, len(found))
	for i, c := range found {
		items[i] = bankConnectionOf(c)
	}
	return gen.ListBankConnections200JSONResponse{Items: items, NextCursor: next}, nil
}

// AddBankConnection implements gen.StrictServerInterface.
func (a *api) AddBankConnection(ctx context.Context, req gen.AddBankConnectionRequestObject) (gen.AddBankConnectionResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := a.connections.Create(ctx, req.BusinessId, userFrom(ctx).ID, b.BankName, b.Country, string(b.PsuType))
	if err != nil {
		return nil, err
	}
	return gen.AddBankConnection201JSONResponse(bankConnectionOf(v)), nil
}

// RemoveBankConnection implements gen.StrictServerInterface.
func (a *api) RemoveBankConnection(ctx context.Context, req gen.RemoveBankConnectionRequestObject) (gen.RemoveBankConnectionResponseObject, error) {
	if err := a.connections.Remove(ctx, req.BusinessId, userFrom(ctx).ID, req.BankConnectionId); err != nil {
		return nil, err
	}
	return gen.RemoveBankConnection204Response{}, nil
}

// AuthorizeBankConnection implements gen.StrictServerInterface.
func (a *api) AuthorizeBankConnection(ctx context.Context, req gen.AuthorizeBankConnectionRequestObject) (gen.AuthorizeBankConnectionResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	target, err := a.connections.Authorize(ctx, req.BusinessId, userFrom(ctx).ID, req.BankConnectionId, locale(string(b.Locale)))
	if err != nil {
		return nil, err
	}
	return gen.AuthorizeBankConnection200JSONResponse{Url: target}, nil
}

// AssignBankAccounts implements gen.StrictServerInterface.
func (a *api) AssignBankAccounts(ctx context.Context, req gen.AssignBankAccountsRequestObject) (gen.AssignBankAccountsResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	in := make([]connection.Assignment, len(b.Accounts))
	for i, v := range b.Accounts {
		in[i] = connection.Assignment{AccountID: v.Id, MoneyAccountID: v.MoneyAccountId}
	}
	v, err := a.connections.Assign(ctx, req.BusinessId, userFrom(ctx).ID, req.BankConnectionId, in)
	if err != nil {
		return nil, err
	}
	return gen.AssignBankAccounts200JSONResponse(bankConnectionOf(v)), nil
}

// SyncBankConnection implements gen.StrictServerInterface.
func (a *api) SyncBankConnection(ctx context.Context, req gen.SyncBankConnectionRequestObject) (gen.SyncBankConnectionResponseObject, error) {
	v, err := a.connections.Sync(ctx, req.BusinessId, userFrom(ctx).ID, req.BankConnectionId)
	if err != nil {
		return nil, err
	}
	return gen.SyncBankConnection202JSONResponse(bankConnectionOf(v)), nil
}

func locale(value string) string {
	if value == docpayload.LanguageGerman {
		return value
	}
	return docpayload.LanguageEnglish
}

// finishBankConsent is where the bank sends the browser back to. It is no sign-in, so it checks the
// session itself. The address it redirects to is built from the configured one, a known language and
// the parsed id of a business, never from other parts of the request.
func (s *server) finishBankConsent(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.limits.bankReturn.Allow(s.clientKey(r)); !ok {
		writeRateLimited(w, retry)
		return
	}
	query := r.URL.Query()
	state := query.Get("state")
	language, rest, _ := strings.Cut(state, ".")
	raw, _, _ := strings.Cut(rest, ".")
	businessID, err := uuid.Parse(raw)
	if err != nil {
		http.Redirect(w, r, s.AppURL+"/"+locale(language)+"/", http.StatusFound) //nolint:gosec // G710: the address is the configured one.
		return
	}
	result, connected := connection.Failed, uuid.Nil
	if user, err := s.Auth.Authenticate(r); err == nil {
		result, connected, err = s.Connections.Finish(r.Context(), businessID, user.ID, state, query.Get("code"))
		if err != nil {
			loggerFrom(r.Context()).WarnContext(r.Context(), "the return from a bank failed", "error", err)
		}
	}
	values := url.Values{"result": {result}}
	// The page opens the assignment of the connection that the consent was given for.
	if connected != uuid.Nil {
		values.Set("connection", connected.String())
	}
	target := s.AppURL + "/" + locale(language) + "/businesses/" + businessID.String() + "/bank/connection?" +
		values.Encode()
	http.Redirect(w, r, target, http.StatusFound) //nolint:gosec // G710: the address is the configured one.
}
