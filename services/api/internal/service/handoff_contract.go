package service

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Handoff v2 契约：模型自报 + daemon 机器校验的结果。服务端再做一遍 lenient
// 收敛——字段写错不拒收整棒，只丢弃坏条目；status 为空时按运行结果推导。

// HandoffSchemaV2 是契约文档的规范标识。envelope（schema/handoff_id/parents/
// from/created_at）只由平台在读取时注入，模型提交的内容一律不带信封。
const HandoffSchemaV2 = "hotpotato.handoff/2"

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

// HandoffParty 标识交接的发出方（from）。to 由路由决定，不进契约。
type HandoffParty struct {
	Kind string `json:"kind"` // agent | member | system
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

type HandoffArtifact struct {
	Path        string `json:"path"`
	Kind        string `json:"kind,omitempty"`
	Description string `json:"description,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Size        int64  `json:"size,omitempty"`
	Verified    bool   `json:"verified"`
	// HashStatus：hashed（已算 sha256）| skipped（>256MB 跳哈希，≠完整性已验证）。
	HashStatus string `json:"hash_status,omitempty"`
}

type HandoffCheck struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Evidence  string `json:"evidence,omitempty"`
	// Authority：self（模型自报，平台不背书）| daemon（平台实测，可重跑）| reviewer（人工复核）。
	Authority  string `json:"authority,omitempty"`
	ReRunnable bool   `json:"rerunnable,omitempty"`
}

// HandoffReview 是人工验收记录，由审核动作写入，形成「提交 ≠ 验收」的血缘。
type HandoffReview struct {
	Decision  string     `json:"decision"` // approved | returned
	Reviewer  string     `json:"reviewer,omitempty"`
	DecidedAt *time.Time `json:"decided_at,omitempty"`
	Note      string     `json:"note,omitempty"`
}

type HandoffContract struct {
	// envelope：平台元数据，读取时由服务端注入，存储列中不存在，
	// 模型提交时即使伪造也会在归一化时被剥掉。
	Schema    string         `json:"schema,omitempty"`
	HandoffID string         `json:"handoff_id,omitempty"`
	IssueID   string         `json:"issue_id,omitempty"`
	TurnID    string         `json:"turn_id,omitempty"`
	Parents   []string       `json:"parents,omitempty"`
	From      *HandoffParty  `json:"from,omitempty"`
	CreatedAt *time.Time     `json:"created_at,omitempty"`
	// body：模型自报 + daemon 机器校验。
	Status          string            `json:"status"`
	EffectiveStatus string            `json:"effective_status,omitempty"`
	BlockedBy       string            `json:"blocked_by,omitempty"`
	Confidence      string            `json:"confidence,omitempty"`
	Delivered       string            `json:"delivered,omitempty"`
	Artifacts       []HandoffArtifact `json:"artifacts"`
	Checks          []HandoffCheck    `json:"checks"`
	Review          *HandoffReview    `json:"review,omitempty"`
}

// DeriveEffectiveStatus 机器结论：自报状态 ∧ 机器校验。模型报 done 但有缺失
// 交付物或失败检查时降级为 partial；路由和下一棒只认 effective_status。
func (c *HandoffContract) DeriveEffectiveStatus() {
	effective := c.Status
	if effective == "" {
		effective = "done"
	}
	if effective == "done" {
		for _, artifact := range c.Artifacts {
			if !artifact.Verified {
				effective = "partial"
				break
			}
		}
	}
	if effective == "done" {
		for _, check := range c.Checks {
			if check.Status == "fail" {
				effective = "partial"
				break
			}
		}
	}
	c.EffectiveStatus = effective
}

// HydrateEnvelope 在读取路径给契约包上平台信封。存储列只有 body，
// 身份与血缘（handoff_id/parents/from/review）始终以数据库列为准。
func (c *HandoffContract) HydrateEnvelope(
	handoffID, issueID, turnID string,
	from HandoffParty, parents []string, createdAt time.Time,
) {
	c.Schema = HandoffSchemaV2
	c.HandoffID = handoffID
	c.IssueID = issueID
	c.TurnID = turnID
	c.From = &from
	c.Parents = parents
	if !createdAt.IsZero() {
		stamp := createdAt
		c.CreatedAt = &stamp
	}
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
	// 剥掉模型可能伪造的平台字段：信封与验收记录只能由服务端写入。
	c.Schema = ""
	c.HandoffID = ""
	c.IssueID = ""
	c.TurnID = ""
	c.Parents = nil
	c.From = nil
	c.CreatedAt = nil
	c.Review = nil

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
		hashStatus := artifact.HashStatus
		if hashStatus != "hashed" && hashStatus != "skipped" {
			hashStatus = ""
		}
		artifacts = append(artifacts, HandoffArtifact{
			Path:        truncateHandoffRunes(path, maxArtifactPathRunes),
			Kind:        truncateHandoffRunes(strings.TrimSpace(artifact.Kind), maxArtifactKindRunes),
			Description: truncateHandoffRunes(strings.TrimSpace(artifact.Description), maxArtifactDescRunes),
			SHA256:      strings.TrimSpace(artifact.SHA256),
			Size:        artifact.Size,
			Verified:    artifact.Verified,
			HashStatus:  hashStatus,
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
		authority := check.Authority
		if authority != "self" && authority != "daemon" && authority != "reviewer" {
			authority = "self"
		}
		checks = append(checks, HandoffCheck{
			Name:       name,
			Status:     status,
			Evidence:   truncateHandoffRunes(strings.TrimSpace(check.Evidence), maxCheckEvidenceRunes),
			Authority:  authority,
			ReRunnable: check.ReRunnable && authority == "daemon",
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
