// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/config"
)

func loadFiles(env map[string]string) (config.Files, error) {
	return config.LoadFiles(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
}

func storeEnv() map[string]string {
	return map[string]string{ //nolint:gosec // Made up values.
		"SOLOBILL_OBJECT_STORE_ENDPOINT": "http://s3:8333/", "SOLOBILL_OBJECT_STORE_BUCKET": "solobill",
		"SOLOBILL_OBJECT_STORE_ACCESS_KEY": "key-id", "SOLOBILL_OBJECT_STORE_SECRET_KEY": "hunter2",
	}
}

func TestLoadFiles(t *testing.T) {
	t.Parallel()
	got, err := loadFiles(nil)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(config.Files{LockMode: "governance"}, got); diff != "" {
		t.Errorf("without settings (-want +got):\n%s", diff)
	}

	got, err = loadFiles(storeEnv())
	if err != nil {
		t.Fatal(err)
	}
	if got.Endpoint != "http://s3:8333" || got.Region != "us-east-1" || got.SecretKey.Reveal() != "hunter2" || got.LockMode != "governance" {
		t.Errorf("store = %s %s %s", got.Endpoint, got.Region, got.LockMode)
	}
	if printed := fmt.Sprintf("%v %+v", got, got); strings.Contains(printed, "hunter2") {
		t.Errorf("a secret is printed: %s", printed)
	}

	dir := t.TempDir()
	got, err = loadFiles(map[string]string{"SOLOBILL_FILE_FOLDER": dir})
	if err != nil || got.Folder != dir {
		t.Errorf("folder: %q, %v", got.Folder, err)
	}

	file := filepath.Join(dir, "key")
	if err := os.WriteFile(file, []byte("from-a-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := storeEnv()
	delete(env, "SOLOBILL_OBJECT_STORE_SECRET_KEY")
	env["SOLOBILL_OBJECT_STORE_SECRET_KEY_FILE"] = file
	got, err = loadFiles(env)
	if err != nil || got.SecretKey.Reveal() != "from-a-file" {
		t.Errorf("secret from the file: %v", err)
	}
}

func TestLoadFilesRefuses(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		change map[string]string
		want   string
	}{
		"no bucket":      {map[string]string{"SOLOBILL_OBJECT_STORE_BUCKET": ""}, "OBJECT_STORE_BUCKET"},
		"no access key":  {map[string]string{"SOLOBILL_OBJECT_STORE_ACCESS_KEY": ""}, "OBJECT_STORE_ACCESS_KEY"},
		"no secret key":  {map[string]string{"SOLOBILL_OBJECT_STORE_SECRET_KEY": ""}, "OBJECT_STORE_SECRET_KEY"},
		"no scheme":      {map[string]string{"SOLOBILL_OBJECT_STORE_ENDPOINT": "s3:8333"}, "OBJECT_STORE_ENDPOINT"},
		"credentials":    {map[string]string{"SOLOBILL_OBJECT_STORE_ENDPOINT": "https://u:hunter2@s3"}, "OBJECT_STORE_ENDPOINT"}, //nolint:gosec // Made up.
		"a mode":         {map[string]string{"SOLOBILL_OBJECT_STORE_LOCK_MODE": "none"}, "OBJECT_STORE_LOCK_MODE"},
		"both":           {map[string]string{"SOLOBILL_FILE_FOLDER": os.TempDir()}, "FILE_FOLDER"},
		"a missing path": {map[string]string{"SOLOBILL_FILE_FOLDER": "/does/not/exist"}, "FILE_FOLDER"},
	} {
		env := storeEnv()
		maps.Copy(env, tt.change)
		_, err := loadFiles(env)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want an error for %s", name, err, tt.want)
		} else if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: a secret is in %v", name, err)
		}
	}
}
