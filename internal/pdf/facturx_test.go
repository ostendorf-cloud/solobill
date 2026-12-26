// SPDX-License-Identifier: Elastic-2.0

package pdf

import (
	"bytes"
	"errors"
	"testing"

	pdfreader "github.com/speedata/pdfdisassembler"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
)

func attachmentsOf(t *testing.T, content []byte) []string {
	t.Helper()
	r, err := pdfreader.Open(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range r.EmbeddedFiles() {
		names = append(names, f.Name)
	}
	return names
}

func TestZUGFeRDHasItsXMLAndMetadata(t *testing.T) {
	p := loadFixture(t, "invoice-reverse-charge-standard-de")
	r := renderer(t)
	first, err := r.RenderPayload(t.Context(), p, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.RenderPayload(t.Context(), p, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Error("two renders of one payload differ")
	}
	if names := attachmentsOf(t, first); len(names) != 1 || names[0] != attachmentFile {
		t.Errorf("attachments = %v", names)
	}
	reader, err := pdfreader.Open(bytes.NewReader(first))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := reader.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	stream, ok := catalog.Stream("Metadata")
	if !ok {
		t.Fatal("no metadata")
	}
	xmp, err := stream.Content()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<fx:ConformanceLevel>EN 16931</fx:ConformanceLevel>", "<fx:DocumentFileName>factur-x.xml<"} {
		if !bytes.Contains(xmp, []byte(want)) {
			t.Errorf("the metadata lacks %s", want)
		}
	}
	if bytes.Count(xmp, []byte("<pdfaExtension:schemas>")) != 1 {
		t.Error("not one list of schemas")
	}
}

func TestNoAttachment(t *testing.T) {
	zugferd := loadFixture(t, "invoice-reverse-charge-standard-de")
	old := loadFixture(t, "invoice-standard-de")
	for name, tt := range map[string]struct {
		p     docpayload.FrozenPayloadV2
		draft bool
	}{
		"a draft":             {zugferd, true},
		"a version 1 payload": {old, false},
	} {
		t.Run(name, func(t *testing.T) {
			content, err := renderer(t).RenderPayload(t.Context(), tt.p, tt.draft, nil)
			if err != nil {
				t.Fatal(err)
			}
			if names := attachmentsOf(t, content); len(names) != 0 {
				t.Errorf("attachments = %v", names)
			}
		})
	}
}

func TestMetadataStepRefusesAnotherStructure(t *testing.T) {
	plain, err := renderer(t).RenderPayload(t.Context(), loadFixture(t, "invoice-standard-de"), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{
		"no PDF":              []byte("text"),
		"no classic trailer":  []byte("%PDF-1.7\nstartxref\n0\n%%EOF"),
		"compressed metadata": bytes.Replace(plain, []byte("/Type/Metadata"), []byte("/Filter/Metadata"), 1),
		"no metadata":         bytes.Replace(plain, []byte("/Metadata "), []byte("/Metadat_ "), 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := addFacturX(content); !errors.Is(err, errStructure) {
				t.Errorf("error = %v", err)
			}
		})
	}
}
