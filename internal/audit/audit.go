// SPDX-License-Identifier: Elastic-2.0

// Package audit records every write of a business, in the transaction of the write.
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/solobill/internal/db/sqlcgen"
)

// Event is one write.
type Event struct {
	Business, Actor uuid.UUID
	// Action is "entity.verb", for example "invoice.issued".
	Action, Entity string
	EntityID       uuid.UUID
	// Changes are the changed fields with their new values.
	Changes map[string]any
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
