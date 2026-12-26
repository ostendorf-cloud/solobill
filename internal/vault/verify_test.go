// SPDX-License-Identifier: Elastic-2.0

package vault_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/db/dbtest"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/vault"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

const (
	firm  = "00000000-0000-7000-8000-00000000000a"
	owner = "00000000-0000-7000-8000-000000000001"

	// The files are read in the order of their IDs.
	restored  = "40000000-0000-7000-8000-000000000001"
	changed   = "40000000-0000-7000-8000-000000000002"
	missing   = "40000000-0000-7000-8000-000000000003"
	unlocked  = "40000000-0000-7000-8000-000000000004"
	expired   = "40000000-0000-7000-8000-000000000005"
	refused   = "40000000-0000-7000-8000-000000000006"
	untouched = "40000000-0000-7000-8000-000000000007"
)

var (
	now   = time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	later = time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC)
)

type retained struct {
	Version string
	Lock    filestore.Lock
	Until   time.Time
}

// copied is a store after a restore from a copy: every object has a version of its own.
type copied struct {
	filestore.Folder
	objects map[string]string
	locks   map[string]retained
	// refuse is a key whose lock fails.
	refuse string
}

func (c *copied) Check(context.Context) filestore.State { return filestore.Ready }

func (c *copied) Get(_ context.Context, key, version string) (filestore.Content, error) {
	body, ok := c.objects[key]
	if !ok {
		return filestore.Content{}, filestore.ErrNotFound
	}
	if version != "kept" {
		version = "new"
	}
	return filestore.Content{Body: []byte(body), Version: version}, nil
}

func (c *copied) Retain(_ context.Context, key, version string, lock filestore.Lock, until time.Time) (bool, error) {
	if key == c.refuse {
		return false, errors.New("access denied")
	}
	want := retained{Version: version, Lock: lock, Until: until.UTC()}
	if c.locks[key] == want {
		return false, nil
	}
	c.locks[key] = want
	return true, nil
}

type file struct {
	id, version, recorded, stored, lock string
	until                               time.Time
}

// setUp adds the rows of the files and returns the store that holds their objects.
func setUp(t *testing.T, files []file) (*pgxpool.Pool, *copied) {
	t.Helper()
	database := dbtest.NewMigrated(t)
	conn, err := pgx.Connect(t.Context(), database.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO users (id, email, name) VALUES ($1, 'u@example.com', 'U')", owner)
	exec(`INSERT INTO businesses VALUES ('` + firm + `', 'Firm', '', '', '', '', 'DE', '', '', '', '', '', '', '', '', '', '', 'de-DE', 'RE-{year}{seq:4}')`)
	store := &copied{objects: map[string]string{}, locks: map[string]retained{}}
	for _, f := range files {
		sum := sha256.Sum256([]byte(f.recorded))
		exec(`INSERT INTO files (id, business_id, purpose, object_key, object_version, sha256, size_bytes, content_type,
			original_name, lock_mode, retain_until, uploaded_by)
			VALUES ($1, $2, 'receipt', $3, $4, $5, $6, 'application/pdf', 'a-private-name.pdf', $7, $8, $9)`,
			f.id, firm, firm+"/"+f.id, f.version, sum[:], len(f.recorded), f.lock, f.until, owner)
		if f.stored != "" {
			store.objects[firm+"/"+f.id] = f.stored
		}
	}
	pool, err := db.Connect(t.Context(), database.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, store
}

func TestVerifyAllCountsRestoredFiles(t *testing.T) {
	t.Parallel()
	pool, store := setUp(t, []file{
		{restored, "old", "a receipt", "a receipt", "governance", later},
		{untouched, "kept", "a receipt", "a receipt", "governance", later},
		{unlocked, "", "a receipt", "a receipt", "none", later},
	})
	got, err := vault.VerifyAll(t.Context(), pool, store, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(vault.Report{Files: 3, Restored: 1}, got); diff != "" {
		t.Errorf("report (-want +got):\n%s", diff)
	}
	if len(store.locks) != 0 {
		t.Errorf("verifying locked %v", store.locks)
	}
}

func TestLockAll(t *testing.T) {
	t.Parallel()
	pool, store := setUp(t, []file{
		{restored, "old", "a receipt", "a receipt", "governance", later},
		{changed, "old", "a receipt", "a receipT", "compliance", later},
		{missing, "old", "a receipt", "", "compliance", later},
		{unlocked, "", "a receipt", "a receipt", "none", later},
		{expired, "old", "a receipt", "a receipt", "compliance", now},
		{refused, "old", "a receipt", "a receipt", "governance", later},
		{untouched, "kept", "a receipt", "a receipt", "compliance", later},
	})
	store.refuse = firm + "/" + refused
	var log bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&log, nil))

	got, err := vault.LockAll(t.Context(), pool, store, logger, now)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(vault.LockReport{Files: 7, Locked: 2, Bad: 3}, got); diff != "" {
		t.Errorf("report (-want +got):\n%s", diff)
	}
	want := map[string]retained{
		firm + "/" + restored:  {"new", filestore.LockGovernance, later},
		firm + "/" + untouched: {"kept", filestore.LockCompliance, later},
	}
	if diff := cmp.Diff(want, store.locks); diff != "" {
		t.Errorf("locks (-want +got):\n%s", diff)
	}
	for _, line := range []string{
		`"file_id":"` + changed + `","problem":"changed"`,
		`"file_id":"` + missing + `","problem":"missing"`,
		`"file_id":"` + refused + `","problem":"not_locked","error":"access denied"`,
	} {
		if !strings.Contains(log.String(), line) {
			t.Errorf("no %s in %s", line, log.String())
		}
	}
	if strings.Contains(log.String(), "private-name") {
		t.Errorf("the log names a file: %s", log.String())
	}

	again, err := vault.LockAll(t.Context(), pool, store, logger, now)
	if err != nil {
		t.Fatal(err)
	}
	if again.Locked != 0 {
		t.Errorf("a second run locked %d files", again.Locked)
	}
}

func TestReadRestoredFile(t *testing.T) {
	t.Parallel()
	store := &copied{objects: map[string]string{"right": "a receipt", "wrong": "a receipT"}}
	v := &vault.Vault{Monitor: filestore.NewMonitor(store, slog.New(slog.DiscardHandler), nil), Logger: slog.New(slog.DiscardHandler)}
	sum := sha256.Sum256([]byte("a receipt"))
	f := vault.File{ID: uuid.MustParse(restored), Key: "right", Version: "old", SHA256: sum[:], Size: int64(len("a receipt"))}
	got, err := v.Read(t.Context(), f)
	if err != nil || string(got) != "a receipt" {
		t.Errorf("Read = %q, %v", got, err)
	}
	f.Key = "wrong"
	if _, err := v.Read(t.Context(), f); !errors.Is(err, vault.ErrChanged) {
		t.Errorf("Read of other bytes: %v", err)
	}
}
