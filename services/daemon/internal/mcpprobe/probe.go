// Package mcpprobe verifies an MCP server by speaking just enough of the
// protocol to list its tools: initialize, notifications/initialized,
// tools/list. Stdio transport uses newline-delimited JSON-RPC.
package mcpprobe

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"hotpotato/daemon/internal/process"
)

const (
	probeTimeout    = 15 * time.Second
	maxResponseSize = 1 << 20
)

type Config struct {
	Transport string
	Command   string
	URL       string
	Env       map[string]string
	Headers   map[string]string
}

// Tool is one entry of a server's tools/list response.
type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Probe connects to the server and returns its tools.
func Probe(ctx context.Context, cfg Config) ([]Tool, error) {
	switch cfg.Transport {
	case "stdio":
		return probeStdio(ctx, cfg)
	case "sse":
		return probeSSE(ctx, cfg)
	default:
		return nil, fmt.Errorf("暂不支持探测 %s 传输方式的 MCP 服务器", cfg.Transport)
	}
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func probeStdio(ctx context.Context, cfg Config) ([]Tool, error) {
	parts := strings.Fields(cfg.Command)
	if len(parts) == 0 {
		return nil, errors.New("启动命令为空")
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, parts[0], parts[1:]...)
	env := process.SafeEnv()
	for key, value := range cfg.Env {
		env = append(env, key+"="+value)
	}
	cmd.Env = env
	process.Configure(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("无法启动 MCP 服务器进程: %v", err)
	}
	defer func() {
		_ = stdin.Close()
		if cmd.Process != nil {
			process.KillTree(cmd.Process.Pid)
		}
		_ = cmd.Wait()
	}()

	reader := bufio.NewReaderSize(stdout, 64*1024)
	write := func(message rpcRequest) error {
		payload, err := json.Marshal(message)
		if err != nil {
			return err
		}
		if _, err := stdin.Write(append(payload, '\n')); err != nil {
			return fmt.Errorf("无法写入 MCP 服务器: %v", err)
		}
		return nil
	}
	call := func(id int, method string, params any) (json.RawMessage, error) {
		if err := write(rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params}); err != nil {
			return nil, err
		}
		for {
			line, err := readLine(reader)
			if err != nil {
				return nil, err
			}
			var response rpcResponse
			if err := json.Unmarshal(line, &response); err != nil {
				continue
			}
			if response.ID != id {
				continue
			}
			if response.Error != nil {
				return nil, fmt.Errorf("MCP 服务器返回错误: %s", response.Error.Message)
			}
			return response.Result, nil
		}
	}

	if _, err := call(1, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]string{"name": "hotpotato-probe", "version": "1"},
	}); err != nil {
		return nil, fmt.Errorf("MCP 初始化失败: %v", err)
	}
	if err := write(rpcRequest{JSONRPC: "2.0", Method: "notifications/initialized"}); err != nil {
		return nil, err
	}
	result, err := call(2, "tools/list", map[string]any{})
	if err != nil {
		return nil, fmt.Errorf("获取工具列表失败: %v", err)
	}

	var listing struct {
		Tools []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(result, &listing); err != nil {
		return nil, fmt.Errorf("工具列表响应无法解析: %v", err)
	}
	names := make([]Tool, 0, len(listing.Tools))
	for _, tool := range listing.Tools {
		if tool.Name != "" {
			names = append(names, Tool{Name: tool.Name, Description: tool.Description})
		}
	}
	return names, nil
}

// probeSSE speaks the MCP SSE transport: open the event stream, read the
// endpoint event to learn where to POST, then send initialize /
// notifications/initialized / tools/list and read responses off the stream.
func probeSSE(ctx context.Context, cfg Config) ([]Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	streamReq, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.URL, nil)
	if err != nil {
		return nil, err
	}
	streamReq.Header.Set("Accept", "text/event-stream")
	for key, value := range cfg.Headers {
		streamReq.Header.Set(key, value)
	}
	client := &http.Client{}
	stream, err := client.Do(streamReq)
	if err != nil {
		return nil, fmt.Errorf("无法连接 MCP SSE 端点: %v", err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("MCP SSE 端点返回状态 %d", stream.StatusCode)
	}

	type sseEvent struct {
		event string
		data  string
	}
	events := make(chan sseEvent, 16)
	go func() {
		defer close(events)
		scanner := bufio.NewScanner(stream.Body)
		scanner.Buffer(make([]byte, 64*1024), maxResponseSize)
		var event sseEvent
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case strings.HasPrefix(line, "event:"):
				event.event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			case strings.HasPrefix(line, "data:"):
				if event.data != "" {
					event.data += "\n"
				}
				event.data += strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			case line == "":
				if event.data != "" {
					events <- event
					event = sseEvent{}
				}
			}
		}
	}()

	// The first event carries the POST endpoint, usually a relative path.
	var endpointEvent sseEvent
	select {
	case endpointEvent = <-events:
		if endpointEvent.event != "endpoint" {
			return nil, fmt.Errorf("MCP SSE 首个事件应为 endpoint，收到 %q", endpointEvent.event)
		}
	case <-ctx.Done():
		return nil, fmt.Errorf("等待 MCP endpoint 事件超时: %v", ctx.Err())
	}
	postURL, err := url.Parse(cfg.URL)
	if err != nil {
		return nil, err
	}
	rel, err := url.Parse(endpointEvent.data)
	if err != nil {
		return nil, fmt.Errorf("MCP endpoint 地址无效: %v", err)
	}
	postURL = postURL.ResolveReference(rel)

	post := func(message any) error {
		payload, err := json.Marshal(message)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL.String(), bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		for key, value := range cfg.Headers {
			req.Header.Set(key, value)
		}
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode >= 400 {
			body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
			return fmt.Errorf("MCP 消息提交失败 (%d): %s", res.StatusCode, strings.TrimSpace(string(body)))
		}
		return nil
	}

	if err := post(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]string{"name": "hotpotato-probe", "version": "1"},
		},
	}); err != nil {
		return nil, fmt.Errorf("MCP 初始化失败: %v", err)
	}
	if err := post(map[string]any{
		"jsonrpc": "2.0", "method": "notifications/initialized",
	}); err != nil {
		return nil, err
	}
	if err := post(map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{},
	}); err != nil {
		return nil, fmt.Errorf("获取工具列表失败: %v", err)
	}

	for {
		select {
		case event, ok := <-events:
			if !ok {
				return nil, errors.New("MCP SSE 流在返回工具列表前关闭")
			}
			if event.event != "message" {
				continue
			}
			var response rpcResponse
			if err := json.Unmarshal([]byte(event.data), &response); err != nil {
				continue
			}
			if response.Error != nil {
				return nil, fmt.Errorf("MCP 服务器返回错误: %s", response.Error.Message)
			}
			if response.ID != 2 {
				continue
			}
			var listing struct {
				Tools []struct {
					Name        string `json:"name"`
					Description string `json:"description"`
				} `json:"tools"`
			}
			if err := json.Unmarshal(response.Result, &listing); err != nil {
				return nil, fmt.Errorf("工具列表响应无法解析: %v", err)
			}
			names := make([]Tool, 0, len(listing.Tools))
			for _, tool := range listing.Tools {
				if tool.Name != "" {
					names = append(names, Tool{Name: tool.Name, Description: tool.Description})
				}
			}
			return names, nil
		case <-ctx.Done():
			return nil, fmt.Errorf("MCP 探测超时: %v", ctx.Err())
		}
	}
}

func readLine(reader *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		fragment, isPrefix, err := reader.ReadLine()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, errors.New("MCP 服务器提前结束了连接")
			}
			return nil, err
		}
		line = append(line, fragment...)
		if len(line) > maxResponseSize {
			return nil, errors.New("MCP 服务器响应过大")
		}
		if !isPrefix {
			return line, nil
		}
	}
}
