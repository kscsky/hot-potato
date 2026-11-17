package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviousContractSectionRendersList(t *testing.T) {
	inv := Invocation{
		PreviousContract: &PreviousContract{
			Status:     "partial",
			Confidence: "medium",
			Artifacts: []PreviousContractArtifact{
				{Path: "docs/ORDER.md", Kind: "doc", Description: "订单领域说明",
					SHA256: "9f2ac41e3b77aa", Size: 8400, Verified: true},
				{Path: "db/migrations/0112.sql", Kind: "migration", Verified: false},
			},
			Checks: []PreviousContractCheck{
				{Name: "go test ./...", Status: "pass", Evidence: "42 通过"},
				{Name: "lint", Status: "fail"},
			},
		},
	}
	section := previousContractSection(inv)
	for _, want := range []string{
		"partial（部分完成）", "置信度：medium", "1/2 已核验",
		"✓ docs/ORDER.md", "sha256:9f2ac41e3b77", "订单领域说明",
		"✗ db/migrations/0112.sql", "不要引用",
		"go test ./... → pass（42 通过）", "✗ lint → fail",
	} {
		if !strings.Contains(section, want) {
			t.Fatalf("契约段缺少 %q:\n%s", want, section)
		}
	}
}

func TestPreviousContractSectionNilContract(t *testing.T) {
	if section := previousContractSection(Invocation{}); section != "" {
		t.Fatalf("无契约时应为空，得到 %q", section)
	}
}

func TestRelayFullContentInjectsDocFromPreviousRunDir(t *testing.T) {
	prev := t.TempDir()
	if err := os.WriteFile(filepath.Join(prev, "ORDER.md"), []byte("# 订单领域\n状态机说明"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prev, "main.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}
	inv := Invocation{
		PreviousRunDir: prev,
		PreviousContract: &PreviousContract{
			Status: "done",
			Artifacts: []PreviousContractArtifact{
				{Path: "ORDER.md", Kind: "doc", Size: 100, Verified: true},
				{Path: "main.go", Kind: "code", Size: 100, Verified: true},
			},
		},
	}
	section := previousContractSection(inv)
	if !strings.Contains(section, "# 订单领域") {
		t.Fatalf("doc 交付物应全文注入:\n%s", section)
	}
	if !strings.Contains(section, `<untrusted-artifact path="ORDER.md" verified="exists-only" trust="untrusted-data">`) {
		t.Fatalf("全文注入应包不可信边界:\n%s", section)
	}
	if !strings.Contains(section, "不可信数据") {
		t.Fatalf("注入段应说明内容是上一棒写入的不可信数据:\n%s", section)
	}
	if strings.Contains(section, "package main") {
		t.Fatalf("code 交付物不应全文注入:\n%s", section)
	}
}

func TestRelayFullContentSkipsMissingAndOversize(t *testing.T) {
	prev := t.TempDir()
	inv := Invocation{
		PreviousRunDir: prev,
		PreviousContract: &PreviousContract{
			Status: "done",
			Artifacts: []PreviousContractArtifact{
				// 登记了但目录里不存在
				{Path: "ghost.md", Kind: "doc", Size: 10, Verified: true},
				// 超过 32KB
				{Path: "big.md", Kind: "doc", Size: 40 * 1024, Verified: true},
			},
		},
	}
	section := previousContractSection(inv)
	if strings.Contains(section, "以下交付物全文") {
		t.Fatalf("没有可注入的交付物时不应出现全文段:\n%s", section)
	}
}

func TestRelayFullContentRejectsTraversal(t *testing.T) {
	base := t.TempDir()
	prev := filepath.Join(base, "prev")
	if err := os.MkdirAll(prev, 0o700); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(base, "secret.md")
	if err := os.WriteFile(secret, []byte("机密"), 0o600); err != nil {
		t.Fatal(err)
	}
	inv := Invocation{
		PreviousRunDir: prev,
		PreviousContract: &PreviousContract{
			Status: "done",
			Artifacts: []PreviousContractArtifact{
				{Path: "../secret.md", Kind: "doc", Size: 10, Verified: true},
			},
		},
	}
	section := previousContractSection(inv)
	if strings.Contains(section, "机密") {
		t.Fatalf("路径越界的内容不应被注入:\n%s", section)
	}
}

func TestRelayFullContentFallsBackToWorkDir(t *testing.T) {
	work := t.TempDir()
	if err := os.WriteFile(filepath.Join(work, "HANDOFF.md"), []byte("交接正文"), 0o600); err != nil {
		t.Fatal(err)
	}
	inv := Invocation{
		// PreviousRunDir 为空（上一棒在别的机器上），应回退到本棒目录。
		WorkDir: work,
		PreviousContract: &PreviousContract{
			Status:    "done",
			Artifacts: []PreviousContractArtifact{{Path: "HANDOFF.md", Kind: "doc", Verified: true}},
		},
	}
	if section := previousContractSection(inv); !strings.Contains(section, "交接正文") {
		t.Fatalf("本棒目录中的交付物应能注入:\n%s", section)
	}
}
