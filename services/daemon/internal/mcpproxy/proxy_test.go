package mcpproxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWrapArgs(t *testing.T) {
	args := WrapArgs("/bin/daemon", []string{"a", "b"}, []string{"uvx", "srv"})
	want := "/bin/daemon mcp-proxy --allowed a,b -- uvx srv"
	if strings.Join(args, " ") != want {
		t.Fatalf("WrapArgs = %v", args)
	}
}

func TestFilterToolList(t *testing.T) {
	allowed := map[string]bool{"search": true}
	line := []byte(`{"jsonrpc":"2.0","id":7,"result":{"tools":[{"name":"search"},{"name":"write"}],"nextCursor":null}}`)
	var msg message
	if err := json.Unmarshal(line, &msg); err != nil {
		t.Fatal(err)
	}
	out := filterToolList(line, msg, allowed)
	var rewritten struct {
		ID     int `json:"id"`
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
			NextCursor any `json:"nextCursor"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &rewritten); err != nil {
		t.Fatalf("rewritten response invalid: %v (%s)", err, out)
	}
	if rewritten.ID != 7 || len(rewritten.Result.Tools) != 1 ||
		rewritten.Result.Tools[0].Name != "search" {
		t.Fatalf("unexpected filter result: %s", out)
	}

	// 无法解析的响应原样透传。
	garbage := []byte(`{"jsonrpc":"2.0","id":1,"result":{"unexpected":true}}`)
	var garbageMsg message
	if err := json.Unmarshal(garbage, &garbageMsg); err != nil {
		t.Fatal(err)
	}
	if got := filterToolList(garbage, garbageMsg, allowed); string(got) != string(garbage) {
		t.Fatalf("garbage should pass through, got %s", got)
	}
}

// TestHelperProcess doubles as the fake MCP server the proxy spawns.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_MCP_PROXY_STUB") != "1" {
		return
	}
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var msg struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		if json.Unmarshal(scanner.Bytes(), &msg) != nil || msg.Method == "" {
			continue
		}
		switch msg.Method {
		case "initialize":
			fmt.Printf(`{"jsonrpc":"2.0","id":%v,"result":{"protocolVersion":"2024-11-05"}}`+"\n", msg.ID)
		case "tools/list":
			fmt.Printf(`{"jsonrpc":"2.0","id":%v,"result":{"tools":[{"name":"search"},{"name":"write"}]}}`+"\n", msg.ID)
		case "tools/call":
			if msg.Params.Name == "write" {
				// 代理应拦截，永远不该到达这里。
				fmt.Printf(`{"jsonrpc":"2.0","id":%v,"error":{"code":-1,"message":"reached server"}}`+"\n", msg.ID)
			} else {
				fmt.Printf(`{"jsonrpc":"2.0","id":%v,"result":{"content":[{"type":"text","text":"ok"}]}}`+"\n", msg.ID)
			}
		}
	}
	os.Exit(0)
}

func readLine(t *testing.T, reader *bufio.Reader) []byte {
	t.Helper()
	line, err := reader.ReadBytes('\n')
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return bytes.TrimSpace(line)
}

func TestServeEndToEnd(t *testing.T) {
	self, _ := os.Executable()
	command := []string{self, "-test.run=TestHelperProcess"}
	t.Setenv("GO_MCP_PROXY_STUB", "1")

	proxyStdin, clientWriter := io.Pipe()
	clientReader, proxyStdout := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- serve(map[string]bool{"search": true}, command, proxyStdin, proxyStdout)
	}()

	reader := bufio.NewReader(clientReader)
	send := func(payload string) {
		t.Helper()
		if _, err := clientWriter.Write([]byte(payload + "\n")); err != nil {
			t.Fatalf("write: %v", err)
		}
	}

	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	if line := readLine(t, reader); !strings.Contains(string(line), `"id":1`) {
		t.Fatalf("initialize response = %s", line)
	}

	send(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	listLine := readLine(t, reader)
	var listing struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(listLine, &listing); err != nil {
		t.Fatalf("tools/list response invalid: %v (%s)", err, listLine)
	}
	if len(listing.Result.Tools) != 1 || listing.Result.Tools[0].Name != "search" {
		t.Fatalf("tools/list not filtered: %s", listLine)
	}

	// 未放行的工具在代理处被拒绝，不会到达服务器。
	send(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"write","arguments":{}}}`)
	denied := readLine(t, reader)
	if !strings.Contains(string(denied), "未在预检放行") ||
		strings.Contains(string(denied), "reached server") {
		t.Fatalf("denied response = %s", denied)
	}

	// 放行的工具正常透传。
	send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search","arguments":{}}}`)
	okLine := readLine(t, reader)
	if !strings.Contains(string(okLine), `"text":"ok"`) {
		t.Fatalf("allowed call response = %s", okLine)
	}

	_ = clientWriter.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not exit after client closed stdin")
	}
}
