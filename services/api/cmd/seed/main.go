package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"hotpotato/api/internal/auth"
	"hotpotato/api/internal/service"
	"hotpotato/api/internal/store"
)

const (
	demoEmail     = "demo@hotpotato.local"
	demoName      = "演示用户"
	demoSlug      = "spud-lab"
	demoWorkspace = "土豆实验室"
)

func main() {
	reset := flag.Bool("reset", false, "delete the demo user, workspace, and all demo data")
	flag.Parse()

	if err := run(*reset); err != nil {
		fmt.Fprintln(os.Stderr, "seed failed:", err)
		os.Exit(1)
	}
}

func run(reset bool) error {
	env := strings.TrimSpace(orDefault(os.Getenv("HP_ENV"), "development"))
	if env == "production" && os.Getenv("HP_ALLOW_DEMO_SEED") != "1" {
		return errors.New("refusing to seed in production without HP_ALLOW_DEMO_SEED=1")
	}
	databaseURL := strings.TrimSpace(os.Getenv("HP_DATABASE_URL"))
	if databaseURL == "" {
		return errors.New("HP_DATABASE_URL is required")
	}

	password := os.Getenv("HP_DEMO_PASSWORD")
	if password == "" {
		password = "hot-potato-demo"
		fmt.Println("提示：正在使用默认演示密码；可设置 HP_DEMO_PASSWORD 覆盖。")
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	db, err := store.Open(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx, logger); err != nil {
		return err
	}

	if reset {
		return resetDemo(ctx, db)
	}

	user, err := ensureUser(ctx, db, password)
	if err != nil {
		return err
	}
	workspace, err := ensureWorkspace(ctx, db, user)
	if err != nil {
		return err
	}
	if _, err := ensureAgent(ctx, db, workspace.ID, user.ID, "土豆泥", "potato"); err != nil {
		return err
	}
	if _, err := ensureAgent(ctx, db, workspace.ID, user.ID, "薯条", "ember"); err != nil {
		return err
	}

	issues := service.NewIssues(db, true)
	actor := service.Actor{
		UserID: user.ID, DisplayName: user.DisplayName, CanManage: true,
	}

	summary, err := db.ListIssues(ctx, db.Pool, workspace.ID, 50, nil, "")
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for _, issue := range summary {
		existing[issue.Title] = true
	}

	if !existing["发布 Q3 报告"] {
		issueID, err := issues.Create(ctx, workspace.ID, actor, service.CreateIssueInput{
			Title:       "发布 Q3 报告",
			Description: "一条已经完成、交接已确认的演示路线。",
			Turns: []service.CreateTurnInput{
				{HolderKind: "member", HolderID: user.ID, Title: "起草方案", Brief: "列出报告结构，并标出主要风险。"},
				{HolderKind: "member", HolderID: user.ID, Title: "审核方案", Brief: "读完草稿并确认可以发布。"},
			},
		})
		if err != nil {
			return fmt.Errorf("create completed demo issue: %w", err)
		}
		detail, err := issues.Get(ctx, workspace.ID, issueID)
		if err != nil {
			return err
		}
		if err := issues.Pass(ctx, workspace.ID, issueID, detail.Turns[0].Turn.ID, actor, service.PassInput{
			Summary:   "已完成 Q3 报告大纲，并删掉两段没有证据支撑的内容。",
			NextBrief: "复核剩余数据，确认口径一致后批准发布。",
			OpenQuestions: []string{
				"摘要里要不要主动提到发布延期？",
			},
		}); err != nil {
			return fmt.Errorf("pass demo turn one: %w", err)
		}
		detail, err = issues.Get(ctx, workspace.ID, issueID)
		if err != nil {
			return err
		}
		if err := issues.Pass(ctx, workspace.ID, issueID, detail.Turns[1].Turn.ID, actor, service.PassInput{
			Summary: "数据口径已复核，报告已发布，路线完成。",
		}); err != nil {
			return fmt.Errorf("pass demo turn two: %w", err)
		}
	}

	if !existing["绑定演示智能体"] {
		if _, err := issues.Create(ctx, workspace.ID, actor, service.CreateIssueInput{
			Title:       "绑定演示智能体",
			Description: "这条路线因为没有绑定智能体而停住。",
			Turns: []service.CreateTurnInput{
				{HolderKind: "agent", HolderID: "", Title: "等待智能体接入"},
			},
		}); err != nil {
			return fmt.Errorf("create waiting demo issue: %w", err)
		}
	}

	fmt.Println("演示数据已就绪")
	fmt.Printf("  workspace: /w/%s\n", workspace.Slug)
	fmt.Printf("  login:     %s\n", demoEmail)
	fmt.Printf("  password:  %s\n", password)
	return nil
}

func resetDemo(ctx context.Context, db *store.Store) error {
	if err := db.DeleteWorkspaceBySlug(ctx, demoSlug); err != nil {
		return err
	}
	user, err := db.UserByEmail(ctx, db.Pool, demoEmail)
	if err != nil {
		if store.IsNotFound(err) {
			fmt.Println("演示数据已经移除")
			return nil
		}
		return err
	}
	if err := db.DeleteWorkspacesByCreator(ctx, user.ID); err != nil {
		return err
	}
	if err := db.DeleteUser(ctx, db.Pool, user.ID); err != nil {
		return err
	}
	fmt.Println("演示数据已移除")
	return nil
}

func ensureUser(ctx context.Context, db *store.Store, password string) (userOut, error) {
	email := auth.NormalizeEmail(demoEmail)
	existing, err := db.UserByEmail(ctx, db.Pool, email)
	if err == nil {
		if err := db.MarkEmailVerified(ctx, db.Pool, existing.ID); err != nil {
			return userOut{}, err
		}
		return userOut{ID: existing.ID, DisplayName: existing.DisplayName}, nil
	}
	if !store.IsNotFound(err) {
		return userOut{}, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return userOut{}, err
	}
	created, err := db.CreateUser(ctx, db.Pool, email, hash, demoName)
	if err == nil {
		if err := db.MarkEmailVerified(ctx, db.Pool, created.ID); err != nil {
			return userOut{}, err
		}
	}
	if err != nil {
		if store.IsUniqueViolation(err) {
			existing, lookupErr := db.UserByEmail(ctx, db.Pool, email)
			if lookupErr != nil {
				return userOut{}, lookupErr
			}
			return userOut{ID: existing.ID, DisplayName: existing.DisplayName}, nil
		}
		return userOut{}, err
	}
	return userOut{ID: created.ID, DisplayName: created.DisplayName}, nil
}

type userOut struct {
	ID          string
	DisplayName string
}

func ensureWorkspace(ctx context.Context, db *store.Store, user userOut) (workspaceOut, error) {
	workspace, err := db.WorkspaceByIdentifier(ctx, db.Pool, demoSlug)
	if err == nil {
		if _, err := db.MembershipFor(ctx, db.Pool, workspace.ID, user.ID); err != nil {
			if !store.IsNotFound(err) {
				return workspaceOut{}, err
			}
			if err := db.CreateMembership(ctx, db.Pool, workspace.ID, user.ID, "owner"); err != nil &&
				!store.IsUniqueViolation(err) {
				return workspaceOut{}, err
			}
		}
		return workspaceOut{ID: workspace.ID, Slug: workspace.Slug}, nil
	}
	if !store.IsNotFound(err) {
		return workspaceOut{}, err
	}

	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return workspaceOut{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	created, err := db.CreateWorkspace(ctx, tx, demoWorkspace, demoSlug, user.ID)
	if err != nil {
		if store.IsUniqueViolation(err) {
			workspace, lookupErr := db.WorkspaceByIdentifier(ctx, db.Pool, demoSlug)
			if lookupErr != nil {
				return workspaceOut{}, lookupErr
			}
			return workspaceOut{ID: workspace.ID, Slug: workspace.Slug}, nil
		}
		return workspaceOut{}, err
	}
	if err := db.CreateMembership(ctx, tx, created.ID, user.ID, "owner"); err != nil {
		return workspaceOut{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return workspaceOut{}, err
	}
	return workspaceOut{ID: created.ID, Slug: created.Slug}, nil
}

type workspaceOut struct {
	ID   string
	Slug string
}

func ensureAgent(ctx context.Context, db *store.Store, workspaceID, userID, name, color string) (string, error) {
	agents, err := db.ListAgents(ctx, db.Pool, workspaceID)
	if err != nil {
		return "", err
	}
	for _, agent := range agents {
		if strings.EqualFold(agent.Name, name) {
			return agent.ID, nil
		}
	}
	created, err := db.CreateAgent(ctx, db.Pool, workspaceID, name, color, "", "", nil, userID, userID, "claude")
	if err != nil {
		if store.IsUniqueViolation(err) {
			return "", nil
		}
		return "", err
	}
	return created.ID, nil
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
