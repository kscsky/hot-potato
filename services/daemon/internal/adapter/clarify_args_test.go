package adapter

import (
	"reflect"
	"testing"
)

func TestClarifyReadOnlyArgsClaude(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "replace variadic allowedTools",
			args: []string{"-p", "--output-format", "stream-json", "--allowedTools", "Bash Read Write", "--permission-mode", "acceptEdits"},
			want: []string{"-p", "--output-format", "stream-json", "--allowedTools", clarifyReadOnlyTools, "--permission-mode", "acceptEdits"},
		},
		{
			name: "replace equals form",
			args: []string{"-p", "--allowedTools=Bash Write"},
			want: []string{"-p", "--allowedTools=" + clarifyReadOnlyTools},
		},
		{
			name: "insert before permission-mode",
			args: []string{"-p", "--permission-mode", "acceptEdits"},
			want: []string{"-p", "--allowedTools", clarifyReadOnlyTools, "--permission-mode", "acceptEdits"},
		},
		{
			name: "append with terminator when no whitelist",
			args: []string{"-p"},
			want: []string{"-p", "--allowedTools", clarifyReadOnlyTools, "--permission-mode", "plan"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := clarifyReadOnlyArgs("claude", tc.args)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestClarifyReadOnlyArgsCodex(t *testing.T) {
	got := clarifyReadOnlyArgs("codex", []string{"exec", "--json"})
	want := []string{"exec", "--json", "--sandbox", "read-only"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	got = clarifyReadOnlyArgs("codex", []string{"exec", "--sandbox", "workspace-write"})
	want = []string{"exec", "--sandbox", "read-only"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	got = clarifyReadOnlyArgs("codex", []string{"exec", "--sandbox=danger-full-access"})
	want = []string{"exec", "--sandbox=read-only"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestClarifyReadOnlyArgsUnknownAdapterUnchanged(t *testing.T) {
	args := []string{"run", "--mode", "json"}
	if got := clarifyReadOnlyArgs("deepseek", args); !reflect.DeepEqual(got, args) {
		t.Fatalf("got %v, want %v", got, args)
	}
}
