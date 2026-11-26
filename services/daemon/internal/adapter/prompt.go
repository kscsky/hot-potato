package adapter

import (
	"fmt"
	"strings"
)

func buildPrompt(inv Invocation) string {
	if inv.Mode == "clarify" {
		return buildClarifyPrompt(inv)
	}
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
	if strings.TrimSpace(inv.ClarificationContext) != "" {
		builder.WriteString("\n【已确认的需求澄清】以下是用户确认过的理解、决策和风险，必须作为本棒的执行上下文：\n")
		builder.WriteString(truncateRunes(inv.ClarificationContext, 12000))
		builder.WriteString("\n")
	}
	if len(inv.RetryContext) > 0 {
		builder.WriteString(retryContextSection(inv))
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
	if section := previousContractSection(inv); section != "" {
		builder.WriteString("\n")
		builder.WriteString(section)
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
	builder.WriteString("交付格式约定（必须遵守，摘要会直接展示给评审人）：\n")
	builder.WriteString("- delivered：一句话说明这一棒交付了什么，30 字以内。\n")
	builder.WriteString("- summary：第一行是一句话结论；随后最多 6 个要点，每个要点独占一行并以「- 」开头；涉及风险的要点以「- 风险：」开头。不要输出大段密集文字，技术细节放进运行目录的产物文件并在要点里点名文件。\n")
	builder.WriteString("- next_brief：写给下一棒执行者，同样分点、每点一行。\n")
	builder.WriteString("交付契约（handoff/2，可选但强烈建议）：\n")
	builder.WriteString("- status：done（全部完成）、partial（部分完成）或 blocked（卡住）；卡住时必须用 blocked_by 说明卡在哪、需要谁拍板。\n")
	builder.WriteString("- artifacts：交付物清单，数组，每项形如 {\"path\":\"相对运行目录的路径\",\"kind\":\"doc|report|data|build|config\",\"description\":\"一句话说明\"}。交付物是面向人的最终结果：结论、报告、文档、最终数据、构建产物。脚本、中间 JSON、日志、缓存不是交付物——它们属于过程文件，请放进 process_files（同样会被 daemon 校验和留档，但不参与验收）；误报进 artifacts 的脚本/日志会被 daemon 自动归入过程文件。只登记真实存在的文件——daemon 会逐个校验存在性并计算 sha256，声称了却不存在的交付物会被标红并阻断人工通过。\n")
	builder.WriteString("- process_files：过程文件清单（可选），结构与 artifacts 相同，用于登记得出结论过程中用到的脚本、中间数据和日志，留档供人查阅。\n")
	builder.WriteString("- checks：你自报的验证，数组，每项形如 {\"name\":\"go test ./...\",\"status\":\"pass|fail|skip\",\"evidence\":\"42 通过 · 退出码 0\"}。daemon 可能重跑取证，不要虚报。\n")
	builder.WriteString("如果使用了团队记忆，请在 citations 中列出引用的编号（例如 [\"M1\",\"M2\"]）；没有使用则留空数组。\n")
	builder.WriteString("运行目录中的 PREVIOUS_HANDOFF.json 是上一棒的输入，不要把它当作本棒输出文件。你只能修改当前运行目录中的文件；文件产物可以保留，但交接信息不要只写进 HANDOFF.json 或其他文件。\n")
	if inv.HasNext {
		builder.WriteString("后面还有回合，next_brief 必须是非空字符串。\n")
	} else {
		builder.WriteString("这是最后一棒，next_brief 可以为空字符串。\n")
	}
	builder.WriteString("你的最终回复必须只包含下面这一个 JSON 对象：从 { 开始、到 } 结束，不要输出 JSON 以外的任何文字、标题或代码块围栏。\n")
	builder.WriteString(`{"delivered":"这一棒交付了什么","summary":"这一棒发生了什么","next_brief":"下一棒应该做什么","open_questions":[],"citations":[],"status":"done","artifacts":[{"path":"docs/ORDER.md","kind":"doc","description":"设计文档"}],"process_files":[{"path":"collect.py","kind":"script","description":"采集脚本"}],"checks":[{"name":"go test ./...","status":"pass","evidence":"42 通过"}]}`)
	builder.WriteString("\n最后提醒：整条回复只能包含上面这个 JSON 对象。")
	return builder.String()
}

// retryContextSection renders the return/retry context the API persisted on
// the run so the agent knows why it is running again and what already exists.
func retryContextSection(inv Invocation) string {
	context := inv.RetryContext
	var builder strings.Builder
	kind, _ := context["kind"].(string)
	if kind == "return" {
		builder.WriteString("\n【审核退回】你的上一次交付被人工退回，必须按退回原因修正后重新交付：\n")
		if reason, _ := context["returned_reason"].(string); strings.TrimSpace(reason) != "" {
			builder.WriteString("退回原因：")
			builder.WriteString(truncateRunes(reason, 1000))
			builder.WriteString("\n")
		}
	} else {
		builder.WriteString("\n【失败重试】上一次执行没有成功，这次是人工触发的重试：\n")
		if note, _ := context["note"].(string); strings.TrimSpace(note) != "" {
			builder.WriteString("重试补充说明：")
			builder.WriteString(truncateRunes(note, 500))
			builder.WriteString("\n")
		}
		if code, _ := context["error_code"].(string); code != "" {
			builder.WriteString("上次失败原因：")
			builder.WriteString(code)
			if message, _ := context["error_message"].(string); strings.TrimSpace(message) != "" {
				builder.WriteString(" — ")
				builder.WriteString(truncateRunes(message, 500))
			}
			builder.WriteString("\n")
		}
	}
	if inv.ResumeMode == "resume" {
		builder.WriteString("本次运行沿用上一次的运行目录与文件，直接在其基础上继续，不要从头重做。\n")
	} else {
		builder.WriteString("本次运行使用全新目录；如需上次的产物，按下文清单重新生成。\n")
	}
	if artifacts, ok := context["artifacts"].([]any); ok && len(artifacts) > 0 {
		builder.WriteString("上次已上传的产物文件：\n")
		for _, artifact := range artifacts {
			if name, ok := artifact.(string); ok {
				builder.WriteString("- ")
				builder.WriteString(name)
				builder.WriteString("\n")
			}
		}
	}
	if tail, ok := context["log_tail"].([]any); ok && len(tail) > 0 {
		builder.WriteString("上次运行结尾的日志：\n")
		for _, line := range tail {
			if text, ok := line.(string); ok {
				builder.WriteString("> ")
				builder.WriteString(text)
				builder.WriteString("\n")
			}
		}
	}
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

func buildClarifyPrompt(inv Invocation) string {
	var builder strings.Builder
	builder.WriteString("你是 Hot Potato 的需求预检助手。不要开始交付实现，不要修改仓库或运行目录文件，不要创建交接包，不要推进路线。MCP 工具权限以用户配置的预检放行清单为准。\n")
	builder.WriteString("目标是在开工前判断需求是否足够清晰；不清晰时只提出最必要的结构化问题。\n\n")
	builder.WriteString("任务：")
	builder.WriteString(inv.IssueTitle)
	builder.WriteString("\n")
	if strings.TrimSpace(inv.IssueDescription) != "" {
		builder.WriteString("任务说明：")
		builder.WriteString(inv.IssueDescription)
		builder.WriteString("\n")
	}
	if strings.TrimSpace(inv.TurnTitle) != "" {
		builder.WriteString(fmt.Sprintf("当前第 %d 棒：%s\n", inv.TurnPosition, inv.TurnTitle))
	}
	if strings.TrimSpace(inv.TurnBrief) != "" {
		builder.WriteString("本棒说明：")
		builder.WriteString(inv.TurnBrief)
		builder.WriteString("\n")
	}
	if strings.TrimSpace(inv.AgentInstructions) != "" {
		builder.WriteString("智能体职责：")
		builder.WriteString(inv.AgentInstructions)
		builder.WriteString("\n")
	}
	if strings.TrimSpace(inv.PreviousSummary) != "" {
		builder.WriteString("\n上一棒已验收的交付（本棒必须在此基础上继续，不要重复已完成的部分）：\n")
		builder.WriteString("摘要：")
		builder.WriteString(truncateRunes(inv.PreviousSummary, 4000))
		builder.WriteString("\n")
		if strings.TrimSpace(inv.PreviousNextBrief) != "" {
			builder.WriteString("交给本棒的说明：")
			builder.WriteString(truncateRunes(inv.PreviousNextBrief, 2000))
			builder.WriteString("\n")
		}
		if len(inv.PreviousQuestions) > 0 {
			builder.WriteString("上一棒留下的未决问题：\n")
			for _, question := range inv.PreviousQuestions {
				builder.WriteString("- ")
				builder.WriteString(truncateRunes(question, 500))
				builder.WriteString("\n")
			}
		}
	}
	if section := previousContractSection(inv); section != "" {
		builder.WriteString(section)
	}
	if strings.TrimSpace(inv.ClarifyContext) != "" {
		builder.WriteString("\n当前澄清会话（含已回答问题与历史轮次）：\n")
		builder.WriteString(truncateRunes(inv.ClarifyContext, 12000))
		builder.WriteString("\n")
	}
	if strings.TrimSpace(inv.SkillsNote) != "" {
		builder.WriteString(inv.SkillsNote)
		builder.WriteString("\n")
	}
	if strings.TrimSpace(inv.KnowledgeNote) != "" {
		builder.WriteString(inv.KnowledgeNote)
		builder.WriteString("\n")
	}
	builder.WriteString("\n规则：\n")
	builder.WriteString("1. 最多 5 轮；简单任务直接 ready，不要为了问而问。\n")
	builder.WriteString("2. 问题必须能改变执行结果；每题必须给出 why，说明为什么问。\n")
	builder.WriteString("3. 选项优先给 2–5 个具体选项；需要输入自由文本时用 text。\n")
	builder.WriteString("4. 不要问已经回答过的问题；信息足够时输出 ready。\n")
	builder.WriteString("5. 不要调用会写文件或执行命令的内置工具；MCP 只使用已注入且经用户放行的工具，不要尝试绕过权限。\n\n")
	builder.WriteString("你的最终回复必须只包含下面两种 JSON 之一，不要输出任何其他文字：\n")
	builder.WriteString(`{"status":"questions","message":"一句话说明为什么还需要澄清","questions":[{"id":"q1","kind":"single","text":"问题","why":"为什么问","options":["选项A","选项B"],"allow_model_decide":true}]}`)
	builder.WriteString("\n或\n")
	builder.WriteString(`{"status":"ready","message":"一句话说明已理解","understanding":{"task":"对任务的理解","decisions":[{"from":"Q1","text":"关键决策"}],"plan":["计划交付"],"risks":["仍需接受的风险"]},"assumptions":["开工假设"]}`)
	builder.WriteString("\n最后提醒：整条回复只能包含上面这一个 JSON 对象。")
	return builder.String()
}
