package adapter

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Handoff v2 契约的 lenient 归一化与机器校验。原则：模型写错新字段不导致整棒失败，
// 坏的条目被丢弃或降级；sha256/size/verified 只信 daemon 实测。

const (
	maxContractArtifacts     = 50
	maxContractChecks        = 20
	maxArtifactDescRunes     = 200
	maxArtifactKindRunes     = 30
	maxCheckNameRunes        = 100
	maxCheckEvidenceRunes    = 500
	maxBlockedByRunes        = 500
	maxArtifactFileForHashMB = 256
)

// normalizeContract 在 validateHandoff 之后调用：把契约字段收敛到合法范围。
// status 为空时保持为空，由服务端按运行结果推导；blocked 必须带 blocked_by，
// 否则降级为 partial。
func normalizeContract(result *Result) {
	switch result.Status {
	case "done", "partial", "blocked":
	default:
		result.Status = ""
	}
	result.BlockedBy = truncateRunes(strings.TrimSpace(result.BlockedBy), maxBlockedByRunes)
	if result.Status == "blocked" && result.BlockedBy == "" {
		result.Status = "partial"
	}
	switch result.Confidence {
	case "high", "medium", "low":
	default:
		result.Confidence = ""
	}

	artifacts := make([]ArtifactDraft, 0, len(result.Artifacts))
	seen := map[string]bool{}
	for _, artifact := range result.Artifacts {
		path, ok := normalizeArtifactPath(artifact.Path)
		if !ok || seen[path] {
			continue
		}
		seen[path] = true
		artifacts = append(artifacts, ArtifactDraft{
			Path:        path,
			Kind:        truncateRunes(strings.TrimSpace(artifact.Kind), maxArtifactKindRunes),
			Description: truncateRunes(strings.TrimSpace(artifact.Description), maxArtifactDescRunes),
		})
		if len(artifacts) >= maxContractArtifacts {
			break
		}
	}
	result.Artifacts = artifacts

	checks := make([]CheckDraft, 0, len(result.Checks))
	for _, check := range result.Checks {
		name := truncateRunes(strings.TrimSpace(check.Name), maxCheckNameRunes)
		if name == "" {
			continue
		}
		status := check.Status
		if status != "pass" && status != "fail" && status != "skip" {
			status = "skip"
		}
		checks = append(checks, CheckDraft{
			Name:     name,
			Status:   status,
			Evidence: truncateRunes(strings.TrimSpace(check.Evidence), maxCheckEvidenceRunes),
			// 模型自报一律 authority=self、不可重跑：平台不背书，也不允许模型
			// 自称 daemon 实测。将来 daemon 自己跑检查时才标 daemon/rerunnable。
			Authority:  "self",
			ReRunnable: false,
		})
		if len(checks) >= maxContractChecks {
			break
		}
	}
	result.Checks = checks
}

// normalizeArtifactPath 只接受运行目录内的相对路径；绝对路径与越界路径一律拒绝。
func normalizeArtifactPath(raw string) (string, bool) {
	trimmed := strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/")
	if trimmed == "" || path.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") {
		return "", false
	}
	if len(trimmed) >= 2 && trimmed[1] == ':' && isASCIILetter(trimmed[0]) {
		return "", false
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false
	}
	return cleaned, true
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// verifyArtifacts 在运行目录里实测每个交付物：存在性、大小、sha256。
// 永不返回错误——缺失文件标记 verified=false，正是契约要暴露的「说了但没产出」。
func verifyArtifacts(result *Result, workDir string) {
	if strings.TrimSpace(workDir) == "" {
		return
	}
	for index := range result.Artifacts {
		artifact := &result.Artifacts[index]
		rel, ok := normalizeArtifactPath(artifact.Path)
		if !ok {
			artifact.Verified = false
			continue
		}
		full := filepath.Join(workDir, filepath.FromSlash(rel))
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			artifact.Verified = false
			continue
		}
		artifact.Size = info.Size()
		artifact.SHA256 = ""
		if info.Size() <= maxArtifactFileForHashMB<<20 {
			if hash, hashErr := hashFile(full); hashErr == nil {
				artifact.SHA256 = hash
				artifact.HashStatus = "hashed"
			}
		} else {
			// 大文件跳过哈希：verified 只证明存在，hash_status=skipped
			// 明确表达「完整性未验证」，避免被误读成已背书。
			artifact.HashStatus = "skipped"
		}
		artifact.Verified = true
	}
}

func hashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}
