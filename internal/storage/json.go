// Package storage provides atomic JSON persistence and a simple
// single-writer lock for debate sessions.
package storage

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// AtomicWriteJSON marshals v as indented JSON and atomically replaces path:
// the payload is written to a temporary file in the same directory, fsynced,
// a best-effort copy of the previous file is saved to path+".bak", then the
// temporary file is renamed over path. On any error the temporary file is
// removed.
func AtomicWriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	data = append(data, '\n')

	tmp := fmt.Sprintf("%s.tmp-%d-%d", path, os.Getpid(), rand.Uint64())
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("create temp for %s: %w", path, err)
	}
	fail := func(cause error) error {
		f.Close()
		os.Remove(tmp)
		return cause
	}
	if _, err := f.Write(data); err != nil {
		return fail(fmt.Errorf("write temp for %s: %w", path, err))
	}
	if err := f.Sync(); err != nil {
		return fail(fmt.Errorf("sync temp for %s: %w", path, err))
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("close temp for %s: %w", path, err)
	}
	// Best-effort backup of the previous good copy for torn-state fallback.
	if prev, err := os.ReadFile(path); err == nil {
		_ = os.WriteFile(path+".bak", prev, 0o644)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("rename %s: %w", path, err)
	}
	return nil
}

// ReadJSON reads a JSON file from disk into out.
func ReadJSON(path string, out any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

// AcquireLock creates dir/.lock exclusively (O_CREATE|O_EXCL), writing the
// current pid into it. If the lock already exists it returns an error whose
// message is "session locked". The returned release function closes and
// removes the lock file; it is safe to call more than once.
func AcquireLock(dir string) (func(), error) {
	path := filepath.Join(dir, ".lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return nil, fmt.Errorf("session locked")
		}
		return nil, fmt.Errorf("acquire lock %s: %w", path, err)
	}
	fmt.Fprintf(f, "%d\n", os.Getpid())
	f.Close()
	var once sync.Once
	return func() {
		once.Do(func() { os.Remove(path) })
	}, nil
}

// NowUTC returns the current UTC time formatted as an RFC 3339 timestamp.
func NowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}
