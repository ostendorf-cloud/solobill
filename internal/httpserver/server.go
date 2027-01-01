// SPDX-License-Identifier: Elastic-2.0

// Package httpserver builds the HTTP side of the server: the router, the middleware, who may call
// which route, the operations of the contract, the probes and the life cycle of the listeners.
package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"

	"github.com/ostendorf-cloud/solobill/internal/documentmail"
	"github.com/ostendorf-cloud/solobill/internal/submission"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/asset"
	"github.com/ostendorf-cloud/solobill/internal/auth"
	"github.com/ostendorf-cloud/solobill/internal/bank"
	"github.com/ostendorf-cloud/solobill/internal/bookkeeping"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/connection"
	"github.com/ostendorf-cloud/solobill/internal/customer"
	"github.com/ostendorf-cloud/solobill/internal/dataimport"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/euer"
	"github.com/ostendorf-cloud/solobill/internal/export"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/logo"
	"github.com/ostendorf-cloud/solobill/internal/overview"
	"github.com/ostendorf-cloud/solobill/internal/push"
	"github.com/ostendorf-cloud/solobill/internal/receipt"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
	readTimeout       = 30 * time.Second
	// writeTimeout covers a PDF that waits for a free slot and is then rendered.
	writeTimeout = time.Minute
	// maxBodyBytes is the largest request body the server reads.
	maxBodyBytes = 1 << 20
)

// Options are the inputs of the router.
type Options struct {
	// Logger writes the request log. The default is slog.Default().
	Logger *slog.Logger
	// MeterProvider measures the requests. The default measures nothing.
	MeterProvider metric.MeterProvider
	// Lifecycle tells /readyz about the shutdown. The default never ends.
	Lifecycle *Lifecycle
	// NewID makes a request ID. The default is 16 random bytes in hex.
	NewID func() string

	Pool     *pgxpool.Pool
	Auth     *auth.Service
	Renderer invoice.Renderer
	// Files holds the file store. The default has none.
	Files *filestore.Monitor
	// Counter counts issued invoices. The default counts nothing.
	Counter invoice.Counter
	// Now is the clock, time.Now when nil.
	Now func() time.Time

	// AppURL is the one origin of the web app and the API.
	AppURL string
	// AllowedHosts are the values of the Host header that are answered, besides the probes.
	AllowedHosts       []string
	TrustedProxyHeader string

	// Connections is the bank connection. The default is one that is off.
	Connections *connection.Service
	// Push sends web push. The default is one that is off.
	Push *push.Service
	Mail *documentmail.Service
}

type server struct {
	Options
	limits     limits
	businesses *business.Service
	customers  *customer.Service
	invoices   *invoice.Service
	quotes     *invoice.Service
	books      *bookkeeping.Service
	assets     *asset.Service
	vault      *vault.Vault
	receipts   *receipt.Service
	logos      *logo.Service
	years      *euer.Service
	exports    *export.Service
	bank       *bank.Service
	overview   *overview.Service
	imports    *dataimport.Service
	pdfReview  sync.Mutex
	// connections is Options.Connections for the operations.
	connections *connection.Service
	push        *push.Service
}

// New builds the handler of the API with its middleware: telemetry, request ID, request log,
// recovery from a panic, security headers, the check of the host and a limit on the body.
// Every route needs a session unless access.go says otherwise.
func New(opts Options) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.MeterProvider == nil {
		opts.MeterProvider = noop.NewMeterProvider()
	}
	if opts.Lifecycle == nil {
		opts.Lifecycle = NewLifecycle()
	}
	if opts.NewID == nil {
		opts.NewID = newRequestID
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Files == nil {
		opts.Files = filestore.NewMonitor(nil, opts.Logger, opts.Now)
	}
	if opts.Connections == nil {
		opts.Connections = &connection.Service{Pool: opts.Pool, Now: opts.Now}
	}
	if opts.Mail == nil {
		opts.Mail = &documentmail.Service{Pool: opts.Pool, Now: opts.Now, Send: submission.Transport{}.Send}
	}
	if opts.Push == nil {
		opts.Push = push.New(push.Options{Pool: opts.Pool})
	}
	books := &bookkeeping.Service{Pool: opts.Pool, Now: opts.Now}
	transactions := &bank.Service{Pool: opts.Pool, Now: opts.Now}
	files := &vault.Vault{Pool: opts.Pool, Monitor: opts.Files, Logger: opts.Logger, Now: opts.Now}
	// A renderer that cannot check a logo takes none.
	printer, _ := opts.Renderer.(logo.Printer)
	// One live preview at a time leaves the other process of the renderer to issuing and downloads.
	previewSlot := make(chan struct{}, 1)
	s := &server{
		Options: opts, limits: newLimits(opts.Now),
		businesses: &business.Service{Pool: opts.Pool, Today: func() time.Time { return invoice.Today(opts.Now()) }},
		customers:  &customer.Service{Pool: opts.Pool},
		books:      books,
		assets:     &asset.Service{Pool: opts.Pool, Now: opts.Now},
		invoices: &invoice.Service{RecordCash: func(ctx context.Context, q *sqlcgen.Queries, b, user, doc, account uuid.UUID, day time.Time, cents int64) error {
			_, err := books.RecordPaymentIn(ctx, q, b, user, doc, bookkeeping.Payment{AmountCents: cents, PaymentDate: day, MoneyAccountID: account})
			return err
		}, FindPayments: transactions.SuggestedPayments, Pool: opts.Pool, Renderer: opts.Renderer, Logos: files, Counter: opts.Counter, Now: opts.Now, PreviewSlot: previewSlot},
		quotes:   &invoice.Service{Kind: invoice.Quotes, Pool: opts.Pool, Renderer: opts.Renderer, Logos: files, Now: opts.Now, PreviewSlot: previewSlot},
		vault:    files,
		receipts: &receipt.Service{Vault: files, EInvoices: einvoice.NewReader(einvoice.Options{})},
		logos:    &logo.Service{Vault: files, Printer: printer},
		years:    &euer.Service{Pool: opts.Pool, Now: opts.Now},
		exports:  &export.Service{Pool: opts.Pool, Vault: files, Now: opts.Now},
		bank:     transactions,
		overview: &overview.Service{Pool: opts.Pool, Now: opts.Now},

		connections: opts.Connections,
		push:        opts.Push,
	}
	s.imports = &dataimport.Service{
		Pool: opts.Pool, Vault: files, Books: s.books, Assets: s.assets, Years: s.years, Logger: opts.Logger, Now: opts.Now,
	}

	mux := http.NewServeMux()
	guarded := &guardedMux{mux: mux, server: s}
	var ping func(context.Context) error
	if opts.Pool != nil {
		ping = opts.Pool.Ping
	}
	guarded.HandleFunc("GET /healthz", healthz)
	guarded.HandleFunc("GET /readyz", readyz(opts.Lifecycle, ping))
	// Redirects and cookies are written by hand: the generator leaves them out.
	// The routes of accounts-go check the session, the origin and the token themselves. /v1/accounts,
	// where a password account would start, is not among them: a first sign-in uses the provider.
	accounts := s.Auth.Handler(s.clientKey)
	for _, pattern := range accountRoutes {
		mux.Handle(pattern, accounts)
	}
	mux.HandleFunc("/v1/accounts", func(w http.ResponseWriter, _ *http.Request) { writeNotFound(w) })
	guarded.HandleFunc(accountExportRoute, s.exportAccount)
	guarded.HandleFunc("GET "+connection.CallbackPath, s.finishBankConsent)

	strict := gen.NewStrictHandlerWithOptions(&api{s}, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  requestError,
		ResponseErrorHandlerFunc: responseError,
	})
	gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{BaseRouter: guarded, ErrorHandlerFunc: requestError})

	// Directly around the mux, so the matched route reaches the metrics.
	routed := otelhttp.RouteMiddleware(mux)
	router := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := mux.Handler(r)
		if len(r.Header.Values("Authorization")) != 0 && tokenPermission(r.Method, pattern) == "" {
			writeUnauthenticated(w)
			return
		}
		if pattern == "" {
			notMatched(mux, w, r)
			return
		}
		routed.ServeHTTP(w, r)
	})
	route := func(r *http.Request) string {
		if _, pattern := mux.Handler(r); pattern != "" {
			return pattern
		}
		return "unmatched"
	}

	return chain(router,
		telemetryMiddleware(opts.MeterProvider),
		requestIDMiddleware(opts.Logger, opts.NewID),
		logMiddleware(route),
		recoverMiddleware(),
		securityHeadersMiddleware(),
		hostMiddleware(opts.AllowedHosts),
		bodyLimitMiddleware(route),
	)
}

// telemetryMiddleware measures every request and reads the trace of an incoming traceparent.
func telemetryMiddleware(provider metric.MeterProvider) Middleware {
	return func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "api",
			otelhttp.WithRouteTracking(),
			otelhttp.WithMeterProvider(provider),
			otelhttp.WithPropagators(propagation.TraceContext{}),
		)
	}
}

// NewServer wraps a handler in an http.Server with the timeouts every server of the process uses.
func NewServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}
