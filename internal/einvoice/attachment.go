// SPDX-License-Identifier: Elastic-2.0

package einvoice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime/debug"
	"runtime/metrics"
	"time"
)

// The library that reads a PDF bounds the size of each stream and not its work: a crafted file of
// some hundred kilobytes keeps it computing for minutes, and it cannot be stopped. So it runs in a
// process of its own, this program started again with attachmentCommand, which is killed at a
// deadline and ends itself when it takes too much memory.
const (
	attachmentCommand = "pdf-attachment"
	// attachmentMarker is set in the environment of that process. It starts no further one, also
	// when the program does not serve the command.
	attachmentMarker = "SOLOBILL_PDF_ATTACHMENT"
	// maxAttachmentMemory is far above what a PDF of 10 MiB with its attachment takes.
	maxAttachmentMemory = 128 << 20
)

// The exit codes of the process. Any other one, a crash included, is an unreadable file too.
const (
	exitFound      = 0
	exitNone       = 3
	exitUnreadable = 4
)

// Defaults of Options.
const (
	defaultTimeout       = 5 * time.Second
	defaultMaxConcurrent = 2
	defaultMaxWait       = 10 * time.Second
)

// ErrBusy is a read that found no free slot within Options.MaxWait.
var ErrBusy = errors.New("einvoice: reader busy")

// Options configure a Reader. A zero field takes its default.
type Options struct {
	// Timeout bounds the work on one PDF, on top of the caller's context.
	Timeout time.Duration
	// MaxConcurrent bounds the files read at once.
	MaxConcurrent int
	// MaxWait bounds how long a read waits for a free slot.
	MaxWait time.Duration
}

// Reader reads incoming files. Build it with NewReader. The program that uses it calls
// ServeAttachment first of all.
type Reader struct {
	opts  Options
	slots chan struct{}
}

// NewReader returns a Reader with the zero fields of opts set to defaults.
func NewReader(opts Options) *Reader {
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTimeout
	}
	if opts.MaxConcurrent <= 0 {
		opts.MaxConcurrent = defaultMaxConcurrent
	}
	if opts.MaxWait <= 0 {
		opts.MaxWait = defaultMaxWait
	}
	return &Reader{opts: opts, slots: make(chan struct{}, opts.MaxConcurrent)}
}

func (r *Reader) acquire(ctx context.Context) (func(), error) {
	wait := time.NewTimer(r.opts.MaxWait)
	defer wait.Stop()
	select {
	case r.slots <- struct{}{}:
		return func() { <-r.slots }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("einvoice: wait for a slot: %w", ctx.Err())
	case <-wait.C:
		return nil, ErrBusy
	}
}

// errUnreadable is a PDF that the process could not read in its limits.
var errUnreadable = errors.New("einvoice: an unreadable PDF")

// attachment returns the XML of a PDF, or nil when it holds none.
func (r *Reader) attachment(ctx context.Context, content []byte) ([]byte, error) {
	if os.Getenv(attachmentMarker) != "" {
		return nil, errors.New("einvoice: the program does not serve " + attachmentCommand)
	}
	self, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("einvoice: find the program: %w", err)
	}
	limited, cancel := context.WithTimeout(ctx, r.opts.Timeout)
	defer cancel()
	// #nosec G204: the program is this one and the argument is fixed.
	cmd := exec.CommandContext(limited, self, attachmentCommand)
	// Nothing of the environment of the server, its secrets included. One CPU is all it gets. The
	// last one spares a test binary the second that the race detector waits at its end.
	cmd.Env = []string{attachmentMarker + "=1", "GOMAXPROCS=1", "GORACE=atexit_sleep_ms=0"}
	cmd.Stdin = bytes.NewReader(content)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second

	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("einvoice: read a PDF: %w", ctx.Err())
	case err == nil:
		return out.Bytes(), nil
	case limited.Err() != nil:
		return nil, errUnreadable
	case errors.As(err, &exit):
		if exit.ExitCode() == exitNone {
			return nil, nil
		}
		return nil, errUnreadable
	default:
		return nil, fmt.Errorf("einvoice: start the reader of a PDF: %w", err)
	}
}

// ServeAttachment ends the process when it was started to read the attachment of a PDF, and does
// nothing otherwise. It reads the file from stdin and writes the XML to stdout. A program that
// reads with a Reader calls it before anything else.
func ServeAttachment() {
	if len(os.Args) != 2 || os.Args[1] != attachmentCommand {
		return
	}
	limitMemory()
	content, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(exitUnreadable)
	}
	found, err := attached(content)
	switch {
	case err != nil:
		os.Exit(exitUnreadable)
	case found == nil:
		os.Exit(exitNone)
	}
	if _, err := os.Stdout.Write(found); err != nil {
		os.Exit(exitUnreadable)
	}
	os.Exit(exitFound)
}

// limitMemory ends the process when it holds more than maxAttachmentMemory: many streams, each
// within its limit, would add up to all the memory of the server before the deadline.
func limitMemory() {
	debug.SetMemoryLimit(maxAttachmentMemory / 2)
	go func() {
		sample := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
		for range time.Tick(5 * time.Millisecond) {
			metrics.Read(sample)
			if sample[0].Value.Uint64()-sample[1].Value.Uint64() > maxAttachmentMemory {
				os.Exit(exitUnreadable)
			}
		}
	}()
}
