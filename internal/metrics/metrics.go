// SPDX-License-Identifier: Elastic-2.0

// Package metrics counts what happens to the business of the service. No label holds data of a
// customer or of a business.
package metrics

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/metric"
)

// Metrics are the counters.
type Metrics struct {
	issued metric.Int64Counter
}

// New registers the counters. They start at zero, so a rate is right from the first event.
func New(ctx context.Context, provider metric.MeterProvider) (*Metrics, error) {
	meter := provider.Meter("github.com/ostendorf-cloud/solobill")
	issued, err := meter.Int64Counter("solobill_invoices_issued", metric.WithDescription("Invoices issued."))
	if err != nil {
		return nil, fmt.Errorf("register the counter of issued invoices: %w", err)
	}
	issued.Add(ctx, 0)
	return &Metrics{issued: issued}, nil
}

// InvoiceIssued counts one issued invoice.
func (m *Metrics) InvoiceIssued(ctx context.Context) { m.issued.Add(ctx, 1) }
