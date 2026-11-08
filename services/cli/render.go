package main

import (
	"encoding/json"
	"fmt"
	"text/tabwriter"
	"time"
)

func (a *App) printJSON(value any) error {
	encoder := json.NewEncoder(a.stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func (a *App) table() *tabwriter.Writer {
	return tabwriter.NewWriter(a.stdout, 0, 4, 2, ' ', 0)
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func activeTurn(detail IssueDetail) *Turn {
	if detail.CurrentTurnID != nil {
		for index := range detail.Turns {
			if detail.Turns[index].ID == *detail.CurrentTurnID {
				return &detail.Turns[index]
			}
		}
	}
	for index := len(detail.Turns) - 1; index >= 0; index-- {
		switch detail.Turns[index].State {
		case "ready", "running", "review", "waiting":
			return &detail.Turns[index]
		}
	}
	return nil
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	return value.Local().Format("01-02 15:04")
}

func (a *App) printIssueDetail(detail IssueDetail) {
	if a.json {
		_ = a.printJSON(detail)
		return
	}
	fmt.Fprintf(a.stdout, "%s  [%s]\n", detail.Issue.Title, detail.Issue.Status)
	fmt.Fprintf(a.stdout, "ID %s · 创建 %s\n", detail.Issue.ID, formatTime(detail.Issue.CreatedAt))
	if detail.Issue.Description != "" {
		fmt.Fprintf(a.stdout, "\n%s\n", detail.Issue.Description)
	}
	w := a.table()
	fmt.Fprintln(w, "\n#\t状态\t承接\t标题")
	for _, turn := range detail.Turns {
		current := ""
		if detail.CurrentTurnID != nil && *detail.CurrentTurnID == turn.ID {
			current = " *"
		}
		fmt.Fprintf(w, "%d%s\t%s\t%s（%s）\t%s\n",
			turn.Position, current, turn.State, turn.HolderLabel, turn.HolderKind, turn.Title)
	}
	_ = w.Flush()
	if turn := activeTurn(detail); turn != nil && turn.Handoff != nil {
		fmt.Fprintf(a.stdout, "\n交接摘要（%s）：\n%s\n", turn.HolderLabel, turn.Handoff.Summary)
		if turn.Handoff.NextBrief != "" {
			fmt.Fprintf(a.stdout, "下一棒：%s\n", turn.Handoff.NextBrief)
		}
		for _, question := range turn.Handoff.OpenQuestions {
			fmt.Fprintf(a.stdout, "未决：%s\n", question)
		}
	}
}
