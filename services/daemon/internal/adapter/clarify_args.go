package adapter

import "strings"

var clarifyReadOnlyTools = "Read Glob Grep WebFetch WebSearch"

// clarifyReadOnlyArgs restricts a clarify/preflight invocation to read-only
// tooling. Variadic flags such as --allowedTools must keep a non-variadic
// flag after them, because the prompt is appended last and would otherwise be
// swallowed as a flag value.
func clarifyReadOnlyArgs(id string, args []string) []string {
	switch id {
	case "claude":
		return claudeClarifyArgs(args)
	case "codex":
		return codexClarifyArgs(args)
	default:
		return args
	}
}

func claudeClarifyArgs(args []string) []string {
	out := make([]string, 0, len(args)+4)
	replaced := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--allowedTools" || arg == "--allowed-tools" {
			// Drop the flag and its variadic values, then re-add the flag with
			// the read-only set.
			for index+1 < len(args) && !strings.HasPrefix(args[index+1], "--") {
				index++
			}
			out = append(out, arg, clarifyReadOnlyTools)
			replaced = true
			continue
		}
		if strings.HasPrefix(arg, "--allowedTools=") || strings.HasPrefix(arg, "--allowed-tools=") {
			name := strings.SplitN(arg, "=", 2)[0]
			out = append(out, name+"="+clarifyReadOnlyTools)
			replaced = true
			continue
		}
		out = append(out, arg)
	}
	if replaced {
		return out
	}
	// No tool whitelist configured: insert one and terminate it with a
	// non-variadic flag so the appended prompt stays the prompt.
	insertAt := len(out)
	for index, arg := range out {
		if arg == "--permission-mode" || strings.HasPrefix(arg, "--permission-mode=") {
			insertAt = index
			break
		}
	}
	result := make([]string, 0, len(out)+4)
	result = append(result, out[:insertAt]...)
	result = append(result, "--allowedTools", clarifyReadOnlyTools)
	if insertAt == len(out) {
		result = append(result, "--permission-mode", "plan")
	}
	return append(result, out[insertAt:]...)
}

// applyModelArg appends a --model override after the configured args; the
// trailing --permission-mode keeps it safe from variadic flags, and the
// prompt is appended later so it stays the prompt.
func applyModelArg(args []string, model string) []string {
	model = strings.TrimSpace(model)
	if model == "" {
		return args
	}
	out := append(append([]string{}, args...), "--model", model)
	return out
}

func codexClarifyArgs(args []string) []string {
	out := make([]string, 0, len(args)+2)
	replaced := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if (arg == "--sandbox" || arg == "-s") && index+1 < len(args) {
			out = append(out, arg, "read-only")
			index++
			replaced = true
			continue
		}
		if strings.HasPrefix(arg, "--sandbox=") {
			out = append(out, "--sandbox=read-only")
			replaced = true
			continue
		}
		out = append(out, arg)
	}
	if !replaced {
		out = append(out, "--sandbox", "read-only")
	}
	return out
}
