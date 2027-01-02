// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/business"
	"github.com/ostendorf-cloud/solobill/internal/invoice"
	"github.com/ostendorf-cloud/solobill/internal/problem"
)

// The live previews of a person, over both routes and every business. One process counts for itself.
const (
	previewsPerSecond = 4
	previewBurst      = 2
	maxPreviewers     = 10_000
)

// previewer is what a person has used. tokens is what was left at the time at.
type previewer struct {
	tokens  float64
	at      time.Time
	running bool
}

func (p previewer) left(now time.Time) float64 {
	return min(previewBurst, p.tokens+now.Sub(p.at).Seconds()*previewsPerSecond)
}

// previewLimiter bounds how often a person starts a preview and lets each run one at a time.
type previewLimiter struct {
	now    func() time.Time
	mu     sync.Mutex
	people map[uuid.UUID]previewer
}

func newPreviewLimiter(now func() time.Time) *previewLimiter {
	return &previewLimiter{now: now, people: map[uuid.UUID]previewer{}}
}

// start takes one preview of the person. The function it returns ends the preview.
func (l *previewLimiter) start(person uuid.UUID) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	p, known := l.people[person]
	if !known {
		if len(l.people) >= maxPreviewers {
			l.forget(now)
		}
		if len(l.people) >= maxPreviewers {
			return nil, previewLimited(time.Second)
		}
		p = previewer{tokens: previewBurst, at: now}
	}
	left := p.left(now)
	if p.running || left < 1 {
		return nil, previewLimited(time.Duration((1 - min(left, 1)) * float64(time.Second) / previewsPerSecond))
	}
	l.people[person] = previewer{tokens: left - 1, at: now, running: true}
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		p := l.people[person]
		p.running = false
		l.people[person] = p
	}, nil
}

// forget drops everyone who has their full number of previews again.
func (l *previewLimiter) forget(now time.Time) {
	for id, p := range l.people {
		if !p.running && p.left(now) >= previewBurst {
			delete(l.people, id)
		}
	}
}

func previewLimited(retry time.Duration) error {
	e := problem.New(http.StatusTooManyRequests, problem.RateLimited, "Too many requests")
	// The header counts in whole seconds, and no RetryAfter leaves it out.
	e.RetryAfter = max(retry, time.Millisecond)
	return e
}

// previewNets is the header Solobill-Line-Net-Cents.
func previewNets(cents []int64) string {
	out := make([]string, len(cents))
	for i, c := range cents {
		out[i] = strconv.FormatInt(c, 10)
	}
	return strings.Join(out, ",")
}

// previewed renders the input of a person within the limits. The strings are the two headers.
func (a *api) previewed(ctx context.Context, s *invoice.Service, businessID uuid.UUID, draftID *uuid.UUID, d invoice.Draft) (content []byte, nets, totals string, err error) {
	done, err := a.limits.previews.start(userFrom(ctx).ID)
	if err != nil {
		return nil, "", "", err
	}
	defer done()
	p, err := s.Preview(ctx, businessID, draftID, d, may(ctx, businessID, business.Member))
	if err != nil {
		return nil, "", "", err
	}
	sums, err := json.Marshal(totalsOf(p.Totals))
	if err != nil {
		return nil, "", "", fmt.Errorf("encode the totals: %w", err)
	}
	return p.Content, previewNets(p.LineNetCents), string(sums), nil
}

var noStore = "no-store"

// PreviewInvoicePdf implements gen.StrictServerInterface.
func (a *api) PreviewInvoicePdf(ctx context.Context, req gen.PreviewInvoicePdfRequestObject) (gen.PreviewInvoicePdfResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	content, nets, totals, err := a.previewed(ctx, a.invoices, req.BusinessId, b.DraftId, draftOf(b.Input))
	if err != nil {
		return nil, err
	}
	return gen.PreviewInvoicePdf200ApplicationpdfResponse{
		Body: bytes.NewReader(content), ContentLength: int64(len(content)),
		Headers: gen.PreviewInvoicePdf200ResponseHeaders{CacheControl: &noStore, SolobillLineNetCents: &nets, SolobillTotals: &totals},
	}, nil
}

// PreviewQuotePdf implements gen.StrictServerInterface.
func (a *api) PreviewQuotePdf(ctx context.Context, req gen.PreviewQuotePdfRequestObject) (gen.PreviewQuotePdfResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	d, err := quoteDraftOf(b.Input, false)
	if err != nil {
		return nil, err
	}
	content, nets, totals, err := a.previewed(ctx, a.quotes, req.BusinessId, b.DraftId, d)
	if err != nil {
		return nil, err
	}
	return gen.PreviewQuotePdf200ApplicationpdfResponse{
		Body: bytes.NewReader(content), ContentLength: int64(len(content)),
		Headers: gen.PreviewQuotePdf200ResponseHeaders{CacheControl: &noStore, SolobillLineNetCents: &nets, SolobillTotals: &totals},
	}, nil
}
