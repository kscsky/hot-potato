package service

import "testing"

func TestParseUnifiedDiffTracksLineNumbers(t *testing.T) {
	text := "diff --git a/a.txt b/a.txt\n" +
		"index 111..222 100644\n" +
		"--- a/a.txt\n" +
		"+++ b/a.txt\n" +
		"@@ -1,3 +1,3 @@\n" +
		" same\n" +
		"-old\n" +
		"+new\n" +
		" tail\n"
	lines, truncated := parseUnifiedDiff(text, 100)
	if truncated {
		t.Fatal("unexpected truncation")
	}
	if len(lines) != 9 {
		t.Fatalf("lines = %d", len(lines))
	}
	if lines[0].Kind != "meta" || lines[4].Kind != "hunk" {
		t.Fatalf("headers = %+v", lines[:5])
	}
	context := lines[5]
	if context.Kind != "context" || context.Text != "same" ||
		context.OldLine == nil || *context.OldLine != 1 ||
		context.NewLine == nil || *context.NewLine != 1 {
		t.Fatalf("context = %+v", context)
	}
	del := lines[6]
	if del.Kind != "del" || del.Text != "old" ||
		del.OldLine == nil || *del.OldLine != 2 || del.NewLine != nil {
		t.Fatalf("del = %+v", del)
	}
	add := lines[7]
	if add.Kind != "add" || add.Text != "new" ||
		add.NewLine == nil || *add.NewLine != 2 || add.OldLine != nil {
		t.Fatalf("add = %+v", add)
	}
}

func TestParseUnifiedDiffTruncates(t *testing.T) {
	lines, truncated := parseUnifiedDiff(
		"diff --git a/a b/a\n@@ -1 +1 @@\n-a\n+b\n", 2,
	)
	if !truncated {
		t.Fatal("expected truncation")
	}
	if len(lines) != 2 {
		t.Fatalf("lines = %d", len(lines))
	}
}
