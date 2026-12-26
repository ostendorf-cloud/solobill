// SPDX-License-Identifier: Elastic-2.0

package filestore_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/filestore"
)

func object(key string, body []byte) filestore.Object {
	sum := sha256.Sum256(body)
	return filestore.Object{
		Key: key, Body: body, ContentType: filestore.TypePDF, SHA256: sum[:],
		RetainUntil: filestore.RetainUntil(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)),
	}
}

func TestRetainUntil(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ now, want string }{
		"in the year": {"2026-06-15T12:00:00Z", "2034-12-31T23:00:00Z"},
		// 23:30 UTC on the last day of 2026 is already 2027 in Germany.
		"the last evening": {"2026-12-31T22:59:59Z", "2034-12-31T23:00:00Z"},
		"the new year":     {"2026-12-31T23:00:00Z", "2035-12-31T23:00:00Z"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			now, err := time.Parse(time.RFC3339, tt.now)
			if err != nil {
				t.Fatal(err)
			}
			if got := filestore.RetainUntil(now).UTC().Format(time.RFC3339); got != tt.want {
				t.Errorf("RetainUntil(%s) = %s, want %s", tt.now, got, tt.want)
			}
		})
	}
}

func TestDetectType(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ content, want string }{
		"pdf":                  {"%PDF-1.7\n", filestore.TypePDF},
		"png":                  {"\x89PNG\r\n\x1a\nrest", filestore.TypePNG},
		"jpeg":                 {"\xff\xd8\xff\xe0", filestore.TypeJPEG},
		"xml":                  {`<?xml version="1.0"?><a/>`, filestore.TypeXML},
		"xml with a mark":      {"\xef\xbb\xbf<?xml version=\"1.0\"?>", filestore.TypeXML},
		"xml after space":      {" \r\n\t<?xml version=\"1.0\"?>", filestore.TypeXML},
		"xml in little endian": {"\xff\xfe<\x00?\x00x\x00m\x00l\x00", filestore.TypeXML},
		"xml in big endian":    {"\xfe\xff\x00<\x00?\x00x\x00m\x00l", filestore.TypeXML},
		"html":                 {"<html>", ""},
		"text":                 {"invoice.pdf", ""},
		"empty":                {"", ""},
		"a program":            {"MZ\x90\x00", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok := filestore.DetectType([]byte(tt.content))
			if got != tt.want || ok != (tt.want != "") {
				t.Errorf("DetectType = %q, %v, want %q", got, ok, tt.want)
			}
		})
	}
}

func TestFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := filestore.NewFolder(dir)
	body := []byte("%PDF-1.7 receipt")
	got, err := store.Put(t.Context(), object("business/file", body))
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(filestore.Stored{Lock: filestore.LockNone}, got); diff != "" {
		t.Errorf("stored (-want +got):\n%s", diff)
	}
	read, err := store.Get(t.Context(), "business/file", "")
	if err != nil || !bytes.Equal(read.Body, body) || read.Version != "" {
		t.Errorf("Get = %+v, %v", read, err)
	}
	if _, err := store.Retain(t.Context(), "business/file", "1", filestore.LockGovernance, time.Now()); err == nil {
		t.Error("a folder locked a file")
	}
	if _, err := store.Put(t.Context(), object("business/file", []byte("other"))); err == nil {
		t.Error("an existing name was taken again")
	}
	left, err := os.ReadDir(filepath.Join(dir, "business"))
	if err != nil || len(left) != 1 {
		t.Errorf("in the folder: %v, %v", left, err)
	}
	if _, err := store.Get(t.Context(), "business/none", ""); !errors.Is(err, filestore.ErrNotFound) {
		t.Errorf("a missing file: %v", err)
	}
	if _, err := store.Put(t.Context(), object("../outside", body)); err == nil {
		t.Error("a key left the folder")
	}
	if store.Check(t.Context()) != filestore.Ready || filestore.NewFolder(filepath.Join(dir, "none")).Check(t.Context()) != filestore.Unreachable {
		t.Error("wrong state of the folder")
	}
}

// checked is a store whose state is set by the test.
type checked struct {
	filestore.Folder
	state filestore.State
	calls int
}

func (c *checked) Check(context.Context) filestore.State {
	c.calls++
	return c.state
}

func TestMonitor(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	store := &checked{state: filestore.Ready}
	m := filestore.NewMonitor(store, slog.New(slog.NewJSONHandler(&log, nil)), func() time.Time { return now })
	want := func(state filestore.State, calls, warnings int) {
		t.Helper()
		if got := m.State(t.Context()); got != state || store.calls != calls || strings.Count(log.String(), `"level":"WARN"`) != warnings {
			t.Errorf("state %s after %d checks, want %s after %d:\n%s", got, store.calls, state, calls, log.String())
		}
	}
	want(filestore.Ready, 1, 0)
	store.state = filestore.Unreachable
	now = now.Add(59 * time.Second)
	want(filestore.Ready, 1, 0)
	now = now.Add(time.Second)
	want(filestore.Unreachable, 2, 1)
	now = now.Add(time.Minute)
	want(filestore.Unreachable, 3, 1)
	store.state = filestore.Ready
	now = now.Add(time.Minute)
	want(filestore.Ready, 4, 2)

	none := filestore.NewMonitor(nil, slog.New(slog.DiscardHandler), nil)
	if none.State(t.Context()) != filestore.NotConfigured || none.Lock() != filestore.LockNone {
		t.Error("a missing store is not reported")
	}
}
