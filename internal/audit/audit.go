// SPDX-License-Identifier: Elastic-2.0

// Package audit records every write of a business, in the transaction of the write.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

// Event is one write.
type Event struct {
	Business, Actor uuid.UUID
	// Action is "entity.verb", for example "invoice.issued".
	Action, Entity string
	EntityID       uuid.UUID
	// Changes is what the event records. The events of a business hold its changed fields with
	// their new values, among them its address, email, phone, IBAN and footer text. The events of
	// a customer and of a draft hold no address and no free text: "fields" names what changed.
	Changes map[string]any
}

// Changed returns the entries of after that differ from before.
func Changed(before, after map[string]any) map[string]any {
	out := map[string]any{}
	for name, value := range after {
		if !reflect.DeepEqual(before[name], value) {
			out[name] = value
		}
	}
	return out
}

// Names returns the names of the fields that differ between before and after, in order.
func Names(before, after map[string]any) []string {
	names := slices.AppendSeq([]string{}, maps.Keys(Changed(before, after)))
	slices.Sort(names)
	return names
}

// Record adds the event. q runs in a transaction of the business.
func Record(ctx context.Context, q *sqlcgen.Queries, e Event) error {
	changes := e.Changes
	if changes == nil {
		changes = map[string]any{}
	}
	data, err := json.Marshal(changes)
	if err != nil {
		return fmt.Errorf("encode the changes: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("make an id: %w", err)
	}
	err = q.InsertAuditEvent(ctx, sqlcgen.InsertAuditEventParams{
		ID: id, BusinessID: e.Business, ActorID: e.Actor, Action: e.Action, Entity: e.Entity, EntityID: e.EntityID, Changes: data,
	})
	if err != nil {
		return fmt.Errorf("record %s: %w", e.Action, err)
	}
	return nil
}
