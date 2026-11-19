package loop

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"hotpotato/daemon/internal/adapter"
	"hotpotato/daemon/internal/client"
	"hotpotato/daemon/internal/config"
	"hotpotato/daemon/internal/redact"
)

type uploadCapture struct {
	mu      sync.Mutex
	uploads []capturedUpload
}

type capturedUpload struct {
	kind string
	name string
	mime string
	data []byte
}

func (c *uploadCapture) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/daemon/runs/run-1/artifacts", func(w http.ResponseWriter, r *http.Request) {
		mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "multipart/form-data" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reader := multipart.NewReader(r.Body, params["boundary"])
		upload := capturedUpload{}
		for {
			part, err := reader.NextPart()
			if err != nil {
				break
			}
			value, _ := io.ReadAll(part)
			switch part.FormName() {
			case "kind":
				upload.kind = string(value)
			case "name":
				upload.name = string(value)
			case "file":
				upload.data = value
				upload.mime = part.Header.Get("Content-Type")
			}
		}
		c.mu.Lock()
		c.uploads = append(c.uploads, upload)
		c.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": "a-1"}, "error": nil})
	})
	return mux
}

func TestUploadDeliverablesArchivesVerifiedFiles(t *testing.T) {
	capture := &uploadCapture{}
	server := httptest.NewServer(capture.handler())
	defer server.Close()

	runner := New(
		client.New(server.URL, "test-token"),
		&adapter.FakeAdapter{},
		config.Config{ServerURL: server.URL, RuntimeToken: "test-token"},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		redact.New("test-token"),
	)

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "out", "score.json"), []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("# 说明\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	artifacts := []adapter.ArtifactDraft{
		{Path: "out/score.json", Verified: true, Size: int64(len(`{"ok":true}`))},
		{Path: "notes.md", Verified: true, Size: 5}, // 声明大小，实测内容正常即可
		{Path: "missing.md", Verified: false},       // 未实测通过：跳过
		{Path: "gone.md", Verified: true, Size: 3},  // 磁盘上不存在：跳过
		{Path: "huge.bin", Verified: true, Size: deliverableUploadLimit + 1},
	}

	var events []client.Event
	runner.uploadDeliverables(
		context.Background(),
		&client.Claim{RunID: "run-1", LeaseID: "lease-1"},
		dir, artifacts,
		func(event client.Event) { events = append(events, event) },
	)

	if len(capture.uploads) != 2 {
		t.Fatalf("uploads = %d, want 2: %+v", len(capture.uploads), capture.uploads)
	}
	first := capture.uploads[0]
	if first.kind != "file" || first.name != "out/score.json" {
		t.Fatalf("first upload = %+v", first)
	}
	if string(first.data) != `{"ok":true}` {
		t.Fatalf("first upload data = %q", first.data)
	}
	if capture.uploads[1].name != "notes.md" {
		t.Fatalf("second upload = %+v", capture.uploads[1])
	}
	if len(events) != 1 || events[0].Content == "" {
		t.Fatalf("archive event = %+v", events)
	}
}
