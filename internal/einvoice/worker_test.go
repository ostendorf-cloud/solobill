// SPDX-License-Identifier: Elastic-2.0

package einvoice_test

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/einvoice"
)

// objectStreamBomb is a PDF whose list of attachments names many objects of one object stream with
// a long header, which the library reads again for each.
func objectStreamBomb(named, entries int) []byte {
	const first = 10
	var header strings.Builder
	for i := range entries {
		fmt.Fprintf(&header, "%d 0 ", first+i)
	}
	pdf := newBombPDF()
	var names strings.Builder
	for i := range named {
		fmt.Fprintf(&names, "(n%d) %d 0 R ", i, first+i)
	}
	pdf.object(1, "<</Type/Catalog/Names<</EmbeddedFiles<</Names["+names.String()+"]>>>>>>")
	pdf.objectStream(2, entries, header.String(), "<</Type/Filespec>>")
	for i := range named {
		pdf.compressed[first+i] = [2]int{2, i}
	}
	return pdf.finish(3)
}

// memoryBomb is a PDF whose list of attachments names one object in each of many object streams,
// each within the limit of a stream, all of which the library keeps.
func memoryBomb(streams int) []byte {
	pdf := newBombPDF()
	first := streams + 3
	var names strings.Builder
	for i := range streams {
		fmt.Fprintf(&names, "(n%d) %d 0 R ", i, first+i)
	}
	pdf.object(1, "<</Type/Catalog/Names<</EmbeddedFiles<</Names["+names.String()+"]>>>>>>")
	padding := strings.Repeat(" ", einvoice.MaxXMLSize-100)
	for i := range streams {
		pdf.objectStream(2+i, 1, fmt.Sprintf("%d 0 ", first+i), "<<>>"+padding)
		pdf.compressed[first+i] = [2]int{2 + i, 0}
	}
	return pdf.finish(streams + 2)
}

// recoveryBomb is a PDF without a cross-reference table, so the library resolves every object it
// finds, and each one opens a string that runs to the end of the file.
func recoveryBomb(objects int) []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n")
	for i := range objects {
		fmt.Fprintf(&out, "%d 0 obj (\n", i+1)
	}
	return out.Bytes()
}

// bombPDF builds a PDF with object streams and a cross-reference stream.
type bombPDF struct {
	out        bytes.Buffer
	offsets    map[int]int
	compressed map[int][2]int
}

func newBombPDF() *bombPDF {
	p := &bombPDF{offsets: map[int]int{}, compressed: map[int][2]int{}}
	p.out.WriteString("%PDF-1.7\n")
	return p
}

func (p *bombPDF) object(number int, value string) {
	p.offsets[number] = p.out.Len()
	fmt.Fprintf(&p.out, "%d 0 obj\n%s\nendobj\n", number, value)
}

func (p *bombPDF) objectStream(number, entries int, header, body string) {
	stream := deflate([]byte(header + body))
	p.object(number, fmt.Sprintf("<</Type/ObjStm/N %d/First %d/Filter/FlateDecode/Length %d>>\nstream\n%s\nendstream",
		entries, len(header), len(stream), stream))
}

// finish appends the cross-reference stream as the object of the number.
func (p *bombPDF) finish(number int) []byte {
	xref := p.out.Len()
	p.offsets[number] = xref
	size := number + 1
	for n := range p.compressed {
		size = max(size, n+1)
	}
	var rows []byte
	for n := range size {
		var kind byte
		var a, b int
		if offset, ok := p.offsets[n]; ok {
			kind, a = 1, offset
		} else if at, ok := p.compressed[n]; ok {
			kind, a, b = 2, at[0], at[1]
		}
		rows = append(rows, kind)
		rows = binary.BigEndian.AppendUint32(rows, uint32(a)) //nolint:gosec // Small numbers.
		rows = binary.BigEndian.AppendUint32(rows, uint32(b)) //nolint:gosec // Small numbers.
	}
	p.object(number, fmt.Sprintf("<</Type/XRef/Size %d/Root 1 0 R/W[1 4 4]/Length %d>>\nstream\n%s\nendstream",
		size, len(rows), rows))
	fmt.Fprintf(&p.out, "startxref\n%d\n%%%%EOF\n", xref)
	return p.out.Bytes()
}

func deflate(content []byte) []byte {
	var compressed bytes.Buffer
	w, _ := zlib.NewWriterLevel(&compressed, zlib.BestSpeed) // The level is one of zlib.
	_, _ = w.Write(content)                                  // A buffer takes every write.
	_ = w.Close()
	return compressed.Bytes()
}

// A crafted PDF that keeps the library busy for minutes is given up at the deadline.
func TestReadGivesUpOnACostlyPDF(t *testing.T) {
	quick := einvoice.NewReader(einvoice.Options{Timeout: time.Second})
	for name, content := range map[string][]byte{
		"an object stream": objectStreamBomb(5_000, 400_000),
		"a recovery":       recoveryBomb(40_000),
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			got, err := quick.Read(t.Context(), content)
			if err != nil || got.State != einvoice.StateUnreadable {
				t.Errorf("state = %q, err = %v", got.State, err)
			}
			took := time.Since(start)
			t.Logf("%d bytes, %s", len(content), took)
			if took > 5*time.Second {
				t.Errorf("took %s", took)
			}
		})
	}
}

// The process ends itself long before the deadline when the streams of a PDF add up to more
// memory than it may hold. Read without that limit, the file would be one without an e-invoice.
func TestReadGivesUpOnAPDFThatTakesMuchMemory(t *testing.T) {
	patient := einvoice.NewReader(einvoice.Options{Timeout: time.Minute})
	got, err := patient.Read(t.Context(), memoryBomb(80))
	if err != nil || got.State != einvoice.StateUnreadable {
		t.Errorf("state = %q, err = %v", got.State, err)
	}
}

// A read ends with its caller, and only so many run at once.
func TestReadEndsWithItsContextAndItsSlots(t *testing.T) {
	for _, review := range []bool{false, true} {
		t.Run(fmt.Sprintf("review=%t", review), func(t *testing.T) { checkWorkerSlots(t, review) })
	}
}

func checkWorkerSlots(t *testing.T, review bool) {
	t.Helper()
	one := einvoice.NewReader(einvoice.Options{Timeout: time.Minute, MaxConcurrent: 1, MaxWait: 50 * time.Millisecond})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		read := one.Read
		if review {
			read = one.ReviewPDF
		}
		_, err := read(ctx, objectStreamBomb(5_000, 400_000))
		done <- err
	}()
	// Once the first read holds the only slot, another one finds none.
	var err error
	for !errors.Is(err, einvoice.ErrBusy) {
		time.Sleep(10 * time.Millisecond)
		_, err = one.Read(t.Context(), []byte("\x89PNG"))
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the read went on after its context ended")
	}
}

// The parser takes time that grows with the square of the digits of a number, so a file with a very
// long one is given up at the deadline, also as XML that no PDF surrounds.
func TestReadGivesUpOnAVeryLongNumber(t *testing.T) {
	before, after, found := strings.Cut(written(t), "<ram:BilledQuantity")
	_, rest, closed := strings.Cut(after, "</ram:BilledQuantity>")
	if !found || !closed {
		t.Fatal("the sample has no quantity")
	}
	xml := []byte(before + `<ram:BilledQuantity unitCode="C62">` + strings.Repeat("9", 4_500_000) + "</ram:BilledQuantity>" + rest)
	quick := einvoice.NewReader(einvoice.Options{Timeout: time.Second})
	for name, content := range map[string][]byte{"XML": xml, "a compressed PDF": pdfWith(t, xml)} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			got, err := quick.Read(t.Context(), content)
			if err != nil || got.State != einvoice.StateUnreadable {
				t.Errorf("state = %q, err = %v", got.State, err)
			}
			took := time.Since(start)
			t.Logf("%d bytes, %s", len(content), took)
			if took > 5*time.Second {
				t.Errorf("took %s", took)
			}
		})
	}
}
