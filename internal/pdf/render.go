// SPDX-License-Identifier: Elastic-2.0

// Package pdf renders a document's frozen payload into a PDF with Typst.
//
// The renderer formats and never computes: every figure is printed as
// the payload holds it. Rendering is reproducible: the same payload and
// template version give the same PDF bytes, because the template, the
// fonts and the creation timestamp all come from the payload or this
// package, never from the machine.
//
// Every render runs typst compile in its own temporary directory, which
// is also Typst's project root. The directory holds only the template,
// the data file and the bundled fonts. System fonts and Typst's own
// embedded fonts are ignored, packages resolve to empty directories
// inside the root, and the payload reaches Typst only as JSON data,
// never as markup.
package pdf

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
)

// CurrentTemplateVersion is the template a new document is issued
// with. The issuing code freezes it into FrozenPayloadV1.TemplateVersion.
const CurrentTemplateVersion = docpayload.TemplateCurrent

// PDFStandard is the standard Typst enforces: PDF/A-3b, archivable, and
// the base of a later ZUGFeRD file which needs PDF/A-3 attachments.
const PDFStandard = "a-3b"

// Defaults of Options.
const (
	DefaultBinary         = "typst"
	DefaultTimeout        = 30 * time.Second
	DefaultMaxOutputBytes = 10 << 20
	// DefaultMaxConcurrent is how many Typst processes one Renderer runs
	// at once. A render runs with --jobs 1, one CPU, and its memory grows
	// with the document; two keep a small pod responsive while a third
	// request waits.
	DefaultMaxConcurrent = 2
	// DefaultMaxWait is how long a render waits for a free slot. With DefaultTimeout it stays
	// below the write timeout of the server, so a caller who waited still gets an answer.
	DefaultMaxWait = 10 * time.Second
)

// maxStderrBytes bounds what is kept of Typst's diagnostics.
const maxStderrBytes = 8 << 10

//go:embed templates/*.typ fonts/*.ttf fonts/LICENSE
var assets embed.FS

// templates maps every template version ever shipped to its file. A
// version is never removed or changed: a stored payload names it
// forever.
var templates = map[string]string{
	"document-v1": "templates/document-v1.typ",
	"document-v2": "templates/document-v2.typ",
	"document-v3": "templates/document-v3.typ",
	templateV5:    "templates/document-v5.typ",
	templateV6:    "templates/document-v6.typ",
	"document-v4": "templates/document-v4.typ",
}

// Errors of Render.
var (
	// ErrUnknownTemplate is a template version this build does not ship.
	ErrUnknownTemplate = errors.New("pdf: unknown template version")
	// ErrUnavailable is a renderer that cannot run: no Typst binary.
	ErrUnavailable = errors.New("pdf: renderer unavailable")
	// ErrBusy is a render that found no free slot within Options.MaxWait.
	ErrBusy = errors.New("pdf: renderer busy")
	// ErrOutputTooLarge is a PDF larger than Options.MaxOutputBytes.
	ErrOutputTooLarge = errors.New("pdf: output too large")
	// ErrLogo is a logo whose bytes are not the ones the payload names.
	ErrLogo = errors.New("pdf: the logo is not the one of the document")
	// ErrCompile is a Typst run that failed. The wrapped message carries
	// Typst's diagnostics.
	ErrCompile = errors.New("pdf: typst compile failed")
	// ErrTooManyPages is a PDF with more pages than its template
	// version's Limits.Pages. CheckPrintable refuses such a payload
	// before Typst runs; this is the check after it.
	ErrTooManyPages = errors.New("pdf: too many pages")
	// ErrLayoutOverflow is a text the template's overflow check found
	// outside its cell. Render returns it inside an *InvalidPayloadError
	// naming the field. The issuing code refuses the issue on it.
	ErrLayoutOverflow = errors.New("pdf: text does not fit its cell")
)

// overflowMessage is the template's overflow assertion in Typst's
// diagnostics; its group is the field path.
var overflowMessage = regexp.MustCompile(`assertion failed: overflow: ([^\s"]+)`)

// Options configure a Renderer. A zero field takes its default.
type Options struct {
	// Binary is the Typst executable, a path or a name on PATH.
	Binary string
	// Timeout bounds one render, on top of the caller's context.
	Timeout time.Duration
	// MaxOutputBytes bounds the size of one PDF.
	MaxOutputBytes int64
	// TempDir is where the per render directory is created. Empty is
	// os.TempDir.
	TempDir string
	// MaxConcurrent bounds the Typst processes running at once, the two
	// payload checks of an issue included.
	MaxConcurrent int
	// MaxWait bounds how long a render waits for a free slot.
	MaxWait time.Duration
}

// Renderer renders payloads through typst compile. Build it with New.
type Renderer struct {
	opts Options
	// slots holds one token per running Typst process.
	slots chan struct{}
}

// New returns a Renderer with the zero fields of opts set to defaults.
func New(opts Options) *Renderer {
	if opts.Binary == "" {
		opts.Binary = DefaultBinary
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxOutputBytes <= 0 {
		opts.MaxOutputBytes = DefaultMaxOutputBytes
	}
	if opts.MaxConcurrent <= 0 {
		opts.MaxConcurrent = DefaultMaxConcurrent
	}
	if opts.MaxWait <= 0 {
		opts.MaxWait = DefaultMaxWait
	}

	return &Renderer{opts: opts, slots: make(chan struct{}, opts.MaxConcurrent)}
}

// acquire waits for a free render slot, for ctx to end or for Options.MaxWait. The returned
// function frees the slot.
func (r *Renderer) acquire(ctx context.Context) (func(), error) {
	wait := time.NewTimer(r.opts.MaxWait)
	defer wait.Stop()
	select {
	case r.slots <- struct{}{}:
		return func() { <-r.slots }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("pdf: wait for a render slot: %w", ctx.Err())
	case <-wait.C:
		return nil, ErrBusy
	}
}

// Render decodes a stored docpayload.FrozenPayloadV3 and renders it with the template version it
// names. draft prints the watermark and no number. logo is the image the payload names, nil
// without one.
func (r *Renderer) Render(ctx context.Context, payload []byte, draft bool, logo []byte) ([]byte, error) {
	p, err := docpayload.Read(payload)
	if err != nil {
		return nil, fmt.Errorf("pdf: %w", err)
	}

	return r.RenderDocument(ctx, p, draft, logo)
}

// RenderPayload renders a decoded payload.
func (r *Renderer) RenderPayload(ctx context.Context, p docpayload.FrozenPayloadV3, draft bool, logo []byte) ([]byte, error) {
	return r.RenderDocument(ctx, docpayload.FrozenPayloadV4{FrozenPayloadV3: p}, draft, logo)
}

// RenderDocument prints the frozen version with its own template.
func (r *Renderer) RenderDocument(ctx context.Context, p docpayload.FrozenPayloadV4, draft bool, logo []byte) ([]byte, error) {
	src, err := source(p, draft)
	if err != nil {
		return nil, err
	}
	if p.Seller.LogoSHA256 != "" || logo != nil {
		sum := sha256.Sum256(logo)
		if hex.EncodeToString(sum[:]) != p.Seller.LogoSHA256 {
			return nil, ErrLogo
		}
		src.Logo = logo
	}

	return r.compile(ctx, src)
}

// CheckLogo renders a sample document with the logo, so that no logo gets in that Typst cannot
// print as PDF/A.
func (r *Renderer) CheckLogo(ctx context.Context, logo []byte) error {
	sum := sha256.Sum256(logo)
	p := samplePayload()
	p.Seller.LogoSHA256 = hex.EncodeToString(sum[:])
	_, err := r.RenderPayload(ctx, p, false, logo)

	return err
}

// samplePayload is a small invoice that holds made up data only.
func samplePayload() docpayload.FrozenPayloadV3 {
	address := docpayload.Address{Street: "Ring 1", PostalCode: "10115", City: "Berlin", CountryCode: "DE"}

	return docpayload.FromV1(docpayload.FrozenPayloadV1{
		Version: docpayload.Version1, Type: docpayload.TypeInvoice, Language: docpayload.LanguageGerman,
		VATRegime: docpayload.RegimeKleinunternehmer, TemplateVersion: docpayload.TemplateCurrent,
		Currency: docpayload.CurrencyEUR, Number: "RE-20260001", NumberValue: 1, NumberYear: 2026, IssueDate: "2026-01-01",
		Seller:   docpayload.SellerSnapshot{LegalName: "Sample", Address: address, TaxNumber: "1/2/3"},
		Customer: docpayload.CustomerSnapshot{Name: "Sample", Address: address},
		Lines: []docpayload.Line{{
			Position: 1, Description: "Sample", QuantityThousandths: 1000, Unit: "hour",
		}},
		Totals: docpayload.Totals{VAT: []docpayload.VATBucket{{}}},
	})
}

// CheckPayload is called before a payload is frozen, so an issued document can always be rendered
// later. It runs CheckPrintable and then Typst itself, the authority on the layout, and reports
// what cannot be printed by field. Any other failure, such as a missing Typst binary, is an error.
func (r *Renderer) CheckPayload(ctx context.Context, p docpayload.FrozenPayloadV3) (map[string]string, error) {
	return r.CheckDocument(ctx, docpayload.FrozenPayloadV4{FrozenPayloadV3: p})
}

// CheckDocument checks the same content that a later download will print.
func (r *Renderer) CheckDocument(ctx context.Context, p docpayload.FrozenPayloadV4) (map[string]string, error) {
	details, err := checkDetails(CheckPrintable(p.FrozenPayloadV3))
	if details != nil || err != nil {
		return details, err
	}
	// The logo lies outside the flow and was printed once at its upload, so the layout is checked
	// without it: issuing never needs the file store.
	p.Seller.LogoSHA256 = ""
	_, err = r.RenderDocument(ctx, p, false, nil)

	return checkDetails(err)
}

// checkDetails turns a refusal of a payload into field details and
// passes every other error through.
func checkDetails(err error) (map[string]string, error) {
	var invalid *InvalidPayloadError
	switch {
	case err == nil:
		return nil, nil
	case errors.As(err, &invalid):
		return invalid.Details, nil
	case errors.Is(err, ErrPayloadTooLarge):
		return map[string]string{"lines": "the document holds too much text to be printed"}, nil
	case errors.Is(err, ErrTooManyPages):
		return map[string]string{"lines": "the document needs more pages than can be printed"}, nil
	default:
		return nil, err
	}
}

// Source is everything one typst compile reads besides the fonts.
type Source struct {
	fontFamily string
	// Template is the Typst file of the payload's template version.
	Template []byte
	// Data is data.json, the formatted payload.
	Data []byte
	// CreationTime is the PDF creation timestamp: the issue date at
	// midnight UTC, so the bytes are the same on every render.
	CreationTime time.Time
	// MaxPages is the template version's page limit, checked in the PDF.
	MaxPages int
	// Logo is the image of the logo, nil without one.
	Logo []byte
	// XML is the e-invoice the PDF holds, nil without one.
	XML []byte
}

// BuildSource resolves the template and formats the payload into the data file, without running
// Typst. The golden tests compare its Data.
func BuildSource(p docpayload.FrozenPayloadV3, draft bool) (Source, error) {
	return source(docpayload.FrozenPayloadV4{FrozenPayloadV3: p}, draft)
}

func source(p docpayload.FrozenPayloadV4, draft bool) (Source, error) {
	in, data, err := buildDocument(p.FrozenPayloadV3, p.Reasons, draft)
	if err != nil {
		return Source{}, err
	}
	tmpl, err := assets.ReadFile(templates[in.TemplateVersion])
	if err != nil {
		return Source{}, fmt.Errorf("pdf: read template %s: %w", in.TemplateVersion, err)
	}
	var xml []byte
	if in.Attachment != "" {
		if xml, err = einvoice.Write(p.FrozenPayloadV3, docpayload.ProfileZUGFeRD); err != nil {
			return Source{}, fmt.Errorf("pdf: %w", err)
		}
	}
	created := time.Unix(0, 0).UTC()
	if t, err := time.Parse(docpayload.DateLayout, p.IssueDate); err == nil {
		created = t
	}

	return Source{
		fontFamily: fontFamily(in.TemplateVersion), Template: tmpl, Data: data, XML: xml, CreationTime: created,
		MaxPages: limitsByTemplate[in.TemplateVersion].Pages,
	}, nil
}

// templateVersion returns the version to render: the payload's, or the
// current one for a draft that names none.
func templateVersion(p docpayload.FrozenPayloadV3, draft bool) (string, error) {
	v := p.TemplateVersion
	if v == "" && draft {
		v = CurrentTemplateVersion
	}
	if _, ok := templates[v]; !ok {
		return "", fmt.Errorf("%w: %q", ErrUnknownTemplate, v)
	}

	return v, nil
}

func (r *Renderer) compile(ctx context.Context, src Source) ([]byte, error) {
	bin, err := exec.LookPath(r.opts.Binary)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}

	release, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	dir, err := os.MkdirTemp(r.opts.TempDir, "solobill-pdf-")
	if err != nil {
		return nil, fmt.Errorf("pdf: temp dir: %w", err)
	}
	defer func() {
		// Best effort: a leftover directory holds no secret, only the
		// document being rendered, and the next render uses a new one.
		_ = os.RemoveAll(dir)
	}()

	if err := writeProject(dir, src); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, r.opts.Timeout)
	defer cancel()

	// #nosec G204: the binary is configuration, every argument is fixed
	// or a path inside dir.
	cmd := exec.CommandContext(ctx, bin, compileArgs(dir, src.CreationTime)...)
	cmd.Dir = dir
	cmd.Env = minimalEnv(dir)
	// The PDF streams to stdout into a capped buffer: past the limit the
	// buffer cancels the render, so Typst never writes an unbounded file.
	out := &cappedBuffer{max: r.opts.MaxOutputBytes, cancel: cancel}
	stderr := &limitedBuffer{max: maxStderrBytes}
	cmd.Stdout = out
	cmd.Stderr = stderr
	cmd.WaitDelay = time.Second

	err = cmd.Run()
	switch {
	case out.exceeded:
		return nil, fmt.Errorf("%w: more than %d bytes", ErrOutputTooLarge, r.opts.MaxOutputBytes)
	case err != nil && ctx.Err() != nil:
		return nil, fmt.Errorf("%w: %w", ErrCompile, ctx.Err())
	case err != nil:
		if m := overflowMessage.FindSubmatch(stderr.Bytes()); m != nil {
			return nil, &InvalidPayloadError{
				Details: map[string]string{string(m[1]): "does not fit its cell in the typeset document"},
				Err:     ErrLayoutOverflow,
			}
		}

		return nil, fmt.Errorf("%w: %w: %s", ErrCompile, err, diagnosticSummary(stderr.Bytes()))
	case bytes.Contains(stderr.Bytes(), []byte("did not converge")):
		return nil, fmt.Errorf("%w: document layout did not converge", ErrCompile)
	case !bytes.HasPrefix(out.buf.Bytes(), []byte("%PDF-")):
		return nil, fmt.Errorf("%w: output is no PDF", ErrCompile)
	}

	pdf := out.buf.Bytes()
	if src.XML != nil {
		if pdf, err = addFacturX(pdf); err != nil {
			return nil, err
		}
		if int64(len(pdf)) > r.opts.MaxOutputBytes {
			return nil, fmt.Errorf("%w: more than %d bytes", ErrOutputTooLarge, r.opts.MaxOutputBytes)
		}
	}
	if src.MaxPages > 0 {
		pages, err := pageCount(pdf)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrCompile, err)
		}
		if pages > src.MaxPages {
			return nil, fmt.Errorf("%w: %d pages, at most %d", ErrTooManyPages, pages, src.MaxPages)
		}
	}

	return pdf, nil
}

// maxDiagnosticBytes bounds the part of Typst's diagnostics an error
// carries.
const maxDiagnosticBytes = 160

// diagnosticSummary is the part of Typst's diagnostics an error carries
// into the logs: the first line only, at most maxDiagnosticBytes, with
// anything but printable ASCII replaced. In the short format that line is
// "main.typ:LINE:COL: error: MESSAGE". The lines after it quote the
// source and the data around the failure, which can hold customer text,
// so they never leave this package.
func diagnosticSummary(stderr []byte) string {
	line, _, _ := bytes.Cut(bytes.TrimSpace(stderr), []byte("\n"))
	if len(line) > maxDiagnosticBytes {
		line = line[:maxDiagnosticBytes]
	}

	return strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7E {
			return '?'
		}

		return r
	}, string(line))
}

// pagesCount matches the /Count of a page tree node; the root's is the
// largest.
var pagesCount = regexp.MustCompile(`/Type\s*/Pages\b[^>]*?/Count\s+(\d+)|/Count\s+(\d+)[^>]*?/Type\s*/Pages\b`)

// pageCount reads a PDF's page count from its page tree root. Typst
// writes the page tree uncompressed.
func pageCount(pdf []byte) (int, error) {
	count := -1
	for _, m := range pagesCount.FindAllSubmatch(pdf, -1) {
		n, err := strconv.Atoi(string(m[1]) + string(m[2]))
		if err != nil {
			return 0, fmt.Errorf("page count: %w", err)
		}
		count = max(count, n)
	}
	if count < 0 {
		return 0, errors.New("no page tree in the PDF")
	}

	return count, nil
}

// minimalEnv is Typst's whole environment: no TYPST_* variable from the
// host can add a font path, a package path or a root, and no proxy or
// home directory of the host is visible.
func minimalEnv(dir string) []string {
	return []string{"HOME=" + dir, "XDG_CACHE_HOME=" + filepath.Join(dir, "cache"), "TZ=UTC"}
}

// TypstVersion is the Typst release the templates are written for, the
// same as mise.toml and build/api/Containerfile.
const TypstVersion = "0.15.1"

// ErrTypstVersion is a Typst binary of another version than
// TypstVersion.
var ErrTypstVersion = errors.New("pdf: unexpected typst version")

// CheckVersion runs "typst --version" and compares it with TypstVersion.
// cmd/solobill calls it at start, because another Typst release may
// lay out a stored payload differently.
func (r *Renderer) CheckVersion(ctx context.Context) error {
	bin, err := exec.LookPath(r.opts.Binary)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	ctx, cancel := context.WithTimeout(ctx, r.opts.Timeout)
	defer cancel()
	// #nosec G204: the binary is configuration, the argument is fixed.
	cmd := exec.CommandContext(ctx, bin, "--version")
	cmd.Env = minimalEnv(os.TempDir())
	out := &limitedBuffer{max: maxStderrBytes}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	// The output is "typst 0.15.1 (<commit>)".
	fields := strings.Fields(string(out.Bytes()))
	if len(fields) < 2 || fields[0] != "typst" || fields[1] != TypstVersion {
		return fmt.Errorf("%w: %q, want %s", ErrTypstVersion, bytes.TrimSpace(out.Bytes()), TypstVersion)
	}

	return nil
}

// compileArgs is the typst command line. Paths are relative to dir,
// which is both the working directory and the project root.
func compileArgs(dir string, created time.Time) []string {
	return []string{
		"compile",
		"--root", dir,
		"--font-path", filepath.Join(dir, "fonts"),
		"--ignore-system-fonts",
		"--ignore-embedded-fonts",
		"--package-path", filepath.Join(dir, "packages"),
		"--package-cache-path", filepath.Join(dir, "package-cache"),
		"--pdf-standard", PDFStandard,
		"--creation-timestamp", strconv.FormatInt(created.Unix(), 10),
		"--diagnostic-format", "short",
		"--jobs", "1",
		"--format", "pdf",
		filepath.Join(dir, "main.typ"),
		// "-" writes the PDF to stdout.
		"-",
	}
}

// writeProject writes the template, the data and the bundled fonts into
// dir, and the empty package directories.
func writeProject(dir string, src Source) error {
	for _, sub := range []string{"fonts", "packages", "package-cache", "cache"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o700); err != nil {
			return fmt.Errorf("pdf: create %s: %w", sub, err)
		}
	}
	files := map[string][]byte{
		"main.typ":  src.Template,
		"data.json": src.Data,
	}
	if src.Logo != nil {
		files[logoFile] = src.Logo
	}
	if src.XML != nil {
		files[attachmentFile] = src.XML
	}
	fonts, err := fs.Glob(assets, "fonts/*.ttf")
	if err != nil {
		return fmt.Errorf("pdf: list fonts: %w", err)
	}
	for _, f := range fonts {
		if src.fontFamily != "" && !strings.HasPrefix(f, "fonts/"+src.fontFamily+"-") {
			continue
		}
		b, err := assets.ReadFile(f)
		if err != nil {
			return fmt.Errorf("pdf: read font %s: %w", f, err)
		}
		files[f] = b
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			return fmt.Errorf("pdf: write %s: %w", name, err)
		}
	}

	return nil
}

// limitedBuffer keeps the first max bytes written and drops the rest.
type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

// Write keeps what fits and reports every byte as written, so the
// process never blocks on a full pipe.
func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.buf.Len(); room > 0 {
		if len(p) > room {
			b.buf.Write(p[:room])
		} else {
			b.buf.Write(p)
		}
	}

	return len(p), nil
}

// Bytes returns what was kept.
func (b *limitedBuffer) Bytes() []byte { return b.buf.Bytes() }

// cappedBuffer collects the PDF. A write past max marks it exceeded,
// cancels the render and fails, which stops the copy from Typst.
type cappedBuffer struct {
	buf      bytes.Buffer
	max      int64
	cancel   context.CancelFunc
	exceeded bool
}

// Write appends p or, past the limit, cancels the render.
func (b *cappedBuffer) Write(p []byte) (int, error) {
	if int64(b.buf.Len())+int64(len(p)) > b.max {
		b.exceeded = true
		b.cancel()

		return 0, ErrOutputTooLarge
	}

	return b.buf.Write(p)
}
