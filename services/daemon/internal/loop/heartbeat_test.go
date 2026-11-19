package loop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hotpotato/daemon/internal/client"
	"hotpotato/daemon/internal/redact"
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

func TestHeartbeatWatcherSkipsIgnoredFilesAndDirectories(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{
		filepath.Join(dir, ".git", "config"),
		filepath.Join(dir, "node_modules", "dep", "index.js"),
		filepath.Join(dir, "target", "classes", "mapper", "DistributionSaleStatisticMapper.xml"),
		filepath.Join(dir, "build", "output.js"),
		filepath.Join(dir, "dist", "bundle.js"),
		filepath.Join(dir, "out", "report.txt"),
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

func TestHeartbeatWatcherReportsOnlyCurrentChanges(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "statistics", "statistics-service", "src", "main", "resources", "mapper", "DistributionSaleStatisticMapper.xml")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldPath, []byte("old build output"), 0o644); err != nil {
		t.Fatal(err)
	}

	events := &eventBatcher{events: make(chan client.Event, 8)}
	w := newHeartbeatWatcher(dir, events, redact.New())
	w.lastEventAt = time.Now().Add(-31 * time.Second)
	w.maybeBeat()
	if got := len(events.events); got != 1 {
		t.Fatalf("first heartbeat produced %d events, want 1", got)
	}
	first := <-events.events
	if !strings.Contains(first.Content, "本次检查无新变更") {
		t.Fatalf("first heartbeat = %q, want no-change status", first.Content)
	}
	if strings.Contains(first.Content, "DistributionSaleStatisticMapper") || strings.Contains(first.Content, "最近写入") {
		t.Fatalf("first heartbeat reused a preexisting file: %q", first.Content)
	}

	newPath := filepath.Join(dir, "docs", "NEOYW-5262", "开发方案.md")
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte("# 开发方案\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.lastEventAt = time.Now().Add(-31 * time.Second)
	w.maybeBeat()
	if got := len(events.events); got != 2 {
		t.Fatalf("changed heartbeat produced %d events, want 2", got)
	}
	fileEvent := <-events.events
	if !strings.Contains(fileEvent.Content, "新建") || !strings.Contains(fileEvent.Content, "运行启动后") {
		t.Fatalf("file event = %q, want new post-start file detail", fileEvent.Content)
	}
	changed := <-events.events
	wantRecent := "最近变更 " + filepath.Join("docs", "NEOYW-5262", "开发方案.md")
	if !strings.Contains(changed.Content, wantRecent) {
		t.Fatalf("changed heartbeat = %q, want %q", changed.Content, wantRecent)
	}

	w.lastEventAt = time.Now().Add(-31 * time.Second)
	w.maybeBeat()
	if got := len(events.events); got != 1 {
		t.Fatalf("quiet heartbeat produced %d events, want 1", got)
	}
	quiet := <-events.events
	if !strings.Contains(quiet.Content, "本次检查无新变更") || strings.Contains(quiet.Content, "最近变更") {
		t.Fatalf("quiet heartbeat repeated an earlier file: %q", quiet.Content)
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
