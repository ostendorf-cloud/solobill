// SPDX-License-Identifier: Elastic-2.0

package dataimport

import (
	"archive/zip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/problem"
	"github.com/ostendorf-cloud/solobill/internal/receipt"
)

// Limits for PDF review and ZIP import. Split a larger stock across uploads.
const (
	MaxReviewPDFs     = 40
	MaxReviewPartSize = 1 << 20
	MaxReviewLists    = 2
	MaxArchiveSize    = 90 << 20
	MaxEntries        = 2000
	MaxUnpackedSize   = 400 << 20
	MaxTableSize      = 5 << 20
	MaxTableRows      = 10_000
	// MaxOriginalsSize is what the originals of the new invoices add up to. Each invoice stores
	// its own copy, also of a file that others name, and no imported document can be removed.
	MaxOriginalsSize = MaxUnpackedSize
)

// maxDirectory is how much of a ZIP is read to list its entries. Every entry is held in memory
// before they can be counted, and the count at the end of a ZIP is what its sender wrote. The
// list of MaxEntries entries is far smaller.
const maxDirectory = 4 << 20

var errDirectory = errors.New("the list of entries is too large")

// budgetReader fails once more than left bytes were read, until it is lifted.
type budgetReader struct {
	r      io.ReaderAt
	left   int64
	lifted bool
}

func (b *budgetReader) ReadAt(p []byte, off int64) (int, error) {
	if !b.lifted {
		if int64(len(p)) > b.left {
			return 0, errDirectory
		}
		b.left -= int64(len(p))
	}
	return b.r.ReadAt(p, off)
}

// entry is one file of the archive. Its size and hash are those of the bytes as they unpack.
type entry struct {
	name string
	file *zip.File
	size int64
	sum  [sha256.Size]byte
	used bool
	// examined says that contentType is known, which is empty for a type no file may have.
	examined    bool
	contentType string
}

// detect reads an entry at its first use and keeps what it is, also when that is refused: many
// rows may name the same file.
func (e *entry) detect() (string, error) {
	if !e.examined {
		content, err := e.read(receipt.MaxSize)
		if err != nil {
			return "", err
		}
		e.contentType, _ = filestore.DetectType(content)
		e.examined = true
	}
	return e.contentType, nil
}

// read returns the bytes of an entry of at most limit.
func (e *entry) read(limit int64) ([]byte, error) {
	if e.size > limit {
		return nil, fmt.Errorf("%s has %d bytes, at most %d are read", e.name, e.size, limit)
	}
	r, err := e.file.Open()
	if err != nil {
		return nil, fmt.Errorf("open an entry: %w", err)
	}
	defer func() { _ = r.Close() }()
	content, err := io.ReadAll(io.LimitReader(r, e.size+1))
	if err != nil {
		return nil, fmt.Errorf("read an entry: %w", err)
	}
	return content, nil
}

// ReviewedArchive keeps explicit customer selections separate from ZIP references.
type ReviewedArchive struct {
	io.Reader
	SelectedCustomers map[string]bool
}

// archive is an uploaded ZIP. It lies in a temporary file, so it is not held in memory, and no name
// in it ever becomes a path on the disk.
type archive struct {
	size              int64
	selectedCustomers map[string]bool
	sum               []byte
	temp              *os.File
	// files are the files by their name in NFC: macOS writes NFD.
	files map[string]*entry
	names []string
	// folder is the folder of the tables, empty for the root, else with a slash at its end.
	folder string
}

func unreadable(detail string) error {
	p := problem.New(http.StatusBadRequest, problem.ImportUnreadable, "The file cannot be read as an import")
	p.Detail = detail
	return p
}

func tooLarge() error {
	return problem.New(http.StatusRequestEntityTooLarge, problem.TooLarge, "The request is too large")
}

func (a *archive) close() {
	_ = a.temp.Close()
	_ = os.Remove(a.temp.Name())
}

// LimitedWriter refuses overflow before it reaches temporary storage.
type LimitedWriter struct {
	Writer    io.Writer
	Remaining int64
}

func (w *LimitedWriter) Write(b []byte) (int, error) {
	if int64(len(b)) > w.Remaining {
		return 0, tooLarge()
	}
	n, err := w.Writer.Write(b)
	w.Remaining -= int64(n)
	return n, err
}

func stage(upload io.Reader) (_ *archive, err error) {
	temp, err := os.CreateTemp("", "solobill-import-*.zip")
	if err != nil {
		return nil, fmt.Errorf("make a temporary file: %w", err)
	}
	a := &archive{temp: temp, files: map[string]*entry{}}
	if reviewed, ok := upload.(ReviewedArchive); ok {
		a.selectedCustomers = reviewed.SelectedCustomers
	}
	defer func() {
		if err != nil {
			a.close()
		}
	}()
	hash := sha256.New()
	size, err := io.Copy(&LimitedWriter{Writer: io.MultiWriter(temp, hash), Remaining: MaxArchiveSize}, io.LimitReader(upload, MaxArchiveSize+1))
	var maxBytes *http.MaxBytesError
	var refusal *problem.Error
	if errors.As(err, &maxBytes) || errors.As(err, &refusal) {
		return nil, tooLarge()
	}
	if err != nil {
		return nil, unreadable("the upload broke off")
	}
	a.sum = hash.Sum(nil)
	a.size = size
	return a, nil
}

func (a *archive) inspect() error {
	directory := &budgetReader{r: a.temp, left: maxDirectory}
	z, err := zip.NewReader(directory, a.size)
	if errors.Is(err, errDirectory) {
		return unreadable(errDirectory.Error())
	}
	if err != nil {
		return unreadable("not a ZIP file")
	}
	// The entries are unpacked through the same reader, within their own limits.
	directory.lifted = true
	if len(z.File) > MaxEntries {
		return unreadable(fmt.Sprintf("more than %d entries", MaxEntries))
	}
	unpacked := int64(0)
	for _, f := range z.File {
		name := norm.NFC.String(f.Name)
		if strings.HasSuffix(name, "/") || ignored(name) {
			continue
		}
		if a.files[name] != nil {
			return unreadable("two entries have the same name")
		}
		e := &entry{name: name, file: f}
		if e.size, err = measure(f, MaxUnpackedSize-unpacked, &e.sum); err != nil {
			return err
		}
		unpacked += e.size
		a.files[name] = e
		a.names = append(a.names, name)
	}
	return a.findFolder()
}

func ignored(name string) bool {
	return strings.HasPrefix(name, "__MACOSX/") || strings.Contains(name, "/__MACOSX/") || path.Base(name) == ".DS_Store"
}

// measure unpacks an entry and returns its size and hash.
func measure(f *zip.File, limit int64, sum *[sha256.Size]byte) (int64, error) {
	r, err := f.Open()
	if err != nil {
		return 0, unreadable("an entry cannot be unpacked")
	}
	defer func() { _ = r.Close() }()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(r, limit+1))
	if n > limit {
		return 0, unreadable(fmt.Sprintf("more than %d MiB unpacked", MaxUnpackedSize>>20))
	}
	if err != nil {
		return 0, unreadable("an entry cannot be unpacked")
	}
	hash.Sum(sum[:0])
	return n, nil
}

func isTable(name string) bool { return strings.EqualFold(path.Ext(name), ".csv") }

// findFolder takes the one folder of the CSV files: the root or a single folder.
func (a *archive) findFolder() error {
	found := false
	for _, name := range a.names {
		if !isTable(name) {
			continue
		}
		folder, _ := path.Split(name)
		if found && folder != a.folder {
			return unreadable("the tables lie in more than one folder")
		}
		a.folder, found = folder, true
	}
	if !found {
		return unreadable("no table")
	}
	if strings.Count(a.folder, "/") > 1 {
		return unreadable("the tables lie deeper than one folder")
	}
	return nil
}

// find returns the file a column names, relative to the folder of the tables.
func (a *archive) find(name string) *entry {
	name = strings.TrimPrefix(norm.NFC.String(strings.ReplaceAll(name, `\`, "/")), "./")
	return a.files[a.folder+name]
}
