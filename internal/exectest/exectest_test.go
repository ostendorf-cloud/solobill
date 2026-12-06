// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package exectest_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/exectest"
)

// TestWriteExecutable_WaitsForAFork: a fork in progress holds ForkLock for
// writing and may copy any descriptor open at that moment. The write must
// not open its file before the fork is over.
func TestWriteExecutable_WaitsForAFork(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("the fixture is a shell script")
	}
	path := filepath.Join(t.TempDir(), "fixture")

	syscall.ForkLock.Lock()
	unlocked := false
	t.Cleanup(func() {
		if !unlocked {
			syscall.ForkLock.Unlock()
		}
	})

	done := make(chan struct{})
	go func() {
		defer close(done)
		exectest.WriteExecutable(t, path, "#!/bin/sh\nexit 0\n")
	}()
	// The wait bounds a negative check. A blocked write never ends early,
	// so the timeout cannot fail a correct helper.
	select {
	case <-done:
		t.Error("the write finished while a fork held ForkLock")
	case <-time.After(200 * time.Millisecond):
	}

	syscall.ForkLock.Unlock()
	unlocked = true
	<-done
	if _, err := os.Stat(path); err != nil {
		t.Errorf("the file is missing after the fork ended: %v", err)
	}
}

// TestWriteExecutable_RunsAtOnce: the written file runs right away, and
// parallel writers and runners never meet ETXTBSY.
func TestWriteExecutable_RunsAtOnce(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("the fixture is a shell script")
	}
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for j := range 25 {
				path := filepath.Join(dir, strings.Repeat("x", i+1), "fixture"+strings.Repeat("y", j))
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Error(err)

					return
				}
				exectest.WriteExecutable(t, path, "#!/bin/sh\nexit 0\n")
				if err := exec.CommandContext(context.Background(), path).Run(); err != nil {
					t.Errorf("run %s: %v", path, err)

					return
				}
			}
		})
	}
	wg.Wait()
}
