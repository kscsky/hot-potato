package storage

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLocalSaveOpenAndCleanup(t *testing.T) {
	store, err := New("local", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	kept, err := store.Save(ctx, "ws-1", "attachment", "报告.txt", []byte("kept"))
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := store.Save(ctx, "ws-1", "run-file", "../escape.txt", []byte("orphan"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(orphan, "..") {
		t.Fatalf("storage key keeps traversal segments: %s", orphan)
	}

	reader, err := store.Open(ctx, kept)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || string(data) != "kept" {
		t.Fatalf("open kept = %q, %v", data, err)
	}
	if _, err := store.Open(ctx, "../../etc/passwd"); err == nil {
		t.Fatal("storage must reject keys escaping the root")
	}

	removed, err := store.CleanupOrphans(ctx,
		map[string]bool{kept: true}, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(localPath(t, store, orphan)); !os.IsNotExist(err) {
		t.Fatalf("orphan still exists: %v", err)
	}
	if _, err := os.Stat(localPath(t, store, kept)); err != nil {
		t.Fatalf("referenced file removed: %v", err)
	}
}

func localPath(t *testing.T, store Store, key string) string {
	t.Helper()
	local, ok := store.(*Local)
	if !ok {
		t.Fatalf("unexpected store type %T", store)
	}
	path, err := local.resolve(key)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNewRejectsUnknownBackend(t *testing.T) {
	if _, err := New("s3", t.TempDir()); err == nil {
		t.Fatal("s3 backend should fail until implemented")
	}
	if _, err := New("bogus", t.TempDir()); err == nil {
		t.Fatal("unknown backend should fail")
	}
}
