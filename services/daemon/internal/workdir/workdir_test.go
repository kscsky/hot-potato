package workdir

import (
	"os"
	"path/filepath"
	"testing"

	"hotpotato/daemon/internal/adapter"
)

func TestSkillsFileIsWrittenReadOnlyAndCleanedUp(t *testing.T) {
	root := t.TempDir()
	dir, err := Prepare(root, adapter.Invocation{
		RunID:        "run-skills",
		IssueTitle:   "技能清理",
		TurnTitle:    "执行",
		TurnPosition: 1,
		AgentName:    "Bot",
		SkillsNote:   "## 可用技能\n### 检查\n先跑冒烟测试。\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "SKILLS.md")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o200 != 0 {
		t.Fatalf("skills file is writable: %v", info.Mode().Perm())
	}
	if err := RemoveSkills(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("skills file still exists: %v", err)
	}
	if err := RemoveSkills(dir); err != nil {
		t.Fatalf("second cleanup = %v", err)
	}
}
