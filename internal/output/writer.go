// Package output writes structured results to a target directory atomically:
// each file is written to a unique temp path and renamed into place, so a
// crash or validation failure can never leave a half-finished result behind.
// Re-running with identical inputs overwrites the same path with identical
// bytes, making the tool idempotent.
package output

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

var tempCounter uint64

// EnsureDir creates the directory (and parents) if it does not exist.
func EnsureDir(dir string) error {
	if dir == "" {
		return fmt.Errorf("output directory is empty")
	}
	return os.MkdirAll(dir, 0o755)
}

// WriteJSON marshals v to indented JSON and writes it to dir/name atomically.
func WriteJSON(dir, name string, v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", name, err)
	}
	data = append(data, '\n')
	return WriteFile(dir, name, data)
}

// WriteFile writes data to dir/name atomically. It first writes to a temp file
// inside dir, syncs it, then renames it over the destination. On any error the
// temp file is removed, so the destination is left untouched.
func WriteFile(dir, name string, data []byte) error {
	if err := EnsureDir(dir); err != nil {
		return err
	}
	dest := filepath.Join(dir, name)

	tmp, err := makeTempFile(dir)
	if err != nil {
		return fmt.Errorf("create temp: %w", err)
	}
	tmpName := tmp.Name()

	cleanup := func() { _ = os.Remove(tmpName) }

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("sync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close temp: %w", err)
	}
	if err := os.Rename(tmpName, dest); err != nil {
		cleanup()
		return fmt.Errorf("rename temp: %w", err)
	}
	return nil
}

// makeTempFile creates a uniquely named temp file inside dir. The name embeds
// a monotonic counter plus nanosecond timestamp so concurrent writers (e.g.
// parallel test runs) never collide.
func makeTempFile(dir string) (*os.File, error) {
	seq := atomic.AddUint64(&tempCounter, 1)
	stamp := time.Now().UnixNano()
	pattern := fmt.Sprintf(".autoshift-%d-%d-*", stamp, seq)
	return os.CreateTemp(dir, pattern)
}
