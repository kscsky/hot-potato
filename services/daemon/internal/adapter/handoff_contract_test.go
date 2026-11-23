package adapter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeContractStatus(t *testing.T) {
	result := &Result{Status: "blocked", BlockedBy: ""}
	normalizeContract(result)
	if result.Status != "partial" {
		t.Fatalf("blocked 缺 blocked_by 应降级为 partial，实际 %q", result.Status)
	}

	result = &Result{Status: "blocked", BlockedBy: " 接口语义未定 "}
	normalizeContract(result)
	if result.Status != "blocked" || result.BlockedBy != "接口语义未定" {
		t.Fatalf("blocked 应保留，实际 status=%q blocked_by=%q", result.Status, result.BlockedBy)
	}

	result = &Result{Status: "weird"}
	normalizeContract(result)
	if result.Status != "" {
		t.Fatalf("非法 status 应清空由服务端推导，实际 %q", result.Status)
	}
}

func TestNormalizeContractArtifacts(t *testing.T) {
	long := make([]rune, 300)
	for i := range long {
		long[i] = 'x'
	}
	result := &Result{Artifacts: []ArtifactDraft{
		{Path: "docs/ORDER.md", Kind: "doc", Description: string(long)},
		{Path: "docs/ORDER.md"},                          // 重复
		{Path: "../outside.txt"},                         // 越界
		{Path: "/abs/path.txt"},                          // 绝对路径
		{Path: " ", Kind: "doc"},                         // 空路径
		{Path: "src\\order\\aggregate.go", Kind: "code"}, // Windows 分隔符归一
	}}
	normalizeContract(result)
	if len(result.Artifacts) != 2 {
		t.Fatalf("应保留 2 个合法交付物，实际 %d", len(result.Artifacts))
	}
	if result.Artifacts[0].Path != "docs/ORDER.md" {
		t.Fatalf("路径应保持，实际 %q", result.Artifacts[0].Path)
	}
	if got := len([]rune(result.Artifacts[0].Description)); got > maxArtifactDescRunes+1 {
		t.Fatalf("描述应截断到 %d 字（含省略号），实际 %d", maxArtifactDescRunes, got)
	}
	if result.Artifacts[1].Path != "src/order/aggregate.go" {
		t.Fatalf("Windows 分隔符应归一为斜杠，实际 %q", result.Artifacts[1].Path)
	}
}

func TestNormalizeContractChecks(t *testing.T) {
	result := &Result{Checks: []CheckDraft{
		{Name: "go test ./...", Status: "pass", Evidence: "42 通过"},
		{Name: "", Status: "pass"},
		{Name: "lint", Status: "weird"},
	}}
	normalizeContract(result)
	if len(result.Checks) != 2 {
		t.Fatalf("空名检查应丢弃，实际 %d 条", len(result.Checks))
	}
	if result.Checks[1].Status != "skip" {
		t.Fatalf("非法检查状态应归一为 skip，实际 %q", result.Checks[1].Status)
	}
	if result.Checks[0].Authority != "self" {
		t.Fatalf("模型自报检查应标记 authority=self，实际 %q", result.Checks[0].Authority)
	}
	if result.Checks[0].ReRunnable {
		t.Fatal("self 自报检查不可重跑，平台不背书")
	}
}

func TestVerifyArtifacts(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := []byte("# ORDER\n订单域设计\n")
	if err := os.WriteFile(filepath.Join(dir, "docs", "ORDER.md"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	result := &Result{Artifacts: []ArtifactDraft{
		{Path: "docs/ORDER.md", SHA256: "model-lied", Size: 999},
		{Path: "docs/MISSING.md"},
	}}
	verifyArtifacts(result, dir)

	got := result.Artifacts[0]
	if !got.Verified {
		t.Fatal("存在的文件应 verified=true")
	}
	if got.Size != int64(len(content)) {
		t.Fatalf("size 应为实测值 %d，实际 %d", len(content), got.Size)
	}
	if got.SHA256 == "model-lied" || len(got.SHA256) != 64 {
		t.Fatalf("sha256 应为 daemon 实测覆盖模型自报，实际 %q", got.SHA256)
	}
	if got.HashStatus != "hashed" {
		t.Fatalf("小文件应 hash_status=hashed，实际 %q", got.HashStatus)
	}
	if result.Artifacts[1].Verified {
		t.Fatal("不存在的文件应 verified=false")
	}
}

func TestVerifyArtifactsEmptyWorkDir(t *testing.T) {
	result := &Result{Artifacts: []ArtifactDraft{{Path: "a.txt"}}}
	verifyArtifacts(result, "")
	if result.Artifacts[0].Verified {
		t.Fatal("无运行目录时不应标记 verified")
	}
}

func TestNormalizeContractReclassifiesProcessFiles(t *testing.T) {
	result := &Result{Artifacts: []ArtifactDraft{
		{Path: "RECON_NOTES.md", Kind: "doc"},          // 结果文档，保留
		{Path: "collect_github.py", Kind: "code"},      // 脚本，按扩展名归入过程
		{Path: "github_repos.json", Kind: "asset"},     // 中间数据，按 kind 归入过程
		{Path: "logs/probe.log", Kind: "doc"},          // 日志目录，按前缀归入过程
		{Path: "dist/report.pdf", Kind: "build"},       // 构建产物，保留
		{Path: "src/order/aggregate.go", Kind: "code"}, // 编码任务源码交付，保留
	}}
	normalizeContract(result)

	if len(result.Artifacts) != 3 {
		t.Fatalf("应保留 3 个交付物，实际 %d: %+v", len(result.Artifacts), result.Artifacts)
	}
	if len(result.ProcessFiles) != 3 {
		t.Fatalf("应归入 3 个过程文件，实际 %d: %+v", len(result.ProcessFiles), result.ProcessFiles)
	}
	for _, file := range result.ProcessFiles {
		if !file.Reclassified {
			t.Fatalf("从交付物清单归入的过程文件应标 reclassified=true：%s", file.Path)
		}
	}
}

func TestNormalizeContractModelDeclaredProcessFiles(t *testing.T) {
	result := &Result{
		Artifacts: []ArtifactDraft{{Path: "docs/ORDER.md", Kind: "doc"}},
		ProcessFiles: []ArtifactDraft{
			{Path: "collect.py", Kind: "script"},
			{Path: "docs/ORDER.md"}, // 与交付物重复，应丢弃
		},
	}
	normalizeContract(result)
	if len(result.Artifacts) != 1 || len(result.ProcessFiles) != 1 {
		t.Fatalf("交付物/过程文件应各 1 个，实际 %d/%d", len(result.Artifacts), len(result.ProcessFiles))
	}
	if result.ProcessFiles[0].Reclassified {
		t.Fatal("模型直接申报的过程文件不应标 reclassified")
	}
}

func TestVerifyArtifactsCoversProcessFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "collect.py"), []byte("# collect\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result := &Result{ProcessFiles: []ArtifactDraft{
		{Path: "collect.py"},
		{Path: "missing.py"},
	}}
	verifyArtifacts(result, dir)
	if !result.ProcessFiles[0].Verified {
		t.Fatal("存在的过程文件应 verified=true")
	}
	if result.ProcessFiles[1].Verified {
		t.Fatal("缺失的过程文件应 verified=false")
	}
}
