package adapter

import (
	"strings"
	"testing"
)

func TestKnowledgeAndSkillsNotesReachEveryPromptMode(t *testing.T) {
	for _, mode := range []string{"turn", "clarify", "invocation"} {
		t.Run(mode, func(t *testing.T) {
			prompt := buildPrompt(Invocation{
				Mode: mode, AgentName: "DHS", IssueTitle: "发布检查",
				TurnTitle: "执行", TurnBrief: "按规范交付",
				KnowledgeNote: "## 团队知识\n[M1] 蓝晶知识标记",
				SkillsNote:    "## 可用技能\nrelease-check",
			})
			if !strings.Contains(prompt, "蓝晶知识标记") {
				t.Fatalf("%s prompt lost knowledge note: %q", mode, prompt)
			}
			if !strings.Contains(prompt, "release-check") {
				t.Fatalf("%s prompt lost skills note: %q", mode, prompt)
			}
		})
	}
}
