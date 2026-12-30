package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type testDoc struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func tmpNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestAtomicWriteJSONRoundtrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.json")

	first := testDoc{Name: "first", Count: 1}
	if err := AtomicWriteJSON(path, first); err != nil {
		t.Fatalf("AtomicWriteJSON: %v", err)
	}

	var got testDoc
	if err := ReadJSON(path, &got); err != nil {
		t.Fatalf("ReadJSON: %v", err)
	}
	if got != first {
		t.Errorf("roundtrip = %+v, want %+v", got, first)
	}

	// No temporary files may be left behind, and a .bak must not exist yet
	// (there was no previous file to back up).
	for _, name := range tmpNames(t, dir) {
		if strings.Contains(name, ".tmp-") {
			t.Errorf("temporary file left behind: %s", name)
		}
	}
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Errorf(".bak exists after first write (err=%v), want absent", err)
	}

	// A second write preserves the previous content in .bak.
	second := testDoc{Name: "second", Count: 2}
	if err := AtomicWriteJSON(path, second); err != nil {
		t.Fatalf("AtomicWriteJSON (second): %v", err)
	}

	var cur testDoc
	if err := ReadJSON(path, &cur); err != nil {
		t.Fatalf("ReadJSON after second write: %v", err)
	}
	if cur != second {
		t.Errorf("current content = %+v, want %+v", cur, second)
	}

	raw, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatalf("read .bak: %v", err)
	}
	var bak testDoc
	if err := json.Unmarshal(raw, &bak); err != nil {
		t.Fatalf("decode .bak: %v", err)
	}
	if bak != first {
		t.Errorf(".bak content = %+v, want previous content %+v", bak, first)
	}

	for _, name := range tmpNames(t, dir) {
		if strings.Contains(name, ".tmp-") {
			t.Errorf("temporary file left behind after second write: %s", name)
		}
	}
}

func TestAcquireLock(t *testing.T) {
	dir := t.TempDir()

	release, err := AcquireLock(dir)
	if err != nil {
		t.Fatalf("first AcquireLock: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".lock")); err != nil {
		t.Errorf(".lock file missing while held: %v", err)
	}

	// Double acquire must fail while the lock is held.
	if _, err := AcquireLock(dir); err == nil {
		t.Fatal("second AcquireLock succeeded while lock held, want error")
	}

	release()
	if _, err := os.Stat(filepath.Join(dir, ".lock")); !os.IsNotExist(err) {
		t.Errorf(".lock exists after release (err=%v), want removed", err)
	}

	// After release the lock can be acquired again.
	release2, err := AcquireLock(dir)
	if err != nil {
		t.Fatalf("AcquireLock after release: %v", err)
	}
	release2()
}
