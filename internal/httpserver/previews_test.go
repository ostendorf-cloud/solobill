// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/httpserver"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
)

// recorded is a renderer that remembers what it was asked to print. before, when set, runs in front
// of every render of a draft.
type recorded struct {
	renderer
	mu      sync.Mutex
	payload map[bool]docpayload.FrozenPayloadV5
	before  func(ctx context.Context) error
}

func (r *recorded) RenderDocument(ctx context.Context, p docpayload.FrozenPayloadV5, draft bool, logo []byte) ([]byte, error) {
	r.mu.Lock()
	r.payload[draft] = p
	before := r.before
	r.mu.Unlock()
	if draft && before != nil {
		if err := before(ctx); err != nil {
			return nil, err
		}
	}
	return r.Renderer.RenderDocument(ctx, p, draft, logo)
}

func (r *recorded) hold(before func(ctx context.Context) error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.before = before
}

func previewFixture(t *testing.T) (*fixture, *recorded) {
	t.Helper()
	r := &recorded{payload: map[bool]docpayload.FrozenPayloadV5{}}
	f := newFixture(t, func(o *httpserver.Options) {
		r.renderer = o.Renderer.(renderer) //nolint:forcetypeassert,errcheck // The fixture sets it.
		o.Renderer = r
	})
	return f, r
}

// preview asks for one preview. It moves the clock, so that the limit of the person never ends it.
func (s shop) preview(kind string, input object, draft any) *httptest.ResponseRecorder {
	s.f.clock.Advance(time.Second)
	body := object{"input": input}
	if draft != nil {
		body["draft_id"] = draft
	}
	return s.do(http.MethodPost, s.base+"/"+kind+"/preview", body)
}

func (s shop) previewed(kind string, input object, draft any) ([]byte, []int64, gen.Totals) {
	s.f.t.Helper()
	w := s.preview(kind, input, draft)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/pdf" || w.Header().Get("Cache-Control") != "no-store" ||
		!bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-")) {
		s.f.t.Fatalf("preview = %d %v %.300s", w.Code, w.Header(), w.Body)
	}
	nets := []int64{}
	for _, n := range strings.FieldsFunc(w.Header().Get("Solobill-Line-Net-Cents"), func(r rune) bool { return r == ',' }) {
		cents, err := strconv.ParseInt(n, 10, 64)
		if err != nil {
			s.f.t.Fatal(err)
		}
		nets = append(nets, cents)
	}
	var totals gen.Totals
	if err := json.Unmarshal([]byte(w.Header().Get("Solobill-Totals")), &totals); err != nil {
		s.f.t.Fatalf("totals %q: %v", w.Header().Get("Solobill-Totals"), err)
	}
	return w.Body.Bytes(), nets, totals
}

// written is everything a preview could have written in the database.
func (f *fixture) written() []string {
	f.t.Helper()
	conn, err := pgx.Connect(f.t.Context(), f.database)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = conn.Close(f.t.Context()) }()
	var out []string
	for _, table := range []string{
		"documents", "document_lines", "document_numbers", "document_pdfs", "document_xmls", "audit_events", "files", "quote_requests", "customers", "businesses",
	} {
		found, err := conn.Query(f.t.Context(), "SELECT to_jsonb(r)::text FROM "+table+" r ORDER BY id")
		if err != nil {
			f.t.Fatal(err)
		}
		texts, err := pgx.CollectRows(found, pgx.RowTo[string])
		if err != nil {
			f.t.Fatal(err)
		}
		out = append(out, texts...)
	}
	return out
}

// The preview of input is byte for byte the PDF of the draft that a save makes of it, watermark
// included, its headers are the amounts the saved draft shows, and it writes nothing.
func TestAPreviewIsTheDraftThatASaveWouldMake(t *testing.T) {
	t.Parallel()
	f, r := previewFixture(t)
	s := f.person(ada).shop()
	percent := object{"percent_permyriad": 1000}
	invoice := s.input(0)
	invoice["introduction"], invoice["notes"], invoice["subject"] = "Vielen Dank für den Auftrag.", "Bis bald.", "Wartung"
	invoice["lines"] = append(invoice["lines"].([]object), object{ //nolint:forcetypeassert,errcheck // input sets it.
		"description": "Beratung", "quantity_thousandths": 1000, "unit": "piece", "unit_price_cents": 333, "vat_rate_permyriad": 0, "discount": percent,
	})
	invoice["discount"] = percent
	quote := s.quoteInput()
	quote["introduction"], quote["discount"] = "Gern biete ich an:", object{"amount_cents": 500, "reason": "Treue"}

	type saved struct {
		ID       uuid.UUID `json:"id"`
		Revision int64     `json:"revision"`
		Number   string    `json:"number"`
		Totals   gen.Totals
		Lines    []struct {
			NetCents int64 `json:"net_cents"`
		}
	}
	for kind, input := range map[string]object{"invoices": invoice, "quotes": quote} {
		before := f.written()
		fresh, nets, totals := s.previewed(kind, input, nil)
		if diff := cmp.Diff(before, f.written()); diff != "" {
			t.Fatalf("%s: a preview wrote (-before +after):\n%s", kind, diff)
		}
		doc := call[saved](s.person, http.MethodPost, s.base+"/"+kind, input, http.StatusCreated)
		path := s.base + "/" + kind + "/" + doc.ID.String()
		pdfOf := func() []byte { return s.do(http.MethodGet, path+"/pdf", nil).Body.Bytes() }
		if !bytes.Equal(fresh, pdfOf()) {
			t.Errorf("%s: the preview is not the PDF of the draft", kind)
		}
		want := []int64{}
		for _, l := range doc.Lines {
			want = append(want, l.NetCents)
		}
		if diff := cmp.Diff(want, nets); diff != "" || len(nets) == 0 {
			t.Errorf("%s: nets (-saved +preview):\n%s", kind, diff)
		}
		if diff := cmp.Diff(doc.Totals, totals); diff != "" {
			t.Errorf("%s: totals (-saved +preview):\n%s", kind, diff)
		}

		// An edit of the saved draft: shown, and the draft keeps its revision and its content.
		input["introduction"] = "Anders"
		old, before := pdfOf(), f.written()
		changed, _, _ := s.previewed(kind, input, doc.ID)
		if bytes.Equal(changed, old) {
			t.Errorf("%s: the preview does not show the edit", kind)
		}
		// Left out, the introduction stays the saved one, as in an update.
		delete(input, "introduction")
		if kept, _, _ := s.previewed(kind, input, doc.ID); !bytes.Equal(kept, old) {
			t.Errorf("%s: the saved introduction is not kept", kind)
		}
		if diff := cmp.Diff(before, f.written()); diff != "" {
			t.Errorf("%s: a preview wrote (-before +after):\n%s", kind, diff)
		}

		// The issue takes the first number and prints what the preview showed.
		issued := call[saved](s.person, http.MethodPost, path+"/issue", object{"revision": doc.Revision}, http.StatusOK)
		if !strings.HasSuffix(issued.Number, f.year()+"0001") {
			t.Errorf("%s: number = %s", kind, issued.Number)
		}
		s.do(http.MethodGet, path+"/pdf", nil)
		shown, printed := r.payload[true], r.payload[false]
		shown.Number, shown.NumberValue, shown.NumberYear = printed.Number, printed.NumberValue, printed.NumberYear
		if diff := cmp.Diff(printed, shown); diff != "" {
			t.Errorf("%s: preview and issue differ (-issue +preview):\n%s", kind, diff)
		}
		if printed.Version != docpayload.Version5 || printed.Introduction == "" {
			t.Errorf("%s: version %d, introduction %q", kind, printed.Version, printed.Introduction)
		}
		if printed.TemplateVersion != docpayload.TemplateCurrent {
			t.Errorf("%s: template %q", kind, printed.TemplateVersion)
		}
		refused(s.person, http.MethodPost, s.base+"/"+kind+"/preview", object{"input": input, "draft_id": doc.ID}, http.StatusConflict, gen.NotDraft)
	}
}

func TestPreviewsOfCorrectionsAndCancellations(t *testing.T) {
	t.Parallel()
	f, r := previewFixture(t)
	s := f.person(ada).shop()
	first := s.input(0)
	first["introduction"] = "Hallo"
	invoice := s.issue(call[gen.Invoice](s.person, http.MethodPost, s.base+"/invoices", first, http.StatusCreated))

	correction := s.follow(invoice, "correct")
	if correction.Introduction == nil || *correction.Introduction != "Hallo" {
		t.Errorf("the correction has the introduction %v", correction.Introduction)
	}
	s.previewed("invoices", first, correction.Id)
	if p := r.payload[true]; p.Type != docpayload.TypeCorrection || p.Corrects == nil || p.Corrects.Number != invoice.Number {
		t.Errorf("type %s, corrects %+v", p.Type, p.Corrects)
	}

	cancellation := s.follow(invoice, "cancel")
	if cancellation.Introduction == nil || *cancellation.Introduction != "" {
		t.Errorf("the cancellation has the introduction %v", cancellation.Introduction)
	}
	day := f.today()
	empty := object{"customer_id": s.customer, "service_date_from": day, "service_date_to": day, "lines": []object{}, "introduction": "Leider"}
	_, nets, totals := s.previewed("invoices", empty, cancellation.Id)
	if p := r.payload[true]; !p.Cancellation() || p.Introduction != "Leider" || len(nets) != 0 || totals.GrossCents != 0 {
		t.Errorf("cancellation = %+v, %v, %+v", p, nets, totals)
	}
	if w := s.preview("invoices", s.input(0), cancellation.Id); w.Code != http.StatusBadRequest {
		t.Errorf("a cancellation with lines = %d", w.Code)
	}
	// Without the draft the same input is an invoice that lacks its lines.
	if w := s.preview("invoices", empty, nil); w.Code != http.StatusBadRequest || problemCode(w) != "validation_failed" {
		t.Errorf("no lines = %d %s", w.Code, w.Body)
	}
}

func TestWhatAPreviewRefuses(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := f.person(ada).shop()
	draft, quote := s.draft(0), s.quote()
	field := func(name string, value any) object {
		input := s.input(0)
		input[name] = value
		return input
	}
	line := s.input(0)["lines"].([]object)[0] //nolint:forcetypeassert,errcheck // input sets it.
	blank := object{"description": "", "quantity_thousandths": 1000, "unit": "hour", "unit_price_cents": 1, "vat_rate_permyriad": 0}
	for name, tc := range map[string]struct {
		kind  string
		input object
		draft any
		code  int
		want  string
		field string
	}{
		"a line without a text":   {"invoices", field("lines", []object{blank}), nil, 400, "validation_failed", "lines[0].description"},
		"a word that cannot fit":  {"invoices", field("introduction", strings.Repeat("W", 300)), nil, 400, "validation_failed", "introduction"},
		"a long introduction":     {"invoices", field("introduction", strings.Repeat("a ", 501)), nil, 400, "invalid_request", "introduction"},
		"too many lines":          {"invoices", field("lines", slices.Repeat([]object{line}, 201)), nil, 400, "invalid_request", "lines"},
		"an unknown customer":     {"invoices", field("customer_id", uuid.New()), nil, 400, "invalid_request", "customer_id"},
		"a rate of another case":  {"invoices", s.input(1900), nil, 400, "invalid_request", "lines[0].vat_rate_permyriad"},
		"a quote without its end": {"quotes", object{"customer_id": s.customer, "lines": []object{line}}, nil, 400, "validation_failed", "valid_until"},
		"a draft that is gone":    {"invoices", s.input(0), uuid.New(), 404, "not_found", ""},
		"a quote as an invoice":   {"invoices", s.input(0), quote.Id, 404, "not_found", ""},
		"an invoice as a quote":   {"quotes", s.quoteInput(), draft.Id, 404, "not_found", ""},
		"more than a megabyte":    {"invoices", field("notes", strings.Repeat("a", 1<<20)), nil, 413, "too_large", ""},
	} {
		w := s.preview(tc.kind, tc.input, tc.draft)
		if w.Code != tc.code || problemCode(w) != tc.want || !strings.Contains(w.Body.String(), `"`+tc.field) {
			t.Errorf("%s = %d %s, want %d %s %s", name, w.Code, w.Body, tc.code, tc.want, tc.field)
		}
	}

	other := f.person(bob).shop()
	if w := other.preview("invoices", other.input(0), draft.Id); w.Code != http.StatusNotFound {
		t.Errorf("the draft of another business = %d", w.Code)
	}
	if w := other.preview("invoices", s.input(0), nil); w.Code != http.StatusBadRequest {
		t.Errorf("the customer of another business = %d", w.Code)
	}
	body, path := object{"input": s.input(0)}, s.base+"/invoices/preview"
	if w := f.do(request{method: http.MethodPost, path: path, body: body, cookies: s.cookies}); w.Code != http.StatusForbidden {
		t.Errorf("without an origin = %d", w.Code)
	}
	if w := f.do(request{method: http.MethodPost, path: path, body: body, cookies: s.cookies, origin: appURL, csrf: "x"}); w.Code != http.StatusForbidden {
		t.Errorf("with a wrong token = %d", w.Code)
	}
}

// The proxies in front of the API take a response head of 4 KiB by default, as ingress-nginx does.
func TestThePreviewHeadersFitAProxy(t *testing.T) {
	t.Parallel()
	const proxyBuffer = 4 << 10
	f := newFixture(t)
	s := f.person(ada).shop()
	input := s.input(0)
	line := input["lines"].([]object)[0] //nolint:forcetypeassert,errcheck // input sets it.
	// One digit more would not fit the column of the PDF, so no preview has longer headers.
	line["unit_price_cents"], line["quantity_thousandths"] = 99_999_999, 1000
	input["lines"] = slices.Repeat([]object{line}, 200)
	w := s.preview("invoices", input, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("preview = %d %.300s", w.Code, w.Body)
	}
	var head bytes.Buffer
	if err := w.Result().Header.Write(&head); err != nil {
		t.Fatal(err)
	}
	size := head.Len() + len("HTTP/1.1 200 OK\r\nDate: Mon, 02 Jan 2006 15:04:05 GMT\r\n\r\n")
	t.Logf("%d bytes", size)
	if got := strings.Count(w.Header().Get("Solobill-Line-Net-Cents"), ","); got != 199 || size > proxyBuffer {
		t.Errorf("%d separators in %d bytes, at most %d", got, size, proxyBuffer)
	}
}

// One preview renders at a time, whoever asks, and an issue does not wait for it. A preview that its
// reader gave up frees its place.
func TestPreviewsLeaveRoomToIssue(t *testing.T) {
	t.Parallel()
	f, r := previewFixture(t)
	s, other := f.person(ada).shop(), f.person(bob).shop()
	draft := s.draft(0)
	entered := make(chan struct{}, 2)
	r.hold(func(ctx context.Context) error {
		entered <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	})
	ctx, giveUp := context.WithCancel(t.Context())
	defer giveUp()
	ask := func(ctx context.Context, by shop) *httptest.ResponseRecorder {
		data, err := json.Marshal(object{"input": by.input(0)})
		if err != nil {
			t.Error(err)
		}
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, appURL+by.base+"/invoices/preview", bytes.NewReader(data))
		req.Header.Set("Origin", appURL)
		req.Header.Set("Content-Type", "application/json")
		by.sign(req)
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, req)
		return w
	}
	first, second := make(chan *httptest.ResponseRecorder, 1), make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- ask(ctx, s) }()
	<-entered

	// The person has one running, in whatever business and on whatever route.
	if w := s.do(http.MethodPost, s.base+"/quotes/preview", object{"input": s.quoteInput()}); w.Code != http.StatusTooManyRequests ||
		w.Header().Get("Retry-After") != "1" || problemCode(w) != "rate_limited" {
		t.Errorf("a second preview = %d %q %s", w.Code, w.Header().Get("Retry-After"), w.Body)
	}
	if issued := s.issue(draft); issued.Number == "" {
		t.Error("no number while a preview renders")
	}
	r.hold(nil)
	go func() { second <- ask(t.Context(), other) }()
	select {
	case w := <-second:
		t.Errorf("two previews at once: %d", w.Code)
	case <-time.After(300 * time.Millisecond):
	}
	giveUp()
	if w := <-first; w.Code != 499 {
		t.Errorf("a preview that was given up = %d", w.Code)
	}
	if w := <-second; w.Code != http.StatusOK {
		t.Errorf("the next preview = %d %s", w.Code, w.Body)
	}
	if w := s.preview("invoices", s.input(0), nil); w.Code != http.StatusOK {
		t.Errorf("after giving up = %d %s", w.Code, w.Body)
	}

	// A renderer that fails frees the place too.
	for _, failure := range []error{pdf.ErrBusy, pdf.ErrUnavailable} {
		r.hold(func(context.Context) error { return failure })
		if w := s.preview("invoices", s.input(0), nil); w.Code != http.StatusServiceUnavailable {
			t.Errorf("%v = %d", failure, w.Code)
		}
	}
	r.hold(nil)
	s.previewed("invoices", s.input(0), nil)
}

func TestTheIntroductionOfADraft(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := f.person(ada).shop()
	for kind, input := range map[string]object{"invoices": s.input(0), "quotes": s.quoteInput()} {
		type saved struct {
			ID           uuid.UUID `json:"id"`
			Revision     int64     `json:"revision"`
			Introduction *string   `json:"introduction"`
		}
		doc := call[saved](s.person, http.MethodPost, s.base+"/"+kind, input, http.StatusCreated)
		path := s.base + "/" + kind + "/" + doc.ID.String()
		for _, step := range []struct {
			send any
			want string
		}{{nil, ""}, {"Hallo", "Hallo"}, {nil, "Hallo"}, {"", ""}, {nil, ""}} {
			delete(input, "introduction")
			if step.send != nil {
				input["introduction"] = step.send
			}
			input["revision"] = doc.Revision
			doc = call[saved](s.person, http.MethodPut, path, input, http.StatusOK)
			if doc.Introduction == nil || *doc.Introduction != step.want {
				t.Errorf("%s: sent %v, got %v, want %q", kind, step.send, doc.Introduction, step.want)
			}
		}
	}
}
