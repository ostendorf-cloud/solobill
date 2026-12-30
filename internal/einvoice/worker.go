// SPDX-License-Identifier: Elastic-2.0

package einvoice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime/debug"
	"runtime/metrics"
	"time"
)

// The libraries that read a PDF and the XML of an invoice bound the size of their input and not
// their work: a crafted file of some kilobytes keeps them computing for minutes, and they cannot be
// stopped. So a file is read in a process of its own, this program started again with workerCommand,
// which is killed at a deadline and ends itself when it takes too much memory.
const (
	workerCommand = "read-e-invoice"
	// workerMarker is set in the environment of that process. It starts no further one, also when
	// the program does not serve the command.
	workerMarker = "SOLOBILL_READ_E_INVOICE"
	// maxWorkerMemory is far above what a receipt of 10 MiB with its XML takes.
	maxWorkerMemory = 128 << 20
	// exitFailed is a read without a result. Any other code but 0, a crash included, is one too.
	exitFailed = 1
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
	// Timeout bounds the work on one file, on top of the caller's context.
	Timeout time.Duration
	// MaxConcurrent bounds the files read at once.
	MaxConcurrent int
	// MaxWait bounds how long a read waits for a free slot.
	MaxWait time.Duration
}

// Reader reads incoming files. Build it with NewReader. The program that uses it calls
// ServeWorker first of all.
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

// inWorker reads a file in the process of its own. A file that the process could not read in its
// limits is unreadable.
func (r *Reader) inWorker(ctx context.Context, content []byte, review bool) (Received, error) {
	if os.Getenv(workerMarker) != "" {
		return Received{}, errors.New("einvoice: the program does not serve " + workerCommand)
	}
	self, err := os.Executable()
	if err != nil {
		return Received{}, fmt.Errorf("einvoice: find the program: %w", err)
	}
	limited, cancel := context.WithTimeout(ctx, r.opts.Timeout)
	defer cancel()
	// #nosec G204: the program is this one and the argument is fixed.
	cmd := exec.CommandContext(limited, self, workerCommand)
	// Nothing of the environment of the server, its secrets included. One CPU is all it gets. The
	// last one spares a test binary the second that the race detector waits at its end.
	cmd.Env = []string{workerMarker + "=1", "GOMAXPROCS=1", "GORACE=atexit_sleep_ms=0"}
	if review {
		cmd.Env = append(cmd.Env, "SOLOBILL_PDF_REVIEW=1")
	}
	cmd.Stdin = bytes.NewReader(content)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second

	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return Received{}, fmt.Errorf("einvoice: read a file: %w", ctx.Err())
	case err == nil:
		var got Received
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			return Received{}, fmt.Errorf("einvoice: decode what was read: %w", err)
		}
		return got, nil
	case limited.Err() != nil, errors.As(err, &exit):
		return Received{State: StateUnreadable}, nil
	default:
		return Received{}, fmt.Errorf("einvoice: start the reader of a file: %w", err)
	}
}

// ServeWorker ends the process when it was started to read a file, and does nothing otherwise. It
// reads the file from stdin and writes what it holds to stdout. A program that reads with a Reader
// calls it before anything else.
func ServeWorker() {
	if len(os.Args) != 2 || os.Args[1] != workerCommand {
		return
	}
	limitMemory()
	content, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(exitFailed)
	}
	result := parse(content)
	if os.Getenv("SOLOBILL_PDF_REVIEW") == "1" {
		result.PDFText, result.ValidPDF = pdfText(content)
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		os.Exit(exitFailed)
	}
	os.Exit(0)
}

// limitMemory ends the process when it holds more than maxWorkerMemory: many streams of a PDF, each
// within its limit, would add up to all the memory of the server before the deadline.
func limitMemory() {
	debug.SetMemoryLimit(maxWorkerMemory / 2)
	go func() {
		sample := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
		for range time.Tick(5 * time.Millisecond) {
			metrics.Read(sample)
			if sample[0].Value.Uint64()-sample[1].Value.Uint64() > maxWorkerMemory {
				os.Exit(exitFailed)
			}
		}
	}()
}
