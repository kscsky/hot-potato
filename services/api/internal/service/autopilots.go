package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

const maxAutopilotName = 120

type Autopilots struct {
	Store     *store.Store
	Playbooks *Playbooks
}

func NewAutopilots(st *store.Store, playbooks *Playbooks) *Autopilots {
	return &Autopilots{Store: st, Playbooks: playbooks}
}

type AutopilotInput struct {
	Name       string
	Cron       string
	Timezone   string
	PlaybookID string
	Enabled    bool
}

type AutopilotPatch struct {
	Name       *string
	Cron       *string
	Timezone   *string
	PlaybookID *string
	Enabled    *bool
}

func (a *Autopilots) List(ctx context.Context, workspaceID string) ([]domain.Autopilot, error) {
	autopilots, err := a.Store.ListAutopilots(ctx, a.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return autopilots, nil
}

func (a *Autopilots) Get(ctx context.Context, workspaceID, autopilotID string) (domain.Autopilot, error) {
	autopilot, err := a.Store.AutopilotByID(ctx, a.Store.Pool, workspaceID, autopilotID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Autopilot{}, apperr.NotFound("autopilot_not_found", "找不到这个自动派发")
		}
		return domain.Autopilot{}, apperr.Internal()
	}
	return autopilot, nil
}

func (a *Autopilots) Create(
	ctx context.Context, workspaceID, actorID string, input AutopilotInput,
) (domain.Autopilot, error) {
	name, cronExpr, timezone, spec, location, fields := a.validate(ctx, workspaceID, input)
	if len(fields) > 0 {
		return domain.Autopilot{}, apperr.Validation(fields)
	}
	var next *time.Time
	if input.Enabled {
		value, err := nextCronTime(spec, location, time.Now())
		if err != nil {
			return domain.Autopilot{}, apperr.Validation(map[string]string{"cron": err.Error()})
		}
		next = &value
	}
	autopilot, err := a.Store.CreateAutopilot(
		ctx, a.Store.Pool, workspaceID, strings.TrimSpace(input.PlaybookID),
		name, cronExpr, timezone, input.Enabled, next, actorID,
	)
	if err != nil {
		return domain.Autopilot{}, apperr.Cause(err)
	}
	return autopilot, nil
}

func (a *Autopilots) Update(
	ctx context.Context, workspaceID, autopilotID string, patch AutopilotPatch,
) (domain.Autopilot, error) {
	current, err := a.Get(ctx, workspaceID, autopilotID)
	if err != nil {
		return domain.Autopilot{}, err
	}
	name := current.Name
	cronExpr := current.Cron
	timezone := current.Timezone
	playbookID := current.PlaybookID
	enabled := current.Enabled
	if patch.Name != nil {
		name = *patch.Name
	}
	if patch.Cron != nil {
		cronExpr = *patch.Cron
	}
	if patch.Timezone != nil {
		timezone = *patch.Timezone
	}
	if patch.PlaybookID != nil {
		playbookID = *patch.PlaybookID
	}
	if patch.Enabled != nil {
		enabled = *patch.Enabled
	}

	normalizedName, normalizedCron, normalizedTZ, spec, location, fields := a.validate(
		ctx, workspaceID,
		AutopilotInput{Name: name, Cron: cronExpr, Timezone: timezone, PlaybookID: playbookID},
	)
	if len(fields) > 0 {
		return domain.Autopilot{}, apperr.Validation(fields)
	}
	var next *time.Time
	if enabled {
		if current.NextRunAt == nil || !current.Enabled ||
			current.Cron != normalizedCron || current.Timezone != normalizedTZ {
			value, err := nextCronTime(spec, location, time.Now())
			if err != nil {
				return domain.Autopilot{}, apperr.Validation(map[string]string{"cron": err.Error()})
			}
			next = &value
		} else {
			next = current.NextRunAt
		}
	}
	autopilot, err := a.Store.UpdateAutopilot(
		ctx, a.Store.Pool, workspaceID, autopilotID, strings.TrimSpace(playbookID),
		normalizedName, normalizedCron, normalizedTZ, enabled, next,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Autopilot{}, apperr.NotFound("autopilot_not_found", "找不到这个自动派发")
		}
		return domain.Autopilot{}, apperr.Cause(err)
	}
	return autopilot, nil
}

func (a *Autopilots) Pause(ctx context.Context, workspaceID, autopilotID string) (domain.Autopilot, error) {
	paused := false
	return a.Update(ctx, workspaceID, autopilotID, AutopilotPatch{Enabled: &paused})
}

func (a *Autopilots) Delete(ctx context.Context, workspaceID, autopilotID string) error {
	deleted, err := a.Store.DeleteAutopilot(ctx, a.Store.Pool, workspaceID, autopilotID)
	if err != nil {
		return apperr.Internal()
	}
	if !deleted {
		return apperr.NotFound("autopilot_not_found", "找不到这个自动派发")
	}
	return nil
}

func (a *Autopilots) RunNow(
	ctx context.Context, workspaceID, autopilotID string,
) (string, error) {
	autopilot, err := a.Get(ctx, workspaceID, autopilotID)
	if err != nil {
		return "", err
	}
	issueID, err := a.dispatch(ctx, autopilot, time.Now())
	if err != nil {
		a.Store.SetAutopilotResult(ctx, a.Store.Pool, autopilot.ID, resultForError(err))
		return "", err
	}
	a.Store.SetAutopilotResult(ctx, a.Store.Pool, autopilot.ID, "dispatched:"+issueID)
	return issueID, nil
}

func (a *Autopilots) RunDue(ctx context.Context, now time.Time) (int, error) {
	tx, err := a.Store.Pool.Begin(ctx)
	if err != nil {
		return 0, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	due, err := a.Store.DueAutopilotsForUpdate(ctx, tx, now, 20)
	if err != nil {
		return 0, apperr.Cause(err)
	}
	for _, autopilot := range due {
		spec, parseErr := parseCron(autopilot.Cron)
		location, locErr := time.LoadLocation(autopilot.Timezone)
		var next *time.Time
		if parseErr == nil && locErr == nil {
			if value, nextErr := nextCronTime(spec, location, now); nextErr == nil {
				next = &value
			}
		}
		if err := a.Store.MarkAutopilotRan(ctx, tx, autopilot.ID, now, next); err != nil {
			return 0, apperr.Cause(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, apperr.Internal()
	}

	dispatched := 0
	for _, autopilot := range due {
		issueID, runErr := a.dispatch(ctx, autopilot, now)
		if runErr != nil {
			a.Store.SetAutopilotResult(ctx, a.Store.Pool, autopilot.ID, resultForError(runErr))
			continue
		}
		a.Store.SetAutopilotResult(ctx, a.Store.Pool, autopilot.ID, "dispatched:"+issueID)
		dispatched++
	}
	return dispatched, nil
}

func (a *Autopilots) dispatch(
	ctx context.Context, autopilot domain.Autopilot, now time.Time,
) (string, error) {
	userID := ""
	if autopilot.CreatedBy != nil {
		userID = *autopilot.CreatedBy
	}
	if userID == "" {
		owners, err := a.Store.WorkspaceOwnerIDs(ctx, a.Store.Pool, autopilot.WorkspaceID)
		if err != nil {
			return "", apperr.Cause(err)
		}
		if len(owners) > 0 {
			userID = owners[0]
		}
	}
	if userID == "" {
		return "", apperr.Conflict("autopilot_no_actor", "工作区没有可用的派发人。")
	}
	title := fmt.Sprintf("%s · %s", autopilot.Name, now.Format("2006-01-02 15:04"))
	return a.Playbooks.Dispatch(ctx, autopilot.WorkspaceID, Actor{
		UserID: userID, DisplayName: "Autopilot", Automated: true,
	}, autopilot.PlaybookID, DispatchInput{
		Title:       title,
		Description: "Autopilot 自动派发（" + autopilot.Cron + " " + autopilot.Timezone + "）",
	})
}

func resultForError(err error) string {
	var quota *store.QuotaError
	if errors.As(err, &quota) {
		return "skipped_quota"
	}
	var apiErr *apperr.Error
	if errors.As(err, &apiErr) {
		return "failed:" + apiErr.Code
	}
	return "failed"
}

func (a *Autopilots) validate(
	ctx context.Context, workspaceID string, input AutopilotInput,
) (string, string, string, cronSpec, *time.Location, map[string]string) {
	fields := map[string]string{}
	name := strings.TrimSpace(input.Name)
	cronExpr := strings.Join(strings.Fields(input.Cron), " ")
	timezone := strings.TrimSpace(input.Timezone)
	if timezone == "" {
		timezone = "UTC"
	}
	playbookID := strings.TrimSpace(input.PlaybookID)

	if name == "" {
		fields["name"] = "请填写名称。"
	} else if utf8.RuneCountInString(name) > maxAutopilotName {
		fields["name"] = "名称最多 120 个字符。"
	}
	spec, err := parseCron(cronExpr)
	if err != nil {
		fields["cron"] = err.Error()
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		fields["timezone"] = "时区无效，例如 UTC 或 Asia/Shanghai。"
	}
	if playbookID == "" {
		fields["playbook_id"] = "请选择路线模板。"
	} else if _, err := a.Store.PlaybookByID(ctx, a.Store.Pool, workspaceID, playbookID); err != nil {
		if store.IsNotFound(err) {
			fields["playbook_id"] = "请选择当前工作区的路线模板。"
		} else {
			fields["playbook_id"] = "路线模板读取失败。"
		}
	}
	return name, cronExpr, timezone, spec, location, fields
}
