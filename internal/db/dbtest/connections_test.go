// SPDX-License-Identifier: Elastic-2.0

package dbtest

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestTheServerAllowsManyConnections(t *testing.T) {
	t.Parallel()
	if os.Getenv(urlVariable) != "" {
		t.Skip("a server from outside keeps its settings")
	}
	ctx := t.Context()

	conn, err := pgx.Connect(ctx, New(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var got string
	if err := conn.QueryRow(ctx, "SHOW max_connections").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != maxConnections {
		t.Errorf("max_connections = %s, want %s", got, maxConnections)
	}
}
