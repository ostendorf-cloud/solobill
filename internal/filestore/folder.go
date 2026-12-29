// SPDX-License-Identifier: Elastic-2.0

package filestore

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"time"
)

// Folder keeps files in a folder, for development and tests. Nothing locks them.
type Folder struct{ dir string }

var _ Store = Folder{}

// NewFolder stores below dir, which exists.
func NewFolder(dir string) Folder { return Folder{dir: dir} }

// Lock implements Store.
func (Folder) Lock() Lock { return LockNone }

// Check implements Store.
func (f Folder) Check(context.Context) State {
	info, err := os.Stat(f.dir)
	if err != nil || !info.IsDir() {
		return Unreachable
	}
	return Ready
}

// Put implements Store. It writes a temporary file, syncs it and links it to its name, which
// refuses a name that exists.
func (f Folder) Put(_ context.Context, o Object) (stored Stored, err error) {
	root, err := os.OpenRoot(f.dir)
	if err != nil {
		return Stored{}, fmt.Errorf("open the file folder: %w", err)
	}
	defer func() { _ = root.Close() }()
	dir := path.Dir(o.Key)
	if err := root.MkdirAll(dir, 0o700); err != nil {
		return Stored{}, fmt.Errorf("make the folder of the business: %w", err)
	}
	temp := path.Join(dir, ".upload-"+rand.Text())
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400)
	if err != nil {
		return Stored{}, fmt.Errorf("make a temporary file: %w", err)
	}
	// Only the temporary name goes: the file keeps the name it was linked to.
	defer func() { _ = root.Remove(temp) }()
	_, err = file.Write(o.Body)
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return Stored{}, fmt.Errorf("write the file: %w", err)
	}
	if err := root.Link(temp, o.Key); err != nil {
		return Stored{}, fmt.Errorf("name the file: %w", err)
	}
	if err := syncDir(root, dir); err != nil {
		return Stored{}, err
	}
	return Stored{Lock: LockNone}, nil
}

// syncDir makes the new name last.
func syncDir(root *os.Root, name string) error {
	dir, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("open the folder of the business: %w", err)
	}
	if err := errors.Join(dir.Sync(), dir.Close()); err != nil {
		return fmt.Errorf("sync the folder of the business: %w", err)
	}
	return nil
}

// Get implements Store. A folder has no versions.
func (f Folder) Get(_ context.Context, key, _ string) (Content, error) {
	root, err := os.OpenRoot(f.dir)
	if err != nil {
		return Content{}, fmt.Errorf("open the file folder: %w", err)
	}
	defer func() { _ = root.Close() }()
	file, err := root.Open(key)
	if errors.Is(err, fs.ErrNotExist) {
		return Content{}, ErrNotFound
	}
	if err != nil {
		return Content{}, fmt.Errorf("open the file: %w", err)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxStoredSize+1))
	if err != nil {
		return Content{}, fmt.Errorf("read the file: %w", err)
	}
	return Content{Body: data}, nil
}

// Retain implements Store.
func (Folder) Retain(context.Context, string, string, Lock, time.Time) (bool, error) {
	return false, errors.New("a folder locks nothing")
}
