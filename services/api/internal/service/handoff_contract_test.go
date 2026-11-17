package service

import "testing"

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
