package service

import (
	"strings"
	"unicode/utf8"
)

// Handoff v2 契约：模型自报 + daemon 机器校验的结果。服务端再做一遍 lenient
// 收敛——字段写错不拒收整棒，只丢弃坏条目；status 为空时按运行结果推导。

const (
	maxContractArtifacts     = 50
	maxContractChecks        = 20
	maxArtifactPathRunes     = 300
	maxArtifactDescRunes     = 220
	maxArtifactKindRunes     = 30
	maxCheckNameRunes        = 100
	maxCheckEvidenceRunes    = 500
	maxBlockedByRunes        = 500
)

type HandoffArtifact struct {
	Path        string `json:"path"`
	Kind        string `json:"kind,omitempty"`
	Description string `json:"description,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Size        int64  `json:"size,omitempty"`
	Verified    bool   `json:"verified"`
}

type HandoffCheck struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Evidence   string `json:"evidence,omitempty"`
	ReRunnable bool   `json:"rerunnable,omitempty"`
}

type HandoffContract struct {
	Status     string           `json:"status"`
	BlockedBy  string           `json:"blocked_by,omitempty"`
	Confidence string           `json:"confidence,omitempty"`
	Delivered  string           `json:"delivered,omitempty"`
	Artifacts  []HandoffArtifact `json:"artifacts"`
	Checks     []HandoffCheck   `json:"checks"`
}

// IsZero 判断是否为 v1 交接（没有任何 v2 字段），DTO 层据此省略 contract。
func (c HandoffContract) IsZero() bool {
	return c.Status == "" && c.BlockedBy == "" && c.Confidence == "" &&
		len(c.Artifacts) == 0 && len(c.Checks) == 0
}

// VerifiedCount 返回机器校验通过的交付物数，供 UI 展示「校验 3/4」。
func (c HandoffContract) VerifiedCount() (verified, total int) {
	total = len(c.Artifacts)
	for _, artifact := range c.Artifacts {
		if artifact.Verified {
			verified++
		}
	}
	return verified, total
}

func normalizeHandoffContract(c *HandoffContract) {
	switch c.Status {
	case "done", "partial", "blocked":
	default:
		c.Status = ""
	}
	c.BlockedBy = truncateHandoffRunes(c.BlockedBy, maxBlockedByRunes)
	if c.Status == "blocked" && c.BlockedBy == "" {
		c.Status = "partial"
	}
	switch c.Confidence {
	case "high", "medium", "low":
	default:
		c.Confidence = ""
	}

	artifacts := make([]HandoffArtifact, 0, len(c.Artifacts))
	seen := map[string]bool{}
	for _, artifact := range c.Artifacts {
		path := strings.TrimSpace(artifact.Path)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		artifacts = append(artifacts, HandoffArtifact{
			Path:        truncateHandoffRunes(path, maxArtifactPathRunes),
			Kind:        truncateHandoffRunes(strings.TrimSpace(artifact.Kind), maxArtifactKindRunes),
			Description: truncateHandoffRunes(strings.TrimSpace(artifact.Description), maxArtifactDescRunes),
			SHA256:      strings.TrimSpace(artifact.SHA256),
			Size:        artifact.Size,
			Verified:    artifact.Verified,
		})
		if len(artifacts) >= maxContractArtifacts {
			break
		}
	}
	c.Artifacts = artifacts

	checks := make([]HandoffCheck, 0, len(c.Checks))
	for _, check := range c.Checks {
		name := truncateHandoffRunes(strings.TrimSpace(check.Name), maxCheckNameRunes)
		if name == "" {
			continue
		}
		status := check.Status
		if status != "pass" && status != "fail" && status != "skip" {
			status = "skip"
		}
		checks = append(checks, HandoffCheck{
			Name:       name,
			Status:     status,
			Evidence:   truncateHandoffRunes(strings.TrimSpace(check.Evidence), maxCheckEvidenceRunes),
			ReRunnable: check.ReRunnable,
		})
		if len(checks) >= maxContractChecks {
			break
		}
	}
	c.Checks = checks
}

func truncateHandoffRunes(value string, max int) string {
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	runes := []rune(value)
	return string(runes[:max-1]) + "…"
}
