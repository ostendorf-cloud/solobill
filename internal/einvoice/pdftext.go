// SPDX-License-Identifier: Elastic-2.0

package einvoice

import (
	"bytes"
	"context"
	"strings"
	"unicode/utf8"

	pdf "github.com/speedata/pdfdisassembler"
	"github.com/speedata/pdfdisassembler/contentstream"
)

// ReviewPDF reads embedded XML and simple text operators under the same worker limits.
func (r *Reader) ReviewPDF(ctx context.Context, content []byte) (Received, error) {
	release, err := r.acquire(ctx)
	if err != nil {
		return Received{}, err
	}
	defer release()
	return r.inWorker(ctx, content, true)
}

func pdfText(content []byte) (string, bool) {
	r, err := pdf.Open(bytes.NewReader(content), pdf.WithMaxStreamSize(MaxXMLSize))
	if err != nil {
		return "", false
	}
	defer func() { _ = r.Close() }()
	n, err := r.PageCount()
	if err != nil || n < 1 {
		return "", false
	}
	var text strings.Builder
	for i := range min(n, 8) {
		page, err := r.Page(i)
		if err != nil {
			return "", false
		}
		data, err := page.Content()
		if err != nil || len(data) > MaxXMLSize {
			continue
		}
		for op, err := range contentstream.New(data).All() {
			if err != nil {
				break
			}
			switch op.Operator {
			case "Tj", "TJ", "'", "\"":
				for _, arg := range op.Operands {
					parts := arg.Array
					if parts == nil {
						parts = []contentstream.Operand{arg}
					}
					for _, part := range parts {
						if text.Len()+len(part.Bytes) > 65535 {
							return text.String(), true
						}
						if utf8.Valid(part.Bytes) && !bytes.ContainsRune(part.Bytes, 0) {
							text.Write(part.Bytes)
						}
					}
				}
				if text.Len() >= 65535 {
					return text.String(), true
				}
				text.WriteByte('\n')
			}
		}
	}
	return text.String(), true
}
