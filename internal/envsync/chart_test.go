// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package envsync

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

var (
	// chartTypst is the typst path the chart hands the API as PDF_TYPST_BINARY.
	chartTypst = regexp.MustCompile(`(?m)^\s+typstBinary: (\S+)$`)
	// chartImageRepo is an image repository default of the chart.
	chartImageRepo = regexp.MustCompile(`(?m)^\s+repository: (ghcr\.io/ostendorf-cloud/solobill\S*)$`)
)

// TestChartTypstMatchesImage fails when the chart hands the API another
// typst path than the one the api stage of the Dockerfile installs.
func TestChartTypstMatchesImage(t *testing.T) {
	t.Parallel()

	values, err := os.ReadFile("../../charts/solobill/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := chartTypst.FindAllStringSubmatch(string(values), -1)
	if len(m) != 1 {
		t.Fatalf("charts/solobill/values.yaml must have exactly one 'typstBinary: <path>' line, got %q", m)
	}
	api := findStage(t, readStages(t), "api")
	if !strings.Contains(api.body, "COPY --from=typst /out/typst "+m[0][1]+"\n") {
		t.Errorf("the chart sets PDF_TYPST_BINARY to %s, but the api stage installs typst elsewhere", m[0][1])
	}
}

// TestChartImagesMatchPublish fails when the chart's image repositories are
// not the ones publish.yaml pushes, ghcr.io/<owner>/solobill-<image>.
func TestChartImagesMatchPublish(t *testing.T) {
	t.Parallel()

	values, err := os.ReadFile("../../charts/solobill/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range chartImageRepo.FindAllStringSubmatch(string(values), -1) {
		got = append(got, m[1])
	}
	want := []string{"ghcr.io/ostendorf-cloud/solobill-api", "ghcr.io/ostendorf-cloud/solobill-frontend"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("charts/solobill/values.yaml image repositories = %q, want %q in that order", got, want)
	}

	publish, err := os.ReadFile("../../.github/workflows/publish.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(publish), "IMAGE: ghcr.io/${{ github.repository_owner }}/solobill-${{ matrix.image }}") {
		t.Error("publish.yaml does not push ghcr.io/<owner>/solobill-<image>")
	}
}

// TestSiteChartImageMatchesPublish fails when the site chart runs another
// image than the site-frontend one publish.yaml pushes, or when publish.yaml
// does not package and push the site chart next to the app's.
func TestSiteChartImageMatchesPublish(t *testing.T) {
	t.Parallel()

	values, err := os.ReadFile("../../charts/solobill-site/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range chartImageRepo.FindAllStringSubmatch(string(values), -1) {
		got = append(got, m[1])
	}
	want := []string{"ghcr.io/ostendorf-cloud/solobill-site-frontend"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("charts/solobill-site/values.yaml image repositories = %q, want %q", got, want)
	}

	publish, err := os.ReadFile("../../.github/workflows/publish.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"helm package charts/solobill-site",
		`helm push "solobill-site-${VERSION}.tgz" oci://ghcr.io/ostendorf-cloud/charts`,
	} {
		if !strings.Contains(string(publish), line) {
			t.Errorf("publish.yaml does not contain %q", line)
		}
	}
}

// TestChartsAreVersionedByReleaseMe fails when release-me.yaml leaves the
// version or the appVersion of one chart unstamped: a chart left at its old
// version would publish under the old tag.
func TestChartsAreVersionedByReleaseMe(t *testing.T) {
	t.Parallel()

	releaseMe, err := os.ReadFile("../../release-me.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, chart := range []string{"charts/solobill/Chart.yaml", "charts/solobill-site/Chart.yaml"} {
		for _, entry := range []string{
			"- path: " + chart + "\n    updater: helm\n",
			"- path: " + chart + "\n    updater: yaml\n    key: appVersion\n",
		} {
			if !strings.Contains(string(releaseMe), entry) {
				t.Errorf("release-me.yaml does not contain the entry %q", entry)
			}
		}
	}
}
