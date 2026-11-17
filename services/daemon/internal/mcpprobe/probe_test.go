package mcpprobe

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// TestHelperProcess is not a test: Probe spawns this test binary with
// GO_MCP_STUB=1, and the stub speaks newline-delimited JSON-RPC on stdio.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_MCP_STUB") != "1" {
		return
	}
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var request map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			continue
		}
		method, _ := request["method"].(string)
		id, hasID := request["id"]
		switch {
		case method == "initialize" && hasID:
			writeRPC(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]string{"name": "stub", "version": "1"},
			}})
		case method == "notifications/initialized":
			// Notification: no response.
		case method == "tools/list" && hasID:
			writeRPC(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
				"tools": []map[string]string{{"name": "search"}, {"name": "fetch"}},
			}})
		case hasID:
			writeRPC(map[string]any{"jsonrpc": "2.0", "id": id,
				"error": map[string]any{"code": -32601, "message": "unknown method"}})
		}
	}
	os.Exit(0)
}

func writeRPC(message map[string]any) {
	payload, _ := json.Marshal(message)
	fmt.Fprintf(os.Stdout, "%s\n", payload)
}

func stubConfig() Config {
	self, _ := os.Executable()
	return Config{
		Transport: "stdio",
		Command:   self + " -test.run=TestHelperProcess",
		Env:       map[string]string{"GO_MCP_STUB": "1"},
	}
}

func TestProbeListsTools(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	tools, err := Probe(ctx, stubConfig())
	if err != nil {
		t.Fatalf("probe failed: %v", err)
	}
	if len(tools) != 2 || tools[0].Name != "search" || tools[1].Name != "fetch" {
		t.Fatalf("unexpected tools: %v", tools)
	}
}

func TestProbeRejectsUnsupportedTransport(t *testing.T) {
	_, err := Probe(context.Background(), Config{Transport: "http", URL: "http://127.0.0.1/"})
	if err == nil {
		t.Fatal("expected unsupported transport error")
	}
}

func TestProbeRejectsEmptyCommand(t *testing.T) {
	_, err := Probe(context.Background(), Config{Transport: "stdio"})
	if err == nil {
		t.Fatal("expected empty command error")
	}
}

// TestProbeSSEListsTools stands up a local SSE stub: GET /sse streams an
// endpoint event followed by JSON-RPC message events; POSTs to the endpoint
// drive the responses.
func TestProbeSSEListsTools(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/sse" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("response writer does not flush")
			return
		}
		fmt.Fprintf(w, "event: endpoint\ndata: /messages\n\n")
		flusher.Flush()
		fmt.Fprintf(w, "event: message\ndata: %s\n\n", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05","capabilities":{},"serverInfo":{"name":"stub","version":"1"}}}`)
		flusher.Flush()
		fmt.Fprintf(w, "event: message\ndata: %s\n\n", `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"search"},{"name":"fetch"}]}}`)
		flusher.Flush()
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tools, err := Probe(ctx, Config{Transport: "sse", URL: server.URL + "/sse"})
	if err != nil {
		t.Fatalf("sse probe failed: %v", err)
	}
	if len(tools) != 2 || tools[0].Name != "search" || tools[1].Name != "fetch" {
		t.Fatalf("unexpected tools: %v", tools)
	}
}
