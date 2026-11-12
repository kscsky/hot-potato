package loop

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHeartbeatWatcherDetectsFileChanges(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "existing.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	w := newHeartbeatWatcher(dir, nil, nil)
	if changes := w.scanFiles(); len(changes) != 0 {
		t.Fatalf("initial scan should be quiet, got %+v", changes)
	}

	if err := os.MkdirAll(filepath.Join(dir, "piano"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "piano", "compose.py"), []byte("print(1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "existing.txt"), []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}

	changes := w.scanFiles()
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %+v", changes)
	}
	byPath := map[string]fileChange{}
	for _, c := range changes {
		byPath[c.path] = c
	}
	if got := byPath[filepath.Join("piano", "compose.py")].op; got != "新建" {
		t.Fatalf("compose.py op = %q, want 新建", got)
	}
	if got := byPath["existing.txt"].op; got != "更新" {
		t.Fatalf("existing.txt op = %q, want 更新", got)
	}

	if changes := w.scanFiles(); len(changes) != 0 {
		t.Fatalf("rescan without edits should be quiet, got %+v", changes)
	}
}

func TestHeartbeatWatcherSkipsDotfilesAndNodeModules(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{
		filepath.Join(dir, ".git", "config"),
		filepath.Join(dir, "node_modules", "dep", "index.js"),
		filepath.Join(dir, ".hotpotato-prompt.md"),
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	w := newHeartbeatWatcher(dir, nil, nil)
	if len(w.seenFiles) != 0 {
		t.Fatalf("seenFiles should stay empty, got %+v", w.seenFiles)
	}
}

func TestFormatElapsed(t *testing.T) {
	cases := map[time.Duration]string{
		42 * time.Second:               "42s",
		72 * time.Second:               "1m 12s",
		2 * time.Minute:                "2m",
		61 * time.Minute:               "1h 1m",
		2 * time.Hour:                  "2h",
		8*time.Minute + 12*time.Second: "8m 12s",
	}
	for d, want := range cases {
		if got := formatElapsed(d); got != want {
			t.Fatalf("formatElapsed(%v) = %q, want %q", d, got, want)
		}
	}
}
