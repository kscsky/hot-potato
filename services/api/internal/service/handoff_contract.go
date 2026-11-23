package service

import (
	"path"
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
	maxContractArtifacts    = 50
	maxContractProcessFiles = 100
	maxContractChecks       = 20
	maxArtifactPathRunes    = 300
	maxArtifactDescRunes    = 220
	maxArtifactKindRunes    = 30
	maxCheckNameRunes       = 100
	maxCheckEvidenceRunes   = 500
	maxBlockedByRunes       = 500
)

// 交付物口径与 daemon 侧 adapter/handoff_contract.go 保持一致：交付物是面向人的
// 最终结果（结论/报告/文档/最终数据/构建产物）；脚本、中间数据、日志归入
// process_files 留档，不参与验收。服务端重新归一化时按同样规则兜底，防止老
// daemon 或异常客户端把脚本直接写进交付物清单。
var processFileExts = map[string]bool{
	".py": true, ".sh": true, ".ps1": true, ".bat": true, ".cmd": true,
	".mjs": true, ".log": true, ".tmp": true, ".lock": true,
}

var processFileKinds = map[string]bool{
	"script": true, "log": true, "intermediate": true,
	"temp": true, "cache": true, "tool": true, "asset": true, "raw": true,
	// 不收 "code"：编码任务的交付物常以 kind=code 声明源码文件。
}

var processFilePrefixes = []string{"logs/", "tmp/", ".cache/", "node_modules/"}

func isProcessFile(filePath, kind string) bool {
	if processFileKinds[strings.ToLower(strings.TrimSpace(kind))] {
		return true
	}
	if processFileExts[strings.ToLower(path.Ext(filePath))] {
		return true
	}
	lowered := strings.ToLower(filePath)
	for _, prefix := range processFilePrefixes {
		if strings.HasPrefix(lowered, prefix) {
			return true
		}
	}
	return false
}

// normalizeArtifactPath 与 daemon 侧一致的防御：只接受运行目录内的相对路径，
// 绝对路径、盘符与越界路径一律拒绝。
func normalizeArtifactPath(raw string) (string, bool) {
	trimmed := strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/")
	if trimmed == "" || path.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") {
		return "", false
	}
	if len(trimmed) >= 2 && trimmed[1] == ':' &&
		(trimmed[0] >= 'a' && trimmed[0] <= 'z' || trimmed[0] >= 'A' && trimmed[0] <= 'Z') {
		return "", false
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false
	}
	return cleaned, true
}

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
	// Reclassified：模型申报成交付物、daemon 按规则自动归入过程文件。
	Reclassified bool `json:"reclassified,omitempty"`
}

type HandoffCheck struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Evidence string `json:"evidence,omitempty"`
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
	Schema    string        `json:"schema,omitempty"`
	HandoffID string        `json:"handoff_id,omitempty"`
	IssueID   string        `json:"issue_id,omitempty"`
	TurnID    string        `json:"turn_id,omitempty"`
	Parents   []string      `json:"parents,omitempty"`
	From      *HandoffParty `json:"from,omitempty"`
	CreatedAt *time.Time    `json:"created_at,omitempty"`
	// body：模型自报 + daemon 机器校验。
	Status          string            `json:"status"`
	EffectiveStatus string            `json:"effective_status,omitempty"`
	BlockedBy       string            `json:"blocked_by,omitempty"`
	Confidence      string            `json:"confidence,omitempty"`
	Delivered       string            `json:"delivered,omitempty"`
	Artifacts       []HandoffArtifact `json:"artifacts"`
	// ProcessFiles：过程文件（脚本/中间数据/日志），留档可查但不参与验收、
	// 不计入机器核验统计，也不影响 effective_status。
	ProcessFiles []HandoffArtifact `json:"process_files,omitempty"`
	Checks       []HandoffCheck    `json:"checks"`
	Review       *HandoffReview    `json:"review,omitempty"`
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
		len(c.Artifacts) == 0 && len(c.ProcessFiles) == 0 && len(c.Checks) == 0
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

	normalizeEntry := func(artifact HandoffArtifact) HandoffArtifact {
		hashStatus := artifact.HashStatus
		if hashStatus != "hashed" && hashStatus != "skipped" {
			hashStatus = ""
		}
		return HandoffArtifact{
			Path:         truncateHandoffRunes(artifact.Path, maxArtifactPathRunes),
			Kind:         truncateHandoffRunes(strings.TrimSpace(artifact.Kind), maxArtifactKindRunes),
			Description:  truncateHandoffRunes(strings.TrimSpace(artifact.Description), maxArtifactDescRunes),
			SHA256:       strings.TrimSpace(artifact.SHA256),
			Size:         artifact.Size,
			Verified:     artifact.Verified,
			HashStatus:   hashStatus,
			Reclassified: artifact.Reclassified,
		}
	}

	artifacts := make([]HandoffArtifact, 0, len(c.Artifacts))
	processFiles := make([]HandoffArtifact, 0, len(c.ProcessFiles))
	seen := map[string]bool{}
	// 交付物口径优先：先收交付物清单，混进来的脚本/中间数据按规则归入过程
	// 文件；再收模型直接申报的过程文件。daemon 已分类过，这里是服务端兜底。
	for _, artifact := range c.Artifacts {
		path, ok := normalizeArtifactPath(artifact.Path)
		if !ok || seen[path] {
			continue
		}
		seen[path] = true
		entry := normalizeEntry(artifact)
		entry.Path = path
		if isProcessFile(path, artifact.Kind) {
			if len(processFiles) >= maxContractProcessFiles {
				continue
			}
			entry.Reclassified = true
			processFiles = append(processFiles, entry)
			continue
		}
		entry.Reclassified = false
		artifacts = append(artifacts, entry)
		if len(artifacts) >= maxContractArtifacts {
			break
		}
	}
	for _, file := range c.ProcessFiles {
		path, ok := normalizeArtifactPath(file.Path)
		if !ok || seen[path] {
			continue
		}
		seen[path] = true
		entry := normalizeEntry(file)
		entry.Path = path
		// 保留 daemon 打的 reclassified 标记：true 表示这条是模型误报为交付物、
		// 被 daemon 按规则归入过程文件的，UI 据此显示「自动归入」横幅。
		processFiles = append(processFiles, entry)
		if len(processFiles) >= maxContractProcessFiles {
			break
		}
	}
	if len(processFiles) == 0 {
		processFiles = nil
	}
	c.Artifacts = artifacts
	c.ProcessFiles = processFiles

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
