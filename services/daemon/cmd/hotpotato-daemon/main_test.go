package main

import "testing"

func TestContainerExecutableName(t *testing.T) {
	cases := map[string]string{
		`C:\Users\Administrator\.local\bin\claude.exe`: "claude",
		`D:\node\node_global\codex.cmd`:                "codex",
		`D:\node\node_global\gemini.CMD`:               "gemini",
		`D:\node\node_global\dsh`:                      "dsh",
		`D:\tools\pi.bat`:                              "pi",
	}
	for input, want := range cases {
		if got := containerExecutableName(input); got != want {
			t.Fatalf("containerExecutableName(%q) = %q, want %q", input, got, want)
		}
	}
}
