// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"errors"
	"net/url"
	"os"
	"strings"

	"github.com/ostendorf-cloud/solobill/internal/secret"
)

// The lock modes of the object store.
const (
	LockGovernance = "governance"
	LockCompliance = "compliance"
	defaultRegion  = "us-east-1"
)

// Files says where the files are kept: in an S3 store, in a folder, or nowhere.
type Files struct {
	// Endpoint is the address of the S3 store, empty without one.
	Endpoint, Region, Bucket string
	AccessKey, SecretKey     secret.String
	// LockMode is LockGovernance or LockCompliance.
	LockMode string
	// Folder is a folder for development, empty without one.
	Folder string
}

func (r *reader) files() Files {
	f := Files{Endpoint: r.value("OBJECT_STORE_ENDPOINT"), Folder: r.value("FILE_FOLDER")}
	f.LockMode = r.value("OBJECT_STORE_LOCK_MODE")
	switch f.LockMode {
	case "":
		f.LockMode = LockGovernance
	case LockGovernance, LockCompliance:
	default:
		r.fail("OBJECT_STORE_LOCK_MODE", "want %s or %s, got %q", LockGovernance, LockCompliance, f.LockMode)
	}
	if f.Endpoint != "" && f.Folder != "" {
		r.fail("FILE_FOLDER", "set it or %sOBJECT_STORE_ENDPOINT, not both", Prefix)
	}
	if f.Folder != "" {
		if info, err := os.Stat(f.Folder); err != nil || !info.IsDir() {
			r.fail("FILE_FOLDER", "want a folder that exists, got %q", f.Folder)
		}
	}
	if f.Endpoint == "" {
		return f
	}
	u, err := url.Parse(strings.TrimSuffix(f.Endpoint, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil || u.Fragment != "" {
		// The value is not shown: it may hold credentials.
		r.fail("OBJECT_STORE_ENDPOINT", "want an address such as https://s3.example.com, without credentials or a path")
	} else {
		f.Endpoint = u.String()
	}
	if f.Region = r.value("OBJECT_STORE_REGION"); f.Region == "" {
		f.Region = defaultRegion
	}
	f.Bucket = r.required("OBJECT_STORE_BUCKET")
	f.AccessKey, f.SecretKey = r.secret("OBJECT_STORE_ACCESS_KEY"), r.secret("OBJECT_STORE_SECRET_KEY")
	return f
}

// LoadFiles reads the settings of the file store, which `serve`, `verify-files` and `lock-files` need.
// The error holds no secret.
func LoadFiles(getenv Getenv) (Files, error) {
	r := &reader{getenv: getenv}
	f := r.files()
	if err := errors.Join(r.errs...); err != nil {
		return Files{}, err
	}
	return f, nil
}
