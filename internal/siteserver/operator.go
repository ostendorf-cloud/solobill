// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package siteserver

import (
	"fmt"
	"io/fs"

	"github.com/ostendorf-cloud/govue/operator"
)

// OperatorPlaceholder is the token landing/index.html carries as the content
// of the meta tag named solobill-operator. The server swaps it for the
// operator's JSON in every page of OperatorPages, and landing/src reads the
// tag back. The token sits inside a double quoted attribute, which
// operator.Inject requires.
const OperatorPlaceholder = "__SOLOBILL_OPERATOR__"

// OperatorPages are the prerendered pages that show operator facts: the
// imprint, the privacy notice, the terms and the data processing agreement
// of each language. The home page and the 404 pages show none, so they keep
// the unreplaced token.
var OperatorPages = []string{
	"de/imprint/index.html", "en/imprint/index.html",
	"de/privacy/index.html", "en/privacy/index.html",
	"de/terms/index.html", "en/terms/index.html",
	"de/agreement/index.html", "en/agreement/index.html",
}

// LoadOperator reads the operator facts of the deployment from OPERATOR_NAME
// and its siblings, see govue's operator package. It refuses a missing
// required value and a placeholder, and returns every problem together. The
// error names variables and never a value. A nil getenv reads the process
// environment.
func LoadOperator(getenv func(string) string) (operator.Operator, error) {
	o, err := operator.Load(getenv)
	if err != nil {
		return operator.Operator{}, fmt.Errorf("siteserver: %w", err)
	}

	return o, nil
}

// withOperator returns build with the operator written into OperatorPages. It
// refuses an invalid operator and a page without OperatorPlaceholder, so a
// build that cannot show the operator never starts.
func withOperator(build fs.FS, o operator.Operator) (fs.FS, error) {
	injected, err := o.Inject(build, OperatorPlaceholder, OperatorPages...)
	if err != nil {
		return nil, fmt.Errorf("siteserver: %w", err)
	}

	return injected, nil
}
