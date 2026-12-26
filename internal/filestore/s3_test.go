// SPDX-License-Identifier: Elastic-2.0

package filestore_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/filestore"
)

const secretKey = "s3-secret-that-must-not-show" //nolint:gosec // Made up.

type version struct {
	body        []byte
	mode, until string
	header      http.Header
}

// fakeS3 answers the calls the adapter makes, for one bucket. Its fields say how it misbehaves.
type fakeS3 struct {
	mu       sync.Mutex
	objects  map[string][]version
	requests []string

	noVersioning, noObjectLock, noVersionID bool
	// forget drops the lock headers, as a store that does not know them would.
	forget bool
	// shorten answers with an earlier date than the one that was asked for.
	shorten bool
}

func (f *fakeS3) fail(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<Error><Code>%s</Code><Message>%s</Message></Error>", code, code)
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	q := r.URL.Query()
	switch {
	case bucket != "files" || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 "):
		f.fail(w, http.StatusForbidden, "AccessDenied")
	case q.Has("versioning"):
		status := "<Status>Enabled</Status>"
		if f.noVersioning {
			status = ""
		}
		_, _ = fmt.Fprintf(w, "<VersioningConfiguration>%s</VersioningConfiguration>", status)
	case q.Has("object-lock"):
		if f.noObjectLock {
			f.fail(w, http.StatusNotFound, "ObjectLockConfigurationNotFoundError")
			return
		}
		_, _ = io.WriteString(w, "<ObjectLockConfiguration><ObjectLockEnabled>Enabled</ObjectLockEnabled></ObjectLockConfiguration>")
	case r.Method == http.MethodPut:
		f.put(w, r, key)
	default:
		f.read(w, r, key)
	}
}

func (f *fakeS3) put(w http.ResponseWriter, r *http.Request, key string) {
	body, err := io.ReadAll(r.Body)
	sum := sha256.Sum256(body)
	if err != nil || r.Header.Get("X-Amz-Checksum-Sha256") != base64.StdEncoding.EncodeToString(sum[:]) {
		f.fail(w, http.StatusBadRequest, "BadDigest")
		return
	}
	v := version{body: body, header: r.Header.Clone()}
	if !f.forget {
		v.mode, v.until = r.Header.Get("X-Amz-Object-Lock-Mode"), r.Header.Get("X-Amz-Object-Lock-Retain-Until-Date")
	}
	f.objects[key] = append(f.objects[key], v)
	if !f.noVersionID {
		w.Header().Set("X-Amz-Version-Id", strconv.Itoa(len(f.objects[key])))
	}
}

func (f *fakeS3) read(w http.ResponseWriter, r *http.Request, key string) {
	n, err := strconv.Atoi(r.URL.Query().Get("versionId"))
	if err != nil || n < 1 || n > len(f.objects[key]) {
		f.fail(w, http.StatusNotFound, "NoSuchVersion")
		return
	}
	v := f.objects[key][n-1]
	if r.URL.Query().Has("retention") {
		if v.mode == "" {
			f.fail(w, http.StatusNotFound, "NoSuchObjectLockConfiguration")
			return
		}
		until := v.until
		if f.shorten {
			until = "2027-01-01T00:00:00Z"
		}
		_, _ = fmt.Fprintf(w, "<Retention><Mode>%s</Mode><RetainUntilDate>%s</RetainUntilDate></Retention>", v.mode, until)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Length", strconv.Itoa(len(v.body)))
	w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
	w.Header().Set("Etag", `"0"`)
	if r.Method == http.MethodGet {
		_, _ = w.Write(v.body)
	}
}

func s3(t *testing.T, fake *fakeS3, mode filestore.Lock) *filestore.S3 {
	t.Helper()
	fake.objects = map[string][]version{}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	store, err := filestore.NewS3(filestore.S3Options{
		Endpoint: server.URL, Region: "us-east-1", Bucket: "files", AccessKey: "access", SecretKey: secretKey, Mode: mode,
	})
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestS3Put(t *testing.T) {
	t.Parallel()
	for mode, header := range map[filestore.Lock]string{filestore.LockGovernance: "GOVERNANCE", filestore.LockCompliance: "COMPLIANCE"} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()
			fake := &fakeS3{}
			store := s3(t, fake, mode)
			body := []byte("%PDF-1.7 receipt")
			got, err := store.Put(t.Context(), object("business/file", body))
			if err != nil {
				t.Fatal(err)
			}
			if got.Version != "1" || got.Lock != mode || store.Lock() != mode {
				t.Errorf("stored %+v", got)
			}
			sent := fake.objects["business/file"][0]
			sum := sha256.Sum256(body)
			for name, want := range map[string]string{
				"X-Amz-Object-Lock-Mode":              header,
				"X-Amz-Object-Lock-Retain-Until-Date": "2034-12-31T23:00:00Z",
				"X-Amz-Checksum-Sha256":               base64.StdEncoding.EncodeToString(sum[:]),
				"Content-Type":                        "application/pdf",
				"X-Amz-Content-Sha256":                "UNSIGNED-PAYLOAD",
			} {
				if have := sent.header.Get(name); have != want {
					t.Errorf("%s = %q, want %q", name, have, want)
				}
			}
			if !bytes.Equal(sent.body, body) {
				t.Errorf("sent %q", sent.body)
			}
			if want := []string{"PUT /files/business/file", "GET /files/business/file"}; strings.Join(fake.requests, ",") != strings.Join(want, ",") {
				t.Errorf("requests %v", fake.requests)
			}
		})
	}
}

func TestS3PutRefusesWithoutAConfirmedLock(t *testing.T) {
	t.Parallel()
	for name, fake := range map[string]*fakeS3{
		"no version":     {noVersionID: true},
		"no lock":        {forget: true},
		"an earlier end": {shorten: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := s3(t, fake, filestore.LockGovernance).Put(t.Context(), object("business/file", []byte("x")))
			if err == nil {
				t.Fatal("the upload counted")
			}
			if strings.Contains(err.Error(), secretKey) {
				t.Errorf("the secret is in %v", err)
			}
		})
	}
}

// A stored version stays the one that is read, also after the key is written again.
func TestS3GetReadsTheRecordedVersion(t *testing.T) {
	t.Parallel()
	store := s3(t, &fakeS3{}, filestore.LockGovernance)
	first, err := store.Put(t.Context(), object("business/file", []byte("first")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put(t.Context(), object("business/file", []byte("second"))); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(t.Context(), "business/file", first.Version)
	if err != nil || string(got) != "first" {
		t.Errorf("Get = %q, %v", got, err)
	}
	if _, err := store.Get(t.Context(), "business/file", "9"); !errors.Is(err, filestore.ErrNotFound) {
		t.Errorf("a missing version: %v", err)
	}
}

func TestS3Check(t *testing.T) {
	t.Parallel()
	for want, fake := range map[filestore.State]*fakeS3{
		filestore.Ready:        {},
		filestore.NoVersioning: {noVersioning: true},
		filestore.NoObjectLock: {noObjectLock: true},
	} {
		if got := s3(t, fake, filestore.LockGovernance).Check(t.Context()); got != want {
			t.Errorf("Check = %s, want %s", got, want)
		}
	}
	gone, err := filestore.NewS3(filestore.S3Options{
		Endpoint: "http://127.0.0.1:1", Region: "us-east-1", Bucket: "files", AccessKey: "access", SecretKey: secretKey,
		Mode: filestore.LockGovernance,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := gone.Check(t.Context()); got != filestore.Unreachable {
		t.Errorf("Check = %s", got)
	}
	_, err = gone.Put(t.Context(), object("business/file", []byte("x")))
	if err == nil || strings.Contains(err.Error(), secretKey) {
		t.Errorf("Put without a store: %v", err)
	}
}
