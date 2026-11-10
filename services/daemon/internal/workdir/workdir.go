package workdir

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"hotpotato/daemon/internal/adapter"
)

func RemoveSkills(dir string) error {
	path := filepath.Join(dir, "SKILLS.md")
	if err := os.Chmod(path, 0o600); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return os.Remove(path)
}

func Prepare(root string, inv adapter.Invocation) (string, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	dir := filepath.Join(root, inv.RunID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := WriteMetadata(dir, inv); err != nil {
		return "", err
	}
	return dir, nil
}

// WriteMetadata writes the per-run context files into an existing directory.
// Repository worktrees use it and remove these files before committing.
func WriteMetadata(dir string, inv adapter.Invocation) error {
	var issue strings.Builder
	issue.WriteString("# ")
	issue.WriteString(inv.IssueTitle)
	issue.WriteString("\n\n")
	if strings.TrimSpace(inv.IssueDescription) != "" {
		issue.WriteString(inv.IssueDescription)
		issue.WriteString("\n\n")
	}
	issue.WriteString("## 当前回合\n\n")
	issue.WriteString(fmt.Sprintf("第 %d 棒：%s\n\n", inv.TurnPosition, inv.TurnTitle))
	if strings.TrimSpace(inv.TurnBrief) != "" {
		issue.WriteString(inv.TurnBrief)
		issue.WriteString("\n\n")
	}
	if strings.TrimSpace(inv.AgentInstructions) != "" {
		issue.WriteString("## 智能体职责\n\n")
		issue.WriteString(inv.AgentInstructions)
		issue.WriteString("\n")
	}
	if strings.TrimSpace(inv.KnowledgeNote) != "" {
		issue.WriteString("\n")
		issue.WriteString(inv.KnowledgeNote)
		issue.WriteString("\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "ISSUE.md"), []byte(issue.String()), 0o600); err != nil {
		return err
	}
	if strings.TrimSpace(inv.SkillsNote) != "" {
		if err := os.WriteFile(filepath.Join(dir, "SKILLS.md"), []byte(inv.SkillsNote), 0o400); err != nil {
			return err
		}
	}

	handoff := map[string]any{
		"previous_summary":    inv.PreviousSummary,
		"previous_next_brief": inv.PreviousNextBrief,
		"open_questions":      inv.PreviousQuestions,
	}
	body, err := json.MarshalIndent(handoff, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "PREVIOUS_HANDOFF.json"), body, 0o600)
}
