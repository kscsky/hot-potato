package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"
)

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func (a *App) workspaceSlug() (string, error) {
	slug := resolveWorkspace(a.workspaceFlag, a.config)
	if slug == "" {
		return "", errors.New("未指定工作区；运行 hotpotato workspace use <slug> 或加 --workspace")
	}
	return slug, nil
}

func (a *App) inbox() error {
	client, err := a.client()
	if err != nil {
		return err
	}
	slug, err := a.workspaceSlug()
	if err != nil {
		return err
	}
	var response InboxResponse
	if err := client.Do(a.ctx, "GET",
		"/api/workspaces/"+url.PathEscape(slug)+"/inbox", nil, nil, &response,
	); err != nil {
		return err
	}
	if a.json {
		return a.printJSON(response)
	}
	if len(response.Items) == 0 {
		fmt.Fprintln(a.stdout, "没有需要处理的回合。")
		return nil
	}
	w := a.table()
	fmt.Fprintln(w, "类型\t状态\t第几棒\t任务\t承接")
	for _, item := range response.Items {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\n",
			item.Kind, item.State, item.Position, item.IssueTitle, item.HolderLabel)
	}
	return w.Flush()
}

func (a *App) issue(args []string) error {
	if len(args) == 0 {
		return errors.New("用法: hotpotato issue list|view|create|comment|pass|approve|watch")
	}
	switch args[0] {
	case "list":
		return a.issueList(args[1:])
	case "show", "view":
		return a.issueView(args[1:])
	case "new", "create":
		return a.issueCreate(args[1:])
	case "comment":
		return a.issueComment(args[1:])
	case "pass":
		return a.issuePass(args[1:])
	case "approve":
		return a.issueApprove(args[1:])
	case "watch":
		return a.issueWatch(args[1:])
	default:
		return fmt.Errorf("未知 issue 子命令 %q", args[0])
	}
}

func (a *App) issueList(args []string) error {
	fs := flag.NewFlagSet("issue list", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	limit := fs.Int("limit", 20, "数量")
	cursor := fs.String("cursor", "", "分页游标")
	status := fs.String("status", "", "状态过滤")
	if err := fs.Parse(args); err != nil {
		return err
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	slug, err := a.workspaceSlug()
	if err != nil {
		return err
	}
	query := url.Values{}
	query.Set("limit", fmt.Sprintf("%d", *limit))
	if *cursor != "" {
		query.Set("cursor", *cursor)
	}
	if *status != "" {
		query.Set("status", *status)
	}
	var response IssueList
	if err := client.Do(a.ctx, "GET",
		"/api/workspaces/"+url.PathEscape(slug)+"/issues", query, nil, &response,
	); err != nil {
		return err
	}
	if a.json {
		return a.printJSON(response)
	}
	w := a.table()
	fmt.Fprintln(w, "ID\t状态\t棒数\t当前\t标题")
	for _, issue := range response.Issues {
		current := "-"
		if issue.CurrentTurn != nil {
			current = fmt.Sprintf("%s/%s", issue.CurrentTurn.State, issue.CurrentTurn.HolderLabel)
		}
		fmt.Fprintf(w, "%s\t%s\t%d/%d\t%s\t%s\n",
			shortID(issue.ID), issue.Status, issue.DoneCount, issue.TurnCount, current, issue.Title)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if response.NextCursor != nil {
		fmt.Fprintf(a.stdout, "\n下一页: --cursor %s\n", *response.NextCursor)
	}
	return nil
}

func (a *App) issueView(args []string) error {
	if len(args) < 1 {
		return errors.New("用法: hotpotato issue view <id>")
	}
	detail, err := a.getIssue(args[0])
	if err != nil {
		return err
	}
	a.printIssueDetail(detail)
	return nil
}

func (a *App) getIssue(issueID string) (IssueDetail, error) {
	client, err := a.client()
	if err != nil {
		return IssueDetail{}, err
	}
	slug, err := a.workspaceSlug()
	if err != nil {
		return IssueDetail{}, err
	}
	var detail IssueDetail
	err = client.Do(a.ctx, "GET",
		"/api/workspaces/"+url.PathEscape(slug)+"/issues/"+url.PathEscape(issueID),
		nil, nil, &detail)
	return detail, err
}

func (a *App) issueCreate(args []string) error {
	fs := flag.NewFlagSet("issue create", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	title := fs.String("title", "", "任务标题")
	description := fs.String("description", "", "任务说明")
	project := fs.String("project", "", "项目 id")
	repository := fs.String("repository", "", "仓库 id")
	playbook := fs.String("playbook", "", "按路线模板派发")
	brief := fs.String("brief", "", "每一棒的说明")
	turns := stringList{}
	fs.Var(&turns, "turn", "回合：member:me:标题 / agent:<id>:标题，可重复")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*title) == "" {
		return errors.New("必须提供 --title")
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	slug, err := a.workspaceSlug()
	if err != nil {
		return err
	}
	if *playbook != "" {
		var detail IssueDetail
		err := client.Do(a.ctx, "POST",
			"/api/workspaces/"+url.PathEscape(slug)+"/playbooks/"+url.PathEscape(*playbook)+"/dispatch",
			nil, map[string]any{"title": *title, "description": *description}, &detail)
		if err != nil {
			return err
		}
		return a.printCreatedIssue(detail)
	}
	if len(turns) == 0 {
		return errors.New("必须至少提供一个 --turn，或使用 --playbook 派发")
	}
	meID := ""
	for index, spec := range turns {
		parts := strings.SplitN(spec, ":", 3)
		if len(parts) != 3 {
			return fmt.Errorf("--turn 格式错误：%s", spec)
		}
		if parts[1] == "me" {
			if meID == "" {
				me, err := a.currentMe(client)
				if err != nil {
					return err
				}
				meID = me.User.ID
			}
			parts[1] = meID
		}
		if parts[0] == "user" {
			parts[0] = "member"
		}
		turns[index] = strings.Join(parts, ":")
	}
	views := make([]map[string]string, 0, len(turns))
	for _, spec := range turns {
		parts := strings.SplitN(spec, ":", 3)
		views = append(views, map[string]string{
			"holder_kind": parts[0], "holder_id": parts[1],
			"title": parts[2], "brief": *brief,
		})
	}
	body := map[string]any{
		"title": *title, "description": *description, "turns": views,
	}
	if *project != "" {
		body["project_id"] = *project
	}
	if *repository != "" {
		body["repository_id"] = *repository
	}
	var detail IssueDetail
	if err := client.Do(a.ctx, "POST",
		"/api/workspaces/"+url.PathEscape(slug)+"/issues", nil, body, &detail,
	); err != nil {
		return err
	}
	return a.printCreatedIssue(detail)
}

func (a *App) printCreatedIssue(detail IssueDetail) error {
	if a.json {
		return a.printJSON(detail)
	}
	fmt.Fprintf(a.stdout, "已创建 %s  %s\n", detail.Issue.ID, detail.Issue.Title)
	return nil
}

func (a *App) currentMe(client *Client) (Me, error) {
	var me Me
	err := client.Do(a.ctx, "GET", "/api/me", nil, nil, &me)
	return me, err
}

func (a *App) issueComment(args []string) error {
	fs := flag.NewFlagSet("issue comment", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	body := fs.String("body", "", "评论内容")
	file := fs.String("file", "", "从文件读取（- 表示 stdin）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(fs.Args()) < 1 {
		return errors.New("用法: hotpotato issue comment <id> --body ...")
	}
	text := strings.TrimSpace(*body)
	if *file != "" {
		if *file == "-" {
			raw, err := io.ReadAll(a.stdin)
			if err != nil {
				return err
			}
			text = strings.TrimSpace(string(raw))
		} else {
			raw, err := os.ReadFile(*file)
			if err != nil {
				return err
			}
			text = strings.TrimSpace(string(raw))
		}
	}
	if text == "" {
		return errors.New("评论不能为空；使用 --body 或 --file -")
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	slug, err := a.workspaceSlug()
	if err != nil {
		return err
	}
	var comment Comment
	if err := client.Do(a.ctx, "POST",
		"/api/workspaces/"+url.PathEscape(slug)+"/issues/"+url.PathEscape(fs.Args()[0])+"/comments",
		nil, map[string]string{"body": text}, &comment); err != nil {
		return err
	}
	if a.json {
		return a.printJSON(comment)
	}
	fmt.Fprintf(a.stdout, "评论已发表 %s\n", shortID(comment.ID))
	return nil
}

func (a *App) issuePass(args []string) error {
	fs := flag.NewFlagSet("issue pass", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	summary := fs.String("summary", "", "交接摘要")
	nextBrief := fs.String("next-brief", "", "下一棒说明")
	turnID := fs.String("turn", "", "回合 id（默认当前回合）")
	questions := stringList{}
	fs.Var(&questions, "question", "未决问题，可重复")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(fs.Args()) < 1 {
		return errors.New("用法: hotpotato issue pass <id> --summary ...")
	}
	if strings.TrimSpace(*summary) == "" {
		return errors.New("必须提供 --summary")
	}
	issueID := fs.Args()[0]
	turn, err := a.targetTurn(issueID, *turnID)
	if err != nil {
		return err
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	slug, err := a.workspaceSlug()
	if err != nil {
		return err
	}
	if err := client.Do(a.ctx, "POST",
		"/api/workspaces/"+url.PathEscape(slug)+"/issues/"+url.PathEscape(issueID)+
			"/turns/"+url.PathEscape(turn.ID)+"/pass",
		nil, map[string]any{
			"summary": *summary, "next_brief": *nextBrief,
			"open_questions": questions,
		}, nil); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "已交棒：第 %d 棒 %s\n", turn.Position, turn.Title)
	return nil
}

func (a *App) issueApprove(args []string) error {
	fs := flag.NewFlagSet("issue approve", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	turnID := fs.String("turn", "", "回合 id（默认当前回合）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(fs.Args()) < 1 {
		return errors.New("用法: hotpotato issue approve <id>")
	}
	issueID := fs.Args()[0]
	turn, err := a.targetTurn(issueID, *turnID)
	if err != nil {
		return err
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	slug, err := a.workspaceSlug()
	if err != nil {
		return err
	}
	if err := client.Do(a.ctx, "POST",
		"/api/workspaces/"+url.PathEscape(slug)+"/issues/"+url.PathEscape(issueID)+
			"/turns/"+url.PathEscape(turn.ID)+"/approve", nil, nil, nil); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "已批准：第 %d 棒 %s\n", turn.Position, turn.Title)
	return nil
}

func (a *App) targetTurn(issueID, turnID string) (Turn, error) {
	detail, err := a.getIssue(issueID)
	if err != nil {
		return Turn{}, err
	}
	if turnID != "" {
		for _, turn := range detail.Turns {
			if turn.ID == turnID || fmt.Sprintf("%d", turn.Position) == turnID {
				return turn, nil
			}
		}
		return Turn{}, fmt.Errorf("找不到回合计 %s", turnID)
	}
	turn := activeTurn(detail)
	if turn == nil {
		return Turn{}, errors.New("任务没有进行中的回合")
	}
	return *turn, nil
}

func (a *App) issueWatch(args []string) error {
	fs := flag.NewFlagSet("issue watch", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(fs.Args()) < 1 {
		return errors.New("用法: hotpotato issue watch <id>")
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	slug, err := a.workspaceSlug()
	if err != nil {
		return err
	}
	path := "/api/workspaces/" + url.PathEscape(slug) + "/issues/" +
		url.PathEscape(fs.Args()[0]) + "/events"
	return client.StreamEvents(a.ctx, path, func(event eventEnvelope) error {
		if a.json {
			fmt.Fprintln(a.stdout, string(event.Payload))
			return nil
		}
		switch event.Type {
		case "snapshot":
			var detail IssueDetail
			if err := json.Unmarshal(event.Payload, &detail); err == nil {
				turn := activeTurn(detail)
				state := "-"
				if turn != nil {
					state = fmt.Sprintf("%s / %s", turn.State, turn.HolderLabel)
				}
				fmt.Fprintf(a.stdout, "[snapshot] %s · %s\n", detail.Issue.Title, state)
			}
		default:
			fmt.Fprintf(a.stdout, "[%s] %s\n", event.Type, string(event.Payload))
		}
		return nil
	})
}

func (a *App) turn(args []string) error {
	if len(args) == 0 {
		return errors.New("用法: hp turn approve|pass ...")
	}
	switch args[0] {
	case "approve":
		return a.issueApprove(args[1:])
	case "pass":
		return a.issuePass(args[1:])
	default:
		return fmt.Errorf("未知 turn 子命令 %q", args[0])
	}
}

func (a *App) logs(args []string) error {
	if len(args) < 1 {
		return errors.New("用法: hp logs <issue-id>")
	}
	detail, err := a.getIssue(args[0])
	if err != nil {
		return err
	}
	if detail.LatestRun == nil || detail.LatestRun.ID == "" {
		return errors.New("这个任务还没有运行")
	}
	return a.run([]string{"logs", "--follow", detail.LatestRun.ID})
}

func (a *App) chat(args []string) error {
	client, err := a.client()
	if err != nil {
		return err
	}
	slug, err := a.workspaceSlug()
	if err != nil {
		return err
	}
	basePath := "/api/workspaces/" + url.PathEscape(slug) + "/chats"
	if len(args) == 0 || args[0] == "list" {
		var sessions ChatSessions
		if err := client.Do(a.ctx, "GET", basePath, nil, nil, &sessions); err != nil {
			return err
		}
		if a.json {
			return a.printJSON(sessions)
		}
		w := a.table()
		fmt.Fprintln(w, "ID\t标题\t关联任务\t更新")
		for _, session := range sessions.Sessions {
			issue := "-"
			if session.IssueID != nil {
				issue = shortID(*session.IssueID)
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
				shortID(session.ID), session.Title, issue, formatTime(session.UpdatedAt))
		}
		return w.Flush()
	}
	switch args[0] {
	case "new", "create":
		fs := flag.NewFlagSet("chat new", flag.ContinueOnError)
		fs.SetOutput(a.stderr)
		title := fs.String("title", "", "标题")
		issueID := fs.String("issue", "", "关联任务 id")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if strings.TrimSpace(*title) == "" {
			return errors.New("必须提供 --title")
		}
		body := map[string]string{"title": *title}
		if *issueID != "" {
			body["issue_id"] = *issueID
		}
		var session ChatSession
		if err := client.Do(a.ctx, "POST", basePath, nil, body, &session); err != nil {
			return err
		}
		if a.json {
			return a.printJSON(session)
		}
		fmt.Fprintf(a.stdout, "已创建会话 %s  %s\n", session.ID, session.Title)
		return nil
	case "send":
		fs := flag.NewFlagSet("chat send", flag.ContinueOnError)
		fs.SetOutput(a.stderr)
		body := fs.String("body", "", "消息内容")
		agentID := fs.String("agent", "", "回复智能体 id")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if len(fs.Args()) < 1 || strings.TrimSpace(*body) == "" {
			return errors.New("用法: hp chat send --body <text> <session-id>")
		}
		request := map[string]string{"body": *body}
		if *agentID != "" {
			request["agent_id"] = *agentID
		}
		var response CreateChatMessageResponse
		if err := client.Do(a.ctx, "POST",
			basePath+"/"+url.PathEscape(fs.Args()[0])+"/messages",
			nil, request, &response); err != nil {
			return err
		}
		if a.json {
			return a.printJSON(response)
		}
		fmt.Fprintf(a.stdout, "消息已发送 %s\n", shortID(response.Message.ID))
		if response.Invocation != nil {
			fmt.Fprintf(a.stdout, "已调用智能体 %s\n", shortID(response.Invocation.ID))
		}
		if response.Warning != nil {
			fmt.Fprintf(a.stdout, "提示：%s\n", *response.Warning)
		}
		return nil
	case "view", "show":
		if len(args) < 2 {
			return errors.New("用法: hp chat view <session-id>")
		}
		var messages ChatMessages
		if err := client.Do(a.ctx, "GET",
			basePath+"/"+url.PathEscape(args[1])+"/messages", nil, nil, &messages); err != nil {
			return err
		}
		if a.json {
			return a.printJSON(messages)
		}
		for _, message := range messages.Messages {
			fmt.Fprintf(a.stdout, "[%s] %s (%s)\n%s\n\n",
				formatTime(message.CreatedAt), message.AuthorLabel,
				message.AuthorKind, message.Body)
		}
		return nil
	default:
		return fmt.Errorf("未知 chat 子命令 %q", args[0])
	}
}

func (a *App) run(args []string) error {
	if len(args) == 0 || args[0] != "logs" {
		return errors.New("用法: hotpotato run logs <run-id> [--follow]")
	}
	fs := flag.NewFlagSet("run logs", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	follow := fs.Bool("follow", false, "持续输出")
	after := fs.Int64("after", 0, "从哪个事件序号之后开始")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if len(fs.Args()) < 1 {
		return errors.New("用法: hotpotato run logs <run-id>")
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	slug, err := a.workspaceSlug()
	if err != nil {
		return err
	}
	cursor := *after
	for {
		query := url.Values{}
		query.Set("after", fmt.Sprintf("%d", cursor))
		query.Set("limit", "500")
		var events RunEvents
		if err := client.Do(a.ctx, "GET",
			"/api/workspaces/"+url.PathEscape(slug)+"/runs/"+url.PathEscape(fs.Args()[0])+"/events",
			query, nil, &events); err != nil {
			return err
		}
		for _, event := range events.Events {
			if a.json {
				_ = a.printJSON(event)
			} else {
				fmt.Fprintf(a.stdout, "%d %-8s %s\n", event.Seq, event.Kind, event.Content)
			}
		}
		cursor = events.NextAfter
		if !*follow {
			return nil
		}
		select {
		case <-a.ctx.Done():
			return nil
		case <-time.After(time.Second):
		}
	}
}
