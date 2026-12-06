// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package siteserver_test

import (
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/govue/operator"

	"github.com/ostendorf-cloud/solobill/internal/siteserver"
)

// fixtureEnv is the environment of fixtureOperator.
func fixtureEnv() map[string]string {
	return map[string]string{
		operator.EnvName:               "Example Operator GmbH",
		operator.EnvStreet:             "Sample Street 1",
		operator.EnvPostalCode:         "00000",
		operator.EnvCity:               "Sampletown",
		operator.EnvEmail:              "legal@example.com",
		operator.EnvCountry:            "Exampleland",
		operator.EnvPhone:              "+00 000 0000",
		operator.EnvRepresentative:     "Erika Example",
		operator.EnvRegister:           "Sample Court HRB 0",
		operator.EnvVATID:              "XX000000000",
		operator.EnvContentResponsible: "Erika Example",
		operator.EnvDataProtection:     "privacy@example.com",
	}
}

func TestLoadOperator(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		edit func(env map[string]string)
		want error
		// wantVariable is the variable the error names.
		wantVariable string
	}{
		{name: "every variable set", edit: func(map[string]string) {}},
		{
			name: "optional variables unset",
			edit: func(env map[string]string) {
				for _, k := range []string{
					operator.EnvCountry, operator.EnvPhone, operator.EnvRepresentative, operator.EnvRegister,
					operator.EnvVATID, operator.EnvContentResponsible, operator.EnvDataProtection,
				} {
					delete(env, k)
				}
			},
		},
		{
			name:         "name missing",
			edit:         func(env map[string]string) { delete(env, operator.EnvName) },
			want:         operator.ErrRequired,
			wantVariable: operator.EnvName,
		},
		{
			name:         "city blank",
			edit:         func(env map[string]string) { env[operator.EnvCity] = "   " },
			want:         operator.ErrRequired,
			wantVariable: operator.EnvCity,
		},
		{
			name:         "street is a placeholder",
			edit:         func(env map[string]string) { env[operator.EnvStreet] = "[Street]" },
			want:         operator.ErrPlaceholder,
			wantVariable: operator.EnvStreet,
		},
		{
			name:         "email is a stand in word",
			edit:         func(env map[string]string) { env[operator.EnvEmail] = "TODO" },
			want:         operator.ErrPlaceholder,
			wantVariable: operator.EnvEmail,
		},
		{
			name:         "email has no at sign",
			edit:         func(env map[string]string) { env[operator.EnvEmail] = "legal.example.com" },
			want:         operator.ErrInvalidEmail,
			wantVariable: operator.EnvEmail,
		},
		{
			name:         "optional phone is a placeholder",
			edit:         func(env map[string]string) { env[operator.EnvPhone] = "tbd" },
			want:         operator.ErrPlaceholder,
			wantVariable: operator.EnvPhone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			env := fixtureEnv()
			tt.edit(env)

			got, err := siteserver.LoadOperator(func(k string) string { return env[k] })
			if tt.want == nil {
				if err != nil {
					t.Fatalf("LoadOperator() error = %v, want nil", err)
				}
				if got.Name != env[operator.EnvName] {
					t.Errorf("LoadOperator() did not read OPERATOR_NAME")
				}

				return
			}

			if err == nil {
				t.Fatal("LoadOperator() error = nil, want one")
			}
			var fieldErr *operator.FieldError
			if !errors.As(err, &fieldErr) || !errors.Is(err, tt.want) {
				t.Fatalf("LoadOperator() error = %v, want a FieldError wrapping %v", err, tt.want)
			}
			if fieldErr.Variable != tt.wantVariable {
				t.Errorf("LoadOperator() variable = %s, want %s", fieldErr.Variable, tt.wantVariable)
			}
			if !strings.HasPrefix(err.Error(), "siteserver: ") {
				t.Errorf("LoadOperator() error = %q, want the siteserver prefix", err)
			}
			for _, v := range env {
				if v != "" && strings.Contains(err.Error(), v) {
					t.Errorf("LoadOperator() error quotes a value: %q", err)
				}
			}
		})
	}
}

// TestLoadOperatorReportsEveryProblem pins that a deployment learns all its
// mistakes on the first start.
func TestLoadOperatorReportsEveryProblem(t *testing.T) {
	t.Parallel()

	_, err := siteserver.LoadOperator(func(string) string { return "" })
	if err == nil {
		t.Fatal("LoadOperator() error = nil for an empty environment, want one")
	}
	for _, v := range []string{
		operator.EnvName, operator.EnvStreet, operator.EnvPostalCode, operator.EnvCity, operator.EnvEmail,
	} {
		if !strings.Contains(err.Error(), v) {
			t.Errorf("LoadOperator() error = %q, want it to name %s", err, v)
		}
	}
}

// metaContent reads the operator tag of a page the way the landing does.
var metaContent = regexp.MustCompile(`<meta name="solobill-operator" content="([^"]*)"`)

func operatorOfPage(t *testing.T, body string) operator.Operator {
	t.Helper()

	m := metaContent.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("page has no solobill-operator tag: %s", body)
	}
	var got operator.Operator
	if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &got); err != nil {
		t.Fatalf("the tag is not JSON: %v", err)
	}

	return got
}

// TestLegalPagesCarryTheOperator pins that each legal page of each language
// holds the operator, that the token is gone and that the other pages keep it.
func TestLegalPagesCarryTheOperator(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t)
	want := fixtureOperator()

	for _, page := range []string{"imprint", "privacy", "terms", "agreement"} {
		for _, lang := range []string{"de", "en"} {
			path := "/" + lang + "/" + page
			t.Run(path, func(t *testing.T) {
				t.Parallel()

				rec := get(t, h, path, "")
				if rec.Code != http.StatusOK {
					t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
				}
				body := rec.Body.String()
				if strings.Contains(body, siteserver.OperatorPlaceholder) {
					t.Errorf("GET %s still carries the placeholder", path)
				}
				if got := operatorOfPage(t, body); got != want {
					t.Errorf("GET %s operator differs from the fixture", path)
				}
			})
		}
	}

	t.Run("home page keeps the token", func(t *testing.T) {
		t.Parallel()

		if body := get(t, h, "/de/", "").Body.String(); !strings.Contains(body, siteserver.OperatorPlaceholder) {
			t.Error("GET /de/ lost the placeholder, it shows no operator fact and must stay as built")
		}
	})
}

// TestOperatorIsEscaped pins that a value with markup, quotes and an
// ampersand keeps the attribute well formed and reads back unchanged.
func TestOperatorIsEscaped(t *testing.T) {
	t.Parallel()

	op := fixtureOperator()
	op.Name = `Evil "Name" <script>alert(1)</script> & Co`

	s, err := siteserver.New(testConfig(), testBuild(), testLogger(), siteserver.Options{Operator: op})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	body := get(t, s.Handler(), "/en/imprint", "").Body.String()
	if strings.Contains(body, "<script>alert(1)") {
		t.Errorf("the page holds an unescaped script: %s", body)
	}
	if got := operatorOfPage(t, body); got != op {
		t.Error("the operator did not survive the round trip through the tag")
	}
}

// TestNewRefusesAMissingOperator pins the refusal to start: an unset,
// placeholder or invalid operator, and a build whose legal page cannot carry
// one, never reach a served page.
func TestNewRefusesAMissingOperator(t *testing.T) {
	t.Parallel()

	placeholder := fixtureOperator()
	placeholder.City = "[City]"

	untrimmed := fixtureOperator()
	untrimmed.Street = " Sample Street 1"

	tests := []struct {
		name string
		op   operator.Operator
	}{
		{name: "zero operator", op: operator.Operator{}},
		{name: "placeholder value", op: placeholder},
		{name: "value not trimmed", op: untrimmed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := siteserver.New(testConfig(), testBuild(), testLogger(), siteserver.Options{Operator: tt.op})
			if err == nil {
				t.Fatal("New() error = nil, want one")
			}
			if !strings.HasPrefix(err.Error(), "siteserver: ") {
				t.Errorf("New() error = %q, want the siteserver prefix", err)
			}
			if strings.Contains(err.Error(), "Sample Street") || strings.Contains(err.Error(), "[City]") {
				t.Errorf("New() error quotes a value: %q", err)
			}
		})
	}

	t.Run("legal page without the token", func(t *testing.T) {
		t.Parallel()

		build := testBuild()
		build["de/imprint/index.html"].Data = []byte("<html><body>no tag</body></html>")

		if _, err := siteserver.New(testConfig(), build, testLogger(), testOptions()); err == nil {
			t.Error("New() error = nil for an imprint without the placeholder, want one")
		}
	})
}
