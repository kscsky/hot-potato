package service

import (
	"context"
	"sort"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/store"
)

const (
	defaultUsageDays = 30
	maxUsageDays     = 90
)

type Usage struct {
	Store *store.Store
}

func NewUsage(st *store.Store) *Usage {
	return &Usage{Store: st}
}

type UsageTotals struct {
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	TotalTokens     int64
	CostUSD         float64
	ToolCalls       int
	Executions      int
	Succeeded       int
	Failed          int
	Cancelled       int
	Active          int // queued + running
	AvgDurationMS   *float64
	Reported        int
	Unreported      int
}

type UsageAgentRow struct {
	AgentID         string
	Name            string
	AdapterID       string
	Executions      int
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	TotalTokens     int64
	CostUSD         float64
	ToolCalls       int
	AvgDurationMS   *float64
	LastActivityAt  *time.Time
	Reported        int
	Unreported      int
}

type UsagePurposeRow struct {
	Purpose     string
	Executions  int
	TotalTokens int64
	CostUSD     float64
}

type UsageSummary struct {
	Days     int
	Since    time.Time
	Totals   UsageTotals
	Agents   []UsageAgentRow
	Purposes []UsagePurposeRow
}

func (s *Usage) Summary(ctx context.Context, workspaceID string, days int) (UsageSummary, error) {
	if days == 0 {
		days = defaultUsageDays
	}
	if days < 0 || days > maxUsageDays {
		return UsageSummary{}, apperr.Validation(map[string]string{
			"days": "统计周期最长 90 天。",
		})
	}
	since := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
	events, err := s.Store.ListUsageEvents(ctx, s.Store.Pool, workspaceID, since)
	if err != nil {
		return UsageSummary{}, apperr.Cause(err)
	}

	summary := UsageSummary{
		Days:   days,
		Since:  since,
		Agents: []UsageAgentRow{},
	}
	agents := map[string]*UsageAgentRow{}
	agentOrder := []string{}
	purposes := map[string]*UsagePurposeRow{}
	var durationSum float64
	var durationCount int
	agentDurations := map[string]struct {
		sum   float64
		count int
	}{}

	for _, event := range events {
		t := &summary.Totals
		t.InputTokens += event.InputTokens
		t.OutputTokens += event.OutputTokens
		t.CacheReadTokens += event.CacheReadTokens
		t.TotalTokens += event.InputTokens + event.OutputTokens + event.CacheReadTokens
		t.CostUSD += event.CostUSD
		t.ToolCalls += event.ToolCalls
		t.Executions++
		switch event.Status {
		case "succeeded":
			t.Succeeded++
		case "failed":
			t.Failed++
		case "cancelled":
			t.Cancelled++
		default:
			t.Active++
		}
		if event.Reported {
			t.Reported++
		} else {
			t.Unreported++
		}
		if event.DurationMS != nil {
			durationSum += *event.DurationMS
			durationCount++
		}

		row, ok := agents[event.AgentID]
		if !ok {
			row = &UsageAgentRow{AgentID: event.AgentID, Name: event.AgentName, AdapterID: event.AdapterID}
			agents[event.AgentID] = row
			agentOrder = append(agentOrder, event.AgentID)
		}
		row.Executions++
		row.InputTokens += event.InputTokens
		row.OutputTokens += event.OutputTokens
		row.CacheReadTokens += event.CacheReadTokens
		row.TotalTokens += event.InputTokens + event.OutputTokens + event.CacheReadTokens
		row.CostUSD += event.CostUSD
		row.ToolCalls += event.ToolCalls
		if event.Reported {
			row.Reported++
		} else {
			row.Unreported++
		}
		if event.DurationMS != nil {
			d := agentDurations[event.AgentID]
			d.sum += *event.DurationMS
			d.count++
			agentDurations[event.AgentID] = d
		}
		if row.LastActivityAt == nil || event.ActivityAt.After(*row.LastActivityAt) {
			at := event.ActivityAt
			row.LastActivityAt = &at
		}

		purpose, ok := purposes[event.Purpose]
		if !ok {
			purpose = &UsagePurposeRow{Purpose: event.Purpose}
			purposes[event.Purpose] = purpose
		}
		purpose.Executions++
		purpose.TotalTokens += event.InputTokens + event.OutputTokens + event.CacheReadTokens
		purpose.CostUSD += event.CostUSD
	}

	if durationCount > 0 {
		avg := durationSum / float64(durationCount)
		summary.Totals.AvgDurationMS = &avg
	}
	for _, id := range agentOrder {
		row := agents[id]
		if d := agentDurations[id]; d.count > 0 {
			avg := d.sum / float64(d.count)
			row.AvgDurationMS = &avg
		}
		summary.Agents = append(summary.Agents, *row)
	}
	sort.SliceStable(summary.Agents, func(i, j int) bool {
		if summary.Agents[i].TotalTokens != summary.Agents[j].TotalTokens {
			return summary.Agents[i].TotalTokens > summary.Agents[j].TotalTokens
		}
		return summary.Agents[i].CostUSD > summary.Agents[j].CostUSD
	})
	for _, name := range []string{"task_execution", "clarification", "invocation"} {
		if row, ok := purposes[name]; ok {
			summary.Purposes = append(summary.Purposes, *row)
		}
	}
	return summary, nil
}
