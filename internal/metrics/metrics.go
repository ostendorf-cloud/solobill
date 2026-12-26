// SPDX-License-Identifier: Elastic-2.0

// Package metrics counts what happens to the business of the service. No label holds data of a
// customer or of a business.
package metrics

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// bankSyncResults are the values of the label result of the syncs of the bank connection.
var bankSyncResults = []string{
	"succeeded", "consent_expired", "consent_revoked", "consent_renewed", "bank_rate_limited", "bank_unavailable",
	"bank_data_unreadable", "application_unreadable", "internal",
}

// Metrics are the counters.
type Metrics struct {
	issued metric.Int64Counter
	syncs  metric.Int64Counter
}

// New registers the counters. They start at zero, so a rate is right from the first event.
func New(ctx context.Context, provider metric.MeterProvider) (*Metrics, error) {
	meter := provider.Meter("github.com/ostendorf-cloud/solobill")
	issued, err := meter.Int64Counter("solobill_invoices_issued", metric.WithDescription("Invoices issued."))
	if err != nil {
		return nil, fmt.Errorf("register the counter of issued invoices: %w", err)
	}
	issued.Add(ctx, 0)
	syncs, err := meter.Int64Counter("solobill_bank_syncs", metric.WithDescription("Syncs of the bank connection by result."))
	if err != nil {
		return nil, fmt.Errorf("register the counter of bank syncs: %w", err)
	}
	for _, result := range bankSyncResults {
		syncs.Add(ctx, 0, resultOf(result))
	}
	return &Metrics{issued: issued, syncs: syncs}, nil
}

// InvoiceIssued counts one issued invoice.
func (m *Metrics) InvoiceIssued(ctx context.Context) { m.issued.Add(ctx, 1) }

func resultOf(result string) metric.MeasurementOption {
	return metric.WithAttributes(attribute.String("result", result))
}

// BankSync counts one finished sync. result is succeeded or an error code.
func (m *Metrics) BankSync(ctx context.Context, result string) { m.syncs.Add(ctx, 1, resultOf(result)) }
