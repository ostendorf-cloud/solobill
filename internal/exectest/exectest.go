// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package exectest writes executable fixtures for tests that run them at
// once.
//
// os.WriteFile opens its file close on exec, but a fork that starts
// between the open and the close still copies the descriptor into the
// child, and the child holds it until its own exec. While it does, exec
// of the freshly written file fails with ETXTBSY ("text file busy") in
// the goroutine that wrote it. Any parallel test that starts a process
// can be that fork. The Go standard library knows the race and retries in
// its own tests (go.dev/issue/22315). A retry or a sleep only hides it
// here.
//
// Every fork of os/exec holds syscall.ForkLock for writing. Writing the
// file under the read lock keeps all forks out until the descriptor is
// closed, so no child can inherit it.
package exectest

import (
	"os"
	"syscall"
	"testing"
)

// WriteExecutable writes content to path with the executable bit set and
// returns once the file is closed and no forked child can still hold it
// open for writing. The caller can run path at once.
func WriteExecutable(t testing.TB, path, content string) {
	t.Helper()

	if err := writeExecutable(path, content); err != nil {
		t.Fatal(err)
	}
}

func writeExecutable(path, content string) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	return os.WriteFile(path, []byte(content), 0o700) //nolint:gosec // an executable test fixture
}
