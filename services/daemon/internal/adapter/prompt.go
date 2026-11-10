package adapter

import (
	"fmt"
	"strings"
)

func buildPrompt(inv Invocation) string {
	if inv.Mode == "invocation" {
		return buildInvocationPrompt(inv)
	}
	var builder strings.Builder
	builder.WriteString("你是 Hot Potato 接力工作区中的智能体「")
	builder.WriteString(inv.AgentName)
	builder.WriteString("」。\n\n")
	builder.WriteString("【运行协议】这是一次非交互运行，你的最终回复会被程序严格解析。\n\n")
	builder.WriteString("任务：")
	builder.WriteString(inv.IssueTitle)
	builder.WriteString("\n")
	if strings.TrimSpace(inv.IssueDescription) != "" {
		builder.WriteString("任务说明：")
		builder.WriteString(inv.IssueDescription)
		builder.WriteString("\n")
	}
	builder.WriteString(fmt.Sprintf("当前是第 %d 棒：%s\n", inv.TurnPosition, inv.TurnTitle))
	if strings.TrimSpace(inv.TurnBrief) != "" {
		builder.WriteString("这一棒的说明：")
		builder.WriteString(inv.TurnBrief)
		builder.WriteString("\n")
	}
	if strings.TrimSpace(inv.AgentInstructions) != "" {
		builder.WriteString("你的职责：")
		builder.WriteString(inv.AgentInstructions)
		builder.WriteString("\n")
	}
	if strings.TrimSpace(inv.PreviousSummary) != "" {
		builder.WriteString("上一棒交接摘要：")
		builder.WriteString(inv.PreviousSummary)
		builder.WriteString("\n")
	}
	if strings.TrimSpace(inv.PreviousNextBrief) != "" {
		builder.WriteString("上一棒给你的说明：")
		builder.WriteString(inv.PreviousNextBrief)
		builder.WriteString("\n")
	}
	if len(inv.PreviousQuestions) > 0 {
		builder.WriteString("上一棒留下的未决问题：\n")
		for _, question := range inv.PreviousQuestions {
			builder.WriteString("- ")
			builder.WriteString(question)
			builder.WriteString("\n")
		}
	}
	if strings.TrimSpace(inv.SkillsNote) != "" {
		builder.WriteString("\n")
		builder.WriteString(inv.SkillsNote)
		builder.WriteString("\n")
	}
	if strings.TrimSpace(inv.KnowledgeNote) != "" {
		builder.WriteString("\n")
		builder.WriteString(inv.KnowledgeNote)
		builder.WriteString("\n")
	}
	builder.WriteString("\n输出长度限制：summary 最多 4000 个字符，next_brief 最多 2000 个字符；open_questions 最多 50 条、每条最多 500 个字符。超出限制会被服务端拒绝。\n")
	builder.WriteString("如果使用了团队记忆，请在 citations 中列出引用的编号（例如 [\"M1\",\"M2\"]）；没有使用则留空数组。\n")
	builder.WriteString("运行目录中的 PREVIOUS_HANDOFF.json 是上一棒的输入，不要把它当作本棒输出文件。你只能修改当前运行目录中的文件；文件产物可以保留，但交接信息不要只写进 HANDOFF.json 或其他文件。\n")
	if inv.HasNext {
		builder.WriteString("后面还有回合，next_brief 必须是非空字符串。\n")
	} else {
		builder.WriteString("这是最后一棒，next_brief 可以为空字符串。\n")
	}
	builder.WriteString("你的最终回复必须只包含下面这一个 JSON 对象：从 { 开始、到 } 结束，不要输出 JSON 以外的任何文字、标题或代码块围栏。\n")
	builder.WriteString(`{"delivered":"这一棒交付了什么","summary":"这一棒发生了什么","next_brief":"下一棒应该做什么","open_questions":[],"citations":[]}`)
	builder.WriteString("\n最后提醒：整条回复只能包含上面这个 JSON 对象。")
	return builder.String()
}

func buildInvocationPrompt(inv Invocation) string {
	var builder strings.Builder
	builder.WriteString("你是 Hot Potato 工作区中的智能体「")
	builder.WriteString(inv.AgentName)
	builder.WriteString("」。有人直接向你发起了一次调用，不需要交接，也不会推进接力。\n\n")
	builder.WriteString("【运行协议】这是一次非交互运行，你的最终回复会被程序严格解析。\n\n")
	builder.WriteString("关联任务：")
	builder.WriteString(inv.IssueTitle)
	builder.WriteString("\n")
	if strings.TrimSpace(inv.IssueDescription) != "" {
		builder.WriteString("任务说明：")
		builder.WriteString(inv.IssueDescription)
		builder.WriteString("\n")
	}
	if strings.TrimSpace(inv.AgentInstructions) != "" {
		builder.WriteString("你的职责：")
		builder.WriteString(inv.AgentInstructions)
		builder.WriteString("\n")
	}
	if inv.TriggerComment != nil {
		builder.WriteString("\n这条调用由一条评论触发")
		if author := strings.TrimSpace(inv.TriggerComment.Author); author != "" {
			builder.WriteString("，作者：")
			builder.WriteString(author)
		}
		if !inv.TriggerComment.CreatedAt.IsZero() {
			builder.WriteString("，时间：")
			builder.WriteString(inv.TriggerComment.CreatedAt.Local().Format("2006-01-02 15:04"))
		}
		builder.WriteString("。调用内容就是这条评论的正文。\n")
	}
	builder.WriteString("\n调用内容：\n")
	builder.WriteString(inv.TurnBrief)
	builder.WriteString("\n\n")
	if strings.TrimSpace(inv.SkillsNote) != "" {
		builder.WriteString(inv.SkillsNote)
		builder.WriteString("\n")
	}
	if strings.TrimSpace(inv.KnowledgeNote) != "" {
		builder.WriteString(inv.KnowledgeNote)
		builder.WriteString("\n")
	}
	builder.WriteString("\n请用中文直接回答问题；只有需要交付文件时才修改当前运行目录。\n")
	builder.WriteString("你的最终回复必须只包含下面这一个 JSON 对象：从 { 开始、到 } 结束，不要输出 JSON 以外的任何文字、标题或代码块围栏。\n")
	builder.WriteString(`{"delivered":"完整回复内容","summary":"一句话摘要","next_brief":"","open_questions":[],"citations":[]}`)
	builder.WriteString("\n最后提醒：整条回复只能包含上面这个 JSON 对象。")
	return builder.String()
}
