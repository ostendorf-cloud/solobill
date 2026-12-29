// SPDX-License-Identifier: Elastic-2.0

package dataimport_test

import (
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/ostendorf-cloud/solobill/internal/category"
	"github.com/ostendorf-cloud/solobill/internal/dataimport"
)

// The guide names the columns of every table and every category key, in both languages.
func TestTheGuideNamesTheFormat(t *testing.T) {
	t.Parallel()
	columns := regexp.MustCompile("(?m)^(?:Columns|Spalten): `([^`]+)`$")
	keys := regexp.MustCompile("(?m)^\\| `([a-z0-9_]+)` \\|")
	want := []string{}
	for _, t := range dataimport.Tables {
		want = append(want, strings.Join(t.Columns, ";"))
	}
	categories := []string{}
	for _, c := range category.All() {
		if c.Kind == category.Income || c.Kind == category.Expense || c.Kind == category.Asset {
			categories = append(categories, c.Key)
		}
	}
	slices.Sort(categories)
	for _, path := range []string{
		"02.guides/17.import-earlier-years.md", "de/02.guides/17.import-earlier-years.md",
	} {
		page, err := fs.ReadFile(os.DirFS("../../docs"), path)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, m := range columns.FindAllStringSubmatch(string(page), -1) {
			got = append(got, m[1])
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("columns in %s (-want +got):\n%s", path, diff)
		}
		got = []string{}
		for _, m := range keys.FindAllStringSubmatch(string(page), -1) {
			got = append(got, m[1])
		}
		slices.Sort(got)
		if diff := cmp.Diff(categories, got); diff != "" {
			t.Errorf("category keys in %s (-want +got):\n%s", path, diff)
		}
	}
}

func TestImportGuideLimits(t *testing.T) {
	t.Parallel()
	for _, guide := range []struct {
		prefix, entries, rows, unpacked string
		locale                          language.Tag
	}{
		{"", "entries", "rows", "unpacked", language.AmericanEnglish},
		{"de/", "Einträge", "Zeilen", "entpackt", language.German},
	} {
		path := guide.prefix + "02.guides/17.import-earlier-years.md"
		page, err := fs.ReadFile(os.DirFS("../../docs"), path)
		if err != nil {
			t.Fatal(err)
		}
		printer := message.NewPrinter(guide.locale)
		for _, limit := range []string{
			printer.Sprintf("%d %s", dataimport.MaxEntries, guide.entries),
			printer.Sprintf("%d %s", dataimport.MaxTableRows, guide.rows),
			fmt.Sprintf("%g MiB,", float64(dataimport.MaxArchiveSize)/(1<<20)),
			fmt.Sprintf("%g MiB %s", float64(dataimport.MaxUnpackedSize)/(1<<20), guide.unpacked),
			fmt.Sprintf("%g MiB.", float64(dataimport.MaxTableSize)/(1<<20)),
		} {
			if !strings.Contains(string(page), " "+limit) {
				t.Errorf("%s: missing limit %q", path, limit)
			}
		}
	}
}
