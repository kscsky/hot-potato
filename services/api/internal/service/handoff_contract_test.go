package service

import (
	"testing"
	"time"
)

func TestNormalizeHandoffContractReclassifiesProcessFiles(t *testing.T) {
	contract := HandoffContract{
		Status: "done",
		Artifacts: []HandoffArtifact{
			{Path: "RECON_NOTES.md", Kind: "doc", Verified: true},
			{Path: "collect.py", Kind: "script", Verified: true},           // 脚本归入过程
			{Path: "data/github_repos.json", Kind: "asset"},                // 中间数据归入过程
			{Path: "../escape.sh"},                                         // 越界路径丢弃
			{Path: "C:/abs/path.md"},                                       // 绝对路径丢弃
			{Path: "src/order/aggregate.go", Kind: "code", Verified: true}, // 编码交付保留
		},
		ProcessFiles: []HandoffArtifact{
			{Path: "logs/probe.log", Kind: "log", Reclassified: true}, // 保留 daemon 标记
			{Path: "collect.py"}, // 与上面重复，丢弃
		},
	}
	normalizeHandoffContract(&contract)

	if len(contract.Artifacts) != 2 {
		t.Fatalf("应保留 2 个交付物，实际 %+v", contract.Artifacts)
	}
	for _, artifact := range contract.Artifacts {
		if artifact.Reclassified {
			t.Fatalf("交付物不应带 reclassified 标记：%s", artifact.Path)
		}
	}
	if len(contract.ProcessFiles) != 3 {
		t.Fatalf("应有 3 个过程文件，实际 %+v", contract.ProcessFiles)
	}
	byPath := map[string]HandoffArtifact{}
	for _, file := range contract.ProcessFiles {
		byPath[file.Path] = file
	}
	if !byPath["collect.py"].Reclassified || !byPath["data/github_repos.json"].Reclassified {
		t.Fatal("从交付物清单归入的过程文件应标 reclassified=true")
	}
	if !byPath["logs/probe.log"].Reclassified {
		t.Fatal("daemon 已打的 reclassified 标记应保留")
	}
}

func TestNormalizeHandoffContract(t *testing.T) {
	contract := HandoffContract{
		Status:    "blocked",
		Artifacts: []HandoffArtifact{{Path: "docs/ORDER.md"}, {Path: "docs/ORDER.md"}, {Path: " "}},
		Checks:    []HandoffCheck{{Name: "go test", Status: "weird"}, {Name: "", Status: "pass"}},
	}
	normalizeHandoffContract(&contract)
	if contract.Status != "partial" {
		t.Fatalf("blocked 缺 blocked_by 应降级 partial，实际 %q", contract.Status)
	}
	if len(contract.Artifacts) != 1 {
		t.Fatalf("重复与空路径应丢弃，实际 %d", len(contract.Artifacts))
	}
	if contract.Checks[0].Status != "skip" || len(contract.Checks) != 1 {
		t.Fatalf("非法检查状态应归一 skip 且空名丢弃，实际 %+v", contract.Checks)
	}
}

func TestNormalizeHandoffContractStripsForgedEnvelope(t *testing.T) {
	stamp := time.Now()
	contract := HandoffContract{
		Status:    "done",
		Schema:    "hotpotato.handoff/99",
		HandoffID: "forged",
		IssueID:   "forged",
		TurnID:    "forged",
		Parents:   []string{"forged"},
		From:      &HandoffParty{Kind: "agent", ID: "forged"},
		CreatedAt: &stamp,
		Review:    &HandoffReview{Decision: "approved", Reviewer: "forged"},
	}
	normalizeHandoffContract(&contract)
	if contract.Schema != "" || contract.HandoffID != "" || contract.IssueID != "" ||
		contract.TurnID != "" || contract.Parents != nil || contract.From != nil ||
		contract.CreatedAt != nil {
		t.Fatalf("模型伪造的信封应被剥掉，实际 %+v", contract)
	}
	if contract.Review != nil {
		t.Fatal("模型伪造的验收记录应被剥掉")
	}
}

func TestHandoffContractHydrateEnvelope(t *testing.T) {
	stamp := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	contract := HandoffContract{Status: "done"}
	contract.HydrateEnvelope(
		"h-1", "i-1", "t-2",
		HandoffParty{Kind: "agent", ID: "ag-1", Name: "小序"},
		[]string{"h-0"}, stamp,
	)
	if contract.Schema != HandoffSchemaV2 {
		t.Fatalf("schema 期望 %q，实际 %q", HandoffSchemaV2, contract.Schema)
	}
	if contract.HandoffID != "h-1" || contract.IssueID != "i-1" || contract.TurnID != "t-2" {
		t.Fatalf("信封身份不符，实际 %+v", contract)
	}
	if contract.From == nil || contract.From.Name != "小序" {
		t.Fatalf("from 未注入，实际 %+v", contract.From)
	}
	if len(contract.Parents) != 1 || contract.Parents[0] != "h-0" {
		t.Fatalf("parents 未注入，实际 %v", contract.Parents)
	}
	if contract.CreatedAt == nil || !contract.CreatedAt.Equal(stamp) {
		t.Fatalf("created_at 未注入，实际 %v", contract.CreatedAt)
	}
}

func TestHandoffContractIsZero(t *testing.T) {
	if !(HandoffContract{}).IsZero() {
		t.Fatal("空契约应 IsZero")
	}
	if (HandoffContract{Status: "done"}).IsZero() {
		t.Fatal("带 status 不应 IsZero")
	}
}

func TestHandoffContractDeriveEffectiveStatus(t *testing.T) {
	cases := []struct {
		name      string
		status    string
		artifacts []HandoffArtifact
		checks    []HandoffCheck
		want      string
	}{
		{"自报 done 全通过 → effective done", "done", []HandoffArtifact{{Path: "a.md", Verified: true}}, []HandoffCheck{{Name: "t", Status: "pass"}}, "done"},
		{"自报 done 有缺失 → partial", "done", []HandoffArtifact{{Path: "a.md", Verified: false}}, nil, "partial"},
		{"自报 done 有失败检查 → partial", "done", []HandoffArtifact{{Path: "a.md", Verified: true}}, []HandoffCheck{{Name: "t", Status: "fail"}}, "partial"},
		{"自报 blocked 不变", "blocked", nil, nil, "blocked"},
		{"自报 partial 不变", "partial", nil, nil, "partial"},
		{"自报空默认 done", "", []HandoffArtifact{{Path: "a.md", Verified: true}}, nil, "done"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := HandoffContract{Status: tc.status, Artifacts: tc.artifacts, Checks: tc.checks}
			c.DeriveEffectiveStatus()
			if c.EffectiveStatus != tc.want {
				t.Fatalf("effective_status 期望 %q，实际 %q", tc.want, c.EffectiveStatus)
			}
		})
	}
}

func TestHandoffContractVerifiedCount(t *testing.T) {
	contract := HandoffContract{Artifacts: []HandoffArtifact{
		{Path: "a", Verified: true},
		{Path: "b", Verified: false},
	}}
	verified, total := contract.VerifiedCount()
	if verified != 1 || total != 2 {
		t.Fatalf("实际 %d/%d", verified, total)
	}
}
