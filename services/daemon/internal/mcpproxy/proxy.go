// Package mcpproxy implements the `hotpotato-daemon mcp-proxy` subcommand: a
// stdio JSON-RPC filter placed between the agent CLI and an MCP server during
// clarify/precheck invocations. It rewrites tools/list responses down to the
// operator-configured allowlist and rejects tools/call for anything else, so
// precheck sessions can use exactly the MCP tools the operator allowed.
package mcpproxy

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"hotpotato/daemon/internal/process"
)

const maxMessageSize = 4 << 20

// AuditEnvVar names the environment variable pointing at the JSONL audit file
// the proxy appends to; the loop turns it into a run-log summary event.
const AuditEnvVar = "HP_MCP_AUDIT_FILE"

// AuditFileName is the audit file name inside the run workdir.
const AuditFileName = ".hotpotato-mcp-audit.jsonl"

// WrapArgs rewrites a stdio server command so it runs through the proxy with
// the given allowlist. self is the daemon executable (os.Executable()).
func WrapArgs(self string, allowed []string, command []string) []string {
	args := []string{self, "mcp-proxy", "--allowed", strings.Join(allowed, ","), "--"}
	return append(args, command...)
}

// Run is the entry point for the subcommand; args are everything after
// "mcp-proxy". Returns the process exit code.
func Run(args []string) int {
	allowed, command, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mcp-proxy:", err)
		return 2
	}
	if err := serve(allowed, command, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mcp-proxy:", err)
		return 1
	}
	return 0
}

func parseArgs(args []string) (map[string]bool, []string, error) {
	allowed := map[string]bool{}
	var command []string
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--allowed":
			if index+1 >= len(args) {
				return nil, nil, errors.New("--allowed 缺少参数")
			}
			index++
			for _, name := range strings.Split(args[index], ",") {
				if name = strings.TrimSpace(name); name != "" {
					allowed[name] = true
				}
			}
		case "--":
			command = args[index+1:]
			index = len(args)
		default:
			return nil, nil, fmt.Errorf("未知参数 %q", args[index])
		}
	}
	if len(command) == 0 {
		return nil, nil, errors.New("缺少要代理的服务器命令（-- 之后）")
	}
	return allowed, command, nil
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

func serve(allowed map[string]bool, command []string, stdin io.Reader, stdout io.Writer) error {
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Env = os.Environ()
	process.Configure(cmd)
	childIn, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	childOut, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("无法启动 MCP 服务器进程: %v", err)
	}

	audit := newAuditor(os.Getenv(AuditEnvVar))

	var clientOutMu sync.Mutex
	writeClient := func(payload []byte) error {
		clientOutMu.Lock()
		defer clientOutMu.Unlock()
		_, err := stdout.Write(append(payload, '\n'))
		return err
	}

	toolListIDs := map[string]bool{}
	var idsMu sync.Mutex

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		// server -> client: filter tools/list responses.
		defer wg.Done()
		reader := bufio.NewReaderSize(childOut, 64*1024)
		for {
			line, err := readMessage(reader)
			if err != nil {
				return
			}
			out := line
			var msg message
			if json.Unmarshal(line, &msg) == nil && len(msg.ID) > 0 {
				key := string(msg.ID)
				idsMu.Lock()
				tracked := toolListIDs[key]
				if tracked {
					delete(toolListIDs, key)
				}
				idsMu.Unlock()
				if tracked {
					out = filterToolList(line, msg, allowed)
				}
			}
			if writeClient(out) != nil {
				return
			}
		}
	}()

	// client -> server: reject tools/call outside the allowlist.
	reader := bufio.NewReaderSize(stdin, 64*1024)
	for {
		line, err := readMessage(reader)
		if err != nil {
			break
		}
		var msg message
		if json.Unmarshal(line, &msg) == nil && msg.Method != "" {
			switch msg.Method {
			case "tools/list":
				if len(msg.ID) > 0 {
					idsMu.Lock()
					toolListIDs[string(msg.ID)] = true
					idsMu.Unlock()
				}
			case "tools/call":
				name := callName(msg.Params)
				if !allowed[name] {
					audit.record(name, false)
					rejection, buildErr := buildCallDenied(msg.ID, name)
					if buildErr == nil {
						if writeClient(rejection) != nil {
							break
						}
						continue
					}
				}
				audit.record(name, true)
			}
		}
		if _, err := childIn.Write(append(line, '\n')); err != nil {
			break
		}
	}

	_ = childIn.Close()
	wg.Wait()
	audit.close()
	if cmd.Process != nil {
		process.KillTree(cmd.Process.Pid)
	}
	_ = cmd.Wait()
	return nil
}

func readMessage(reader *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		fragment, isPrefix, err := reader.ReadLine()
		if err != nil {
			return nil, err
		}
		line = append(line, fragment...)
		if len(line) > maxMessageSize {
			return nil, errors.New("MCP 消息过大")
		}
		if !isPrefix {
			return line, nil
		}
	}
}

func callName(params json.RawMessage) string {
	var payload struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(params, &payload)
	return payload.Name
}

func buildCallDenied(id json.RawMessage, name string) ([]byte, error) {
	return json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      json.RawMessage(id),
		"error": map[string]any{
			"code":    -32601,
			"message": fmt.Sprintf("工具 %s 未在预检放行清单中，已被 Hot Potato 拦截。", name),
		},
	})
}

// filterToolList rewrites a tools/list response so only allowlisted tools are
// visible to the agent. Unparseable payloads pass through untouched.
func filterToolList(line []byte, msg message, allowed map[string]bool) []byte {
	var result struct {
		Tools []json.RawMessage `json:"tools"`
	}
	var rawResult map[string]json.RawMessage
	if err := json.Unmarshal(msg.Result, &rawResult); err != nil {
		return line
	}
	toolsRaw, ok := rawResult["tools"]
	if !ok {
		return line
	}
	if err := json.Unmarshal(toolsRaw, &result.Tools); err != nil {
		return line
	}
	kept := make([]json.RawMessage, 0, len(result.Tools))
	for _, toolRaw := range result.Tools {
		var tool struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(toolRaw, &tool) != nil {
			continue
		}
		if allowed[tool.Name] {
			kept = append(kept, toolRaw)
		}
	}
	newTools, err := json.Marshal(kept)
	if err != nil {
		return line
	}
	rawResult["tools"] = newTools
	newResult, err := json.Marshal(rawResult)
	if err != nil {
		return line
	}
	updated, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      json.RawMessage(msg.ID),
		"result":  json.RawMessage(newResult),
	})
	if err != nil {
		return line
	}
	return updated
}

type auditEvent struct {
	At      time.Time `json:"at"`
	Tool    string    `json:"tool"`
	Allowed bool      `json:"allowed"`
}

type auditor struct {
	mu   sync.Mutex
	file *os.File
}

func newAuditor(path string) *auditor {
	a := &auditor{}
	if path == "" {
		return a
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return a
	}
	a.file = file
	return a
}

func (a *auditor) record(tool string, allowed bool) {
	if a.file == nil {
		return
	}
	payload, err := json.Marshal(auditEvent{At: time.Now(), Tool: tool, Allowed: allowed})
	if err != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	_, _ = a.file.Write(append(payload, '\n'))
}

func (a *auditor) close() {
	if a.file != nil {
		_ = a.file.Close()
	}
}
