// SPDX-License-Identifier: Elastic-2.0

package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
)

// attachmentFile is the name Factur-X and ZUGFeRD give the XML inside the PDF.
const attachmentFile = "factur-x.xml"

// attaches reports whether the PDF of the payload holds the XML of a ZUGFeRD invoice. A draft has
// none, and no template before document-v4 can hold one.
func attaches(p docpayload.FrozenPayloadV3, draft bool, version string) bool {
	return !draft && (version == templateV4 || version == templateV5 || version == templateV7 || version == templateV8) && p.EInvoice.Has(docpayload.ProfileZUGFeRD)
}

// errStructure is a PDF that does not have the structure the metadata step knows. No PDF without
// the metadata of its attachment ever leaves this package.
var errStructure = errors.New("pdf: unexpected structure for the Factur-X metadata")

// The Factur-X properties of the attachment, and the description of their schema that PDF/A asks
// for, as an item of the list that Typst writes.
const (
	facturXNamespace = "urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#"

	facturXSchema = `<rdf:li rdf:parseType="Resource">` +
		`<pdfaSchema:schema>Factur-X PDFA Extension Schema</pdfaSchema:schema>` +
		`<pdfaSchema:namespaceURI>` + facturXNamespace + `</pdfaSchema:namespaceURI>` +
		`<pdfaSchema:prefix>fx</pdfaSchema:prefix>` +
		`<pdfaSchema:property><rdf:Seq>` +
		facturXDocumentFileName + facturXDocumentType + facturXVersion + facturXLevel +
		`</rdf:Seq></pdfaSchema:property></rdf:li>`

	facturXDocumentFileName = `<rdf:li rdf:parseType="Resource"><pdfaProperty:name>DocumentFileName</pdfaProperty:name>` +
		`<pdfaProperty:valueType>Text</pdfaProperty:valueType><pdfaProperty:category>external</pdfaProperty:category>` +
		`<pdfaProperty:description>name of the embedded XML invoice file</pdfaProperty:description></rdf:li>`
	facturXDocumentType = `<rdf:li rdf:parseType="Resource"><pdfaProperty:name>DocumentType</pdfaProperty:name>` +
		`<pdfaProperty:valueType>Text</pdfaProperty:valueType><pdfaProperty:category>external</pdfaProperty:category>` +
		`<pdfaProperty:description>INVOICE</pdfaProperty:description></rdf:li>`
	facturXVersion = `<rdf:li rdf:parseType="Resource"><pdfaProperty:name>Version</pdfaProperty:name>` +
		`<pdfaProperty:valueType>Text</pdfaProperty:valueType><pdfaProperty:category>external</pdfaProperty:category>` +
		`<pdfaProperty:description>version of the XML schema</pdfaProperty:description></rdf:li>`
	facturXLevel = `<rdf:li rdf:parseType="Resource"><pdfaProperty:name>ConformanceLevel</pdfaProperty:name>` +
		`<pdfaProperty:valueType>Text</pdfaProperty:valueType><pdfaProperty:category>external</pdfaProperty:category>` +
		`<pdfaProperty:description>conformance level of the embedded XML invoice</pdfaProperty:description></rdf:li>`

	facturXProperties = `<rdf:Description rdf:about="" xmlns:fx="` + facturXNamespace + `">` +
		`<fx:DocumentType>INVOICE</fx:DocumentType>` +
		`<fx:DocumentFileName>` + attachmentFile + `</fx:DocumentFileName>` +
		`<fx:Version>1.0</fx:Version>` +
		`<fx:ConformanceLevel>EN 16931</fx:ConformanceLevel>` +
		`</rdf:Description>`
)

var (
	startXref   = regexp.MustCompile(`startxref\s+(\d+)\s+%%EOF\s*$`)
	trailerDict = regexp.MustCompile(`(?s)trailer\s*<<(.*)>>\s*startxref`)
	rootRef     = regexp.MustCompile(`/Root\s+(\d+)\s+0\s+R`)
	trailerSize = regexp.MustCompile(`/Size\s+(\d+)`)
	trailerKeys = regexp.MustCompile(`(?s)/(Info\s+\d+\s+0\s+R|ID\s*\[[^\]]*\])`)
	metadataRef = regexp.MustCompile(`/Metadata\s+(\d+)\s+0\s+R`)
	lengthEntry = regexp.MustCompile(`/Length\s+\d+`)
	schemaBag   = regexp.MustCompile(`<pdfaExtension:schemas>\s*<rdf:Bag>`)
)

// object returns the dictionary and, for a stream, what follows it of the indirect object number
// of a PDF, without "obj" and "endobj".
func object(pdf []byte, number int) ([]byte, error) {
	head := regexp.MustCompile(`(?m)^` + strconv.Itoa(number) + ` 0 obj\b`)
	at := head.FindAllIndex(pdf, -1)
	if len(at) != 1 {
		return nil, fmt.Errorf("%w: %d objects %d", errStructure, len(at), number)
	}
	body := pdf[at[0][1]:]
	end := bytes.Index(body, []byte("endobj"))
	if end < 0 {
		return nil, fmt.Errorf("%w: object %d has no end", errStructure, number)
	}
	return body[:end], nil
}

// addFacturX returns the PDF with the metadata that names its attachment as the XML of a Factur-X
// invoice, which Typst cannot write. It appends an incremental update that replaces the XMP stream,
// so no byte of the PDF changes.
func addFacturX(pdf []byte) ([]byte, error) {
	last := startXref.FindSubmatch(pdf)
	trailer := trailerDict.FindSubmatch(pdf)
	if last == nil || trailer == nil {
		return nil, fmt.Errorf("%w: no classic trailer", errStructure)
	}
	root := rootRef.FindSubmatch(trailer[1])
	size := trailerSize.FindSubmatch(trailer[1])
	if root == nil || size == nil {
		return nil, fmt.Errorf("%w: no root in the trailer", errStructure)
	}
	number, err := strconv.Atoi(string(root[1]))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errStructure, err)
	}
	catalog, err := object(pdf, number)
	if err != nil {
		return nil, err
	}
	ref := metadataRef.FindSubmatch(catalog)
	if ref == nil {
		return nil, fmt.Errorf("%w: the catalog has no metadata", errStructure)
	}
	if number, err = strconv.Atoi(string(ref[1])); err != nil {
		return nil, fmt.Errorf("%w: %w", errStructure, err)
	}
	metadata, err := object(pdf, number)
	if err != nil {
		return nil, err
	}
	dict, rest, ok := bytes.Cut(metadata, []byte("stream"))
	end := bytes.LastIndex(rest, []byte("endstream"))
	if !ok || end < 0 || bytes.Contains(dict, []byte("/Filter")) {
		return nil, fmt.Errorf("%w: the metadata is no uncompressed stream", errStructure)
	}
	xmp := bytes.TrimLeft(rest[:end], "\r\n")
	xmp = bytes.TrimRight(xmp, "\r\n")
	xmp, err = addProperties(xmp)
	if err != nil {
		return nil, err
	}
	dict = lengthEntry.ReplaceAll(bytes.TrimSpace(dict), []byte("/Length "+strconv.Itoa(len(xmp))))

	var out bytes.Buffer
	out.Write(pdf)
	if !bytes.HasSuffix(pdf, []byte("\n")) {
		out.WriteByte('\n')
	}
	offset := out.Len()
	fmt.Fprintf(&out, "%d 0 obj\n%s\nstream\n", number, dict)
	out.Write(xmp)
	out.WriteString("\nendstream\nendobj\n")
	xref := out.Len()
	// The entry of object 0 and the one of the replaced object, each 20 bytes.
	fmt.Fprintf(&out, "xref\n0 1\n0000000000 65535 f\r\n%d 1\n%010d 00000 n\r\n", number, offset)
	out.WriteString("trailer\n<<\n/Size " + string(size[1]) + "\n/Root " + string(root[1]) + " 0 R\n")
	for _, key := range trailerKeys.FindAll(trailer[1], -1) {
		out.Write(key)
		out.WriteByte('\n')
	}
	fmt.Fprintf(&out, "/Prev %s\n>>\nstartxref\n%d\n%%%%EOF\n", last[1], xref)
	return out.Bytes(), nil
}

// addProperties adds the schema to the list of schemas that the XMP already has, and the
// properties after it.
func addProperties(xmp []byte) ([]byte, error) {
	bag := schemaBag.FindIndex(xmp)
	end := bytes.LastIndex(xmp, []byte("</rdf:RDF>"))
	if bag == nil || end < bag[1] || bytes.Contains(xmp, []byte(facturXNamespace)) {
		return nil, fmt.Errorf("%w: unexpected XMP", errStructure)
	}
	out := make([]byte, 0, len(xmp)+len(facturXSchema)+len(facturXProperties))
	out = append(out, xmp[:bag[1]]...)
	out = append(out, facturXSchema...)
	out = append(out, xmp[bag[1]:end]...)
	out = append(out, facturXProperties...)
	return append(out, xmp[end:]...), nil
}
