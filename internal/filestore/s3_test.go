// SPDX-License-Identifier: Elastic-2.0

package filestore_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/xml"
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
	// missingStatus and missingCode answer a read of a version that is not there, by default 404
	// NoSuchVersion.
	missingStatus int
	missingCode   string
	// late is how many reads miss an object that was just stored, as on a server that has no copy yet.
	late int
	// broken answers every read with 500.
	broken bool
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
	case r.Method == http.MethodPut && q.Has("retention"):
		f.putRetention(w, r, key)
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

func (f *fakeS3) putRetention(w http.ResponseWriter, r *http.Request, key string) {
	var retention struct {
		Mode            string
		RetainUntilDate string
	}
	n, err := strconv.Atoi(r.URL.Query().Get("versionId"))
	if err != nil || n < 1 || n > len(f.objects[key]) || r.Header.Get("X-Amz-Bypass-Governance-Retention") != "" {
		f.fail(w, http.StatusForbidden, "AccessDenied")
		return
	}
	if err := xml.NewDecoder(r.Body).Decode(&retention); err != nil {
		f.fail(w, http.StatusBadRequest, "MalformedXML")
		return
	}
	if !f.forget {
		f.objects[key][n-1].mode, f.objects[key][n-1].until = retention.Mode, retention.RetainUntilDate
	}
}

func (f *fakeS3) read(w http.ResponseWriter, r *http.Request, key string) {
	if f.broken {
		f.fail(w, http.StatusInternalServerError, "InternalError")
		return
	}
	if f.late > 0 {
		f.late--
		f.fail(w, http.StatusNotFound, "NoSuchKey")
		return
	}
	n, err := strconv.Atoi(r.URL.Query().Get("versionId"))
	switch {
	// Without a version ID the latest object of the key is read.
	case !r.URL.Query().Has("versionId") && len(f.objects[key]) > 0:
		n = len(f.objects[key])
	case !r.URL.Query().Has("versionId"):
		f.fail(w, http.StatusNotFound, "NoSuchKey")
		return
	case err != nil || n < 1 || n > len(f.objects[key]):
		status, code := f.missingStatus, f.missingCode
		if status == 0 {
			status, code = http.StatusNotFound, "NoSuchVersion"
		}
		f.fail(w, status, code)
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
	w.Header().Set("X-Amz-Version-Id", strconv.Itoa(n))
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

func TestS3PutWaitsForTheCopyOfAnotherServer(t *testing.T) {
	t.Parallel()
	fake := &fakeS3{late: 3}
	got, err := s3(t, fake, filestore.LockGovernance).Put(t.Context(), object("business/file", []byte("x")))
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "1" || len(fake.objects["business/file"]) != 1 || len(fake.requests) != 5 {
		t.Errorf("stored %+v with %v", got, fake.requests)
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
	if err != nil || string(got.Body) != "first" || got.Version != first.Version {
		t.Errorf("Get = %+v, %v", got, err)
	}
}

func TestS3GetReadsByKeyWhenTheVersionIsGone(t *testing.T) {
	t.Parallel()
	for name, fake := range map[string]*fakeS3{
		"no such version":    {},
		"no list permission": {missingStatus: http.StatusForbidden, missingCode: "AccessDenied"},
		"a foreign format":   {missingStatus: http.StatusBadRequest, missingCode: "InvalidArgument"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := s3(t, fake, filestore.LockGovernance)
			for _, body := range []string{"first", "latest"} {
				if _, err := store.Put(t.Context(), object("business/file", []byte(body))); err != nil {
					t.Fatal(err)
				}
			}
			got, err := store.Get(t.Context(), "business/file", "from-another-bucket")
			if err != nil || string(got.Body) != "latest" || got.Version != "2" {
				t.Errorf("Get = %+v, %v", got, err)
			}
		})
	}
}

func TestS3GetWithoutAFile(t *testing.T) {
	t.Parallel()
	for name, fake := range map[string]*fakeS3{
		"no such version":    {},
		"no list permission": {missingStatus: http.StatusForbidden, missingCode: "AccessDenied"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := s3(t, fake, filestore.LockGovernance).Get(t.Context(), "business/none", "1")
			if !errors.Is(err, filestore.ErrNotFound) {
				t.Errorf("Get: %v", err)
			}
		})
	}
	t.Run("a broken store", func(t *testing.T) {
		t.Parallel()
		fake := &fakeS3{broken: true}
		_, err := s3(t, fake, filestore.LockGovernance).Get(t.Context(), "business/file", "1")
		if err == nil || errors.Is(err, filestore.ErrNotFound) {
			t.Errorf("Get: %v", err)
		}
		if len(fake.requests) != 1 {
			t.Errorf("requests %v", fake.requests)
		}
	})
}

func TestS3Retain(t *testing.T) {
	t.Parallel()
	until := time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC)
	const asked, later, earlier = "2035-01-01T00:00:00Z", "2040-01-01T00:00:00Z", "2030-01-01T00:00:00Z"
	for _, tt := range []struct {
		name               string
		mode, until        string
		lock               filestore.Lock
		changed            bool
		wantMode, wantDate string
	}{
		{"unlocked", "", "", filestore.LockGovernance, true, "GOVERNANCE", asked},
		{"unlocked, compliance", "", "", filestore.LockCompliance, true, "COMPLIANCE", asked},
		{"long enough", "GOVERNANCE", asked, filestore.LockGovernance, false, "GOVERNANCE", asked},
		{"stronger and longer", "COMPLIANCE", later, filestore.LockGovernance, false, "COMPLIANCE", later},
		{"shorter", "GOVERNANCE", earlier, filestore.LockGovernance, true, "GOVERNANCE", asked},
		{"weaker and longer", "GOVERNANCE", later, filestore.LockCompliance, true, "COMPLIANCE", later},
		{"stronger and shorter", "COMPLIANCE", earlier, filestore.LockGovernance, true, "COMPLIANCE", asked},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeS3{}
			store := s3(t, fake, filestore.LockGovernance)
			fake.objects["business/file"] = []version{{body: []byte("x"), mode: tt.mode, until: tt.until}}
			changed, err := store.Retain(t.Context(), "business/file", "1", tt.lock, until)
			if err != nil || changed != tt.changed {
				t.Fatalf("Retain = %v, %v", changed, err)
			}
			if got := fake.objects["business/file"][0]; got.mode != tt.wantMode || got.until != tt.wantDate {
				t.Errorf("locked %s until %s", got.mode, got.until)
			}
		})
	}
}

func TestS3RetainRefuses(t *testing.T) {
	t.Parallel()
	until := time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name    string
		fake    *fakeS3
		version string
		lock    filestore.Lock
	}{
		{"the store forgets the lock", &fakeS3{forget: true}, "1", filestore.LockGovernance},
		{"the store shortens the lock", &fakeS3{shorten: true}, "1", filestore.LockGovernance},
		{"no version", &fakeS3{}, "", filestore.LockGovernance},
		{"no lock", &fakeS3{}, "1", filestore.LockNone},
		{"the lock cannot be read", &fakeS3{broken: true}, "1", filestore.LockGovernance},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := s3(t, tt.fake, filestore.LockGovernance)
			tt.fake.objects["business/file"] = []version{{body: []byte("x")}}
			changed, err := store.Retain(t.Context(), "business/file", tt.version, tt.lock, until)
			if err == nil || changed {
				t.Errorf("Retain = %v, %v", changed, err)
			}
		})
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
