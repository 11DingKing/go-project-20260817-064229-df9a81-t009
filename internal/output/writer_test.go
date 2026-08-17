package output

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestWriteJSONRoundTrip(t *testing.T) {
	dir := t.TempDir()
	payload := map[string]int{"lines": 3, "convert": 1}
	if err := WriteJSON(dir, "result.json", payload); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "result.json"))
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !strings.Contains(string(data), `"lines": 3`) {
		t.Errorf("unexpected content: %s", data)
	}
	if !strings.HasSuffix(string(data), "\n") {
		t.Errorf("expected trailing newline")
	}
}

func TestIdempotentOverwrite(t *testing.T) {
	dir := t.TempDir()
	payload := map[string]int{"x": 1}
	if err := WriteJSON(dir, "r.json", payload); err != nil {
		t.Fatalf("first write: %v", err)
	}
	first, err := os.ReadFile(filepath.Join(dir, "r.json"))
	if err != nil {
		t.Fatalf("read first: %v", err)
	}
	// second write with same payload must produce identical bytes and no temp leftovers.
	if err := WriteJSON(dir, "r.json", payload); err != nil {
		t.Fatalf("second write: %v", err)
	}
	second, err := os.ReadFile(filepath.Join(dir, "r.json"))
	if err != nil {
		t.Fatalf("read second: %v", err)
	}
	if string(first) != string(second) {
		t.Errorf("idempotency broken:\n%s\n%s", first, second)
	}
	if temps := tempFiles(dir); len(temps) != 0 {
		t.Errorf("temp leftovers: %v", temps)
	}
}

func TestAtomicCleanupOnFailure(t *testing.T) {
	dir := t.TempDir()
	// Make the destination a directory so os.Rename(file, dir) fails with
	// EISDIR. This exercises the cleanup path: the temp file must be removed
	// and the original destination left untouched.
	dest := filepath.Join(dir, "r.json")
	if err := os.Mkdir(dest, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	err := WriteFile(dir, "r.json", []byte("payload"))
	if err == nil {
		t.Fatal("expected rename to fail because destination is a directory")
	}
	if temps := tempFiles(dir); len(temps) != 0 {
		t.Errorf("temp leftovers after failed write: %v", temps)
	}
	// original destination preserved (still a directory).
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("stat dest: %v", err)
	}
	if !info.IsDir() {
		t.Errorf("destination was corrupted: not a dir anymore")
	}
}

func TestParallelWritesNoCollision(t *testing.T) {
	dir := t.TempDir()
	const n = 16
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := "r-" + itoa(i) + ".json"
			if err := WriteFile(dir, name, []byte("data-"+itoa(i))); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("parallel write error: %v", err)
	}
	if temps := tempFiles(dir); len(temps) != 0 {
		t.Errorf("temp leftovers after parallel writes: %v", temps)
	}
	for i := 0; i < n; i++ {
		got, err := os.ReadFile(filepath.Join(dir, "r-"+itoa(i)+".json"))
		if err != nil || string(got) != "data-"+itoa(i) {
			t.Errorf("file %d content mismatch: %v %q", i, err, string(got))
		}
	}
}

func TestEnsureDirEmptyFails(t *testing.T) {
	if err := EnsureDir(""); err == nil {
		t.Error("expected error for empty dir")
	}
}

func tempFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".autoshift-") {
			out = append(out, e.Name())
		}
	}
	return out
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
