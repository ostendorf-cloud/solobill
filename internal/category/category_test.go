// SPDX-License-Identifier: Elastic-2.0

package category_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/solobill/internal/category"
)

func TestTheSet(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	account := regexp.MustCompile(`^(\d{4})?$`)
	for _, c := range category.All() {
		if seen[c.Key] {
			t.Errorf("%s is there twice", c.Key)
		}
		seen[c.Key] = true
		if !account.MatchString(c.SKR03) || !account.MatchString(c.SKR04) {
			t.Errorf("%s: account numbers %q and %q", c.Key, c.SKR03, c.SKR04)
		}
		if found, ok := category.Find(c.Key); !ok || found != c {
			t.Errorf("Find(%s) = %v, %v", c.Key, found, ok)
		}
	}
	if _, ok := category.Find("unknown"); ok {
		t.Error("found an unknown key")
	}
}

// The database takes exactly the categories that can be booked.
func TestBookableKeysAreTheOnesOfTheDatabase(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("../db/migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	// The newest migration with a check of the category says what the table takes.
	check := regexp.MustCompile(`CHECK \(category IN \(([^)]*)\)`)
	var taken []string
	for _, file := range files {
		data, err := os.ReadFile(file) //nolint:gosec // A file of the repository.
		if err != nil {
			t.Fatal(err)
		}
		if found := check.FindSubmatch(data); found != nil {
			taken = nil
			for _, key := range regexp.MustCompile(`'([a-z_]+)'`).FindAllSubmatch(found[1], -1) {
				taken = append(taken, string(key[1]))
			}
		}
	}
	var bookable []string
	for _, c := range category.All() {
		if c.Kind != category.Derived && c.Kind != category.Depreciation && c.Kind != category.Manual {
			bookable = append(bookable, c.Key)
		}
	}
	slices.Sort(taken)
	slices.Sort(bookable)
	if diff := cmp.Diff(taken, bookable); diff != "" {
		t.Errorf("categories (-database +code):\n%s", diff)
	}
}
