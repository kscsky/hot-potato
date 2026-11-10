package adapter

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxHandoffFileBytes = 64 << 10

var runHandoffNames = []string{
	"HANDOFF.json",
	"handoff.json",
	filepath.Join(".hotpotato", "handoff.json"),
}

type handoffFileState struct {
	exists  bool
	modTime time.Time
	size    int64
}

func snapshotRunHandoffs(workDir string) map[string]handoffFileState {
	states := map[string]handoffFileState{}
	if strings.TrimSpace(workDir) == "" {
		return states
	}
	for _, name := range runHandoffNames {
		info, err := os.Stat(filepath.Join(workDir, name))
		if err != nil || info.IsDir() {
			continue
		}
		states[name] = handoffFileState{
			exists: true, modTime: info.ModTime(), size: info.Size(),
		}
	}
	return states
}

// readRunHandoff returns a HANDOFF.json produced during this invocation.
// The pre-run snapshot prevents the daemon's own metadata or a repository
// fixture from being mistaken for this turn's handoff.
func readRunHandoff(workDir string, baseline map[string]handoffFileState) string {
	if strings.TrimSpace(workDir) == "" {
		return ""
	}
	for _, name := range runHandoffNames {
		path := filepath.Join(workDir, name)
		info, err := os.Stat(path)
		if err != nil || info.IsDir() || info.Size() == 0 {
			continue
		}
		if before := baseline[name]; before.exists &&
			info.ModTime().Equal(before.modTime) && info.Size() == before.size {
			continue
		}
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(file, maxHandoffFileBytes))
		_ = file.Close()
		if readErr != nil || len(data) == 0 {
			continue
		}
		return string(data)
	}
	return ""
}

func buildHandoffConvertPrompt(inv Invocation, finalText, handoffFile string) string {
	var builder strings.Builder
	builder.WriteString("你是 Hot Potato 的交接格式转换器。\n")
	builder.WriteString("只做格式转换：不要执行任务，不要读取或修改工作区文件，不要调用工具，不要反问，不要要求补充材料。\n")
	builder.WriteString("把下面的原文转换成唯一一个 JSON 对象。\n")
	builder.WriteString("即使原文很短、只是问候、拒绝执行或为空，也必须依据现有文字填写字段；不能提问。\n\n")

	builder.WriteString("原文：\n")
	builder.WriteString(truncateRunes(strings.TrimSpace(finalText), 12000))
	builder.WriteString("\n\n")

	if strings.TrimSpace(handoffFile) != "" {
		builder.WriteString("HANDOFF.json 参考内容：\n")
		builder.WriteString(truncateRunes(strings.TrimSpace(handoffFile), 8000))
		builder.WriteString("\n\n")
	}

	builder.WriteString(fmt.Sprintf(
		"上下文：任务「%s」；当前第 %d 棒「%s」；后面还有下一棒：%s。\n",
		inv.IssueTitle, inv.TurnPosition, inv.TurnTitle, yesNo(inv.HasNext),
	))
	if strings.TrimSpace(inv.PreviousSummary) != "" {
		builder.WriteString("上一棒摘要：")
		builder.WriteString(truncateRunes(strings.TrimSpace(inv.PreviousSummary), 1000))
		builder.WriteString("\n")
	}
	builder.WriteString("字段类型：delivered 是字符串；summary 是非空字符串；next_brief 是字符串")
	if inv.HasNext {
		builder.WriteString("且不能为空")
	}
	builder.WriteString("；open_questions 是字符串数组；citations 是字符串数组，没有就留空。\n")
	builder.WriteString("不要用数组代替 delivered、summary 或 next_brief。\n\n")
	builder.WriteString(`只输出 JSON，不要解释、标题或 Markdown 围栏。模板：
{"delivered":"...","summary":"...","next_brief":"...","open_questions":[],"citations":[]}`)
	builder.WriteString("\n最后提醒：只能输出这个 JSON 对象，不能提问。")
	return builder.String()
}

func yesNo(value bool) string {
	if value {
		return "是"
	}
	return "否"
}
