package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"hotpotato/api/internal/service"
)

type usageTotalsDTO struct {
	InputTokens     int64    `json:"input_tokens"`
	OutputTokens    int64    `json:"output_tokens"`
	CacheReadTokens int64    `json:"cache_read_tokens"`
	TotalTokens     int64    `json:"total_tokens"`
	CostUSD         float64  `json:"cost_usd"`
	ToolCalls       int      `json:"tool_calls"`
	Executions      int      `json:"executions"`
	Succeeded       int      `json:"succeeded"`
	Failed          int      `json:"failed"`
	Cancelled       int      `json:"cancelled"`
	Active          int      `json:"active"`
	AvgDurationMS   *float64 `json:"avg_duration_ms"`
	Reported        int      `json:"reported"`
	Unreported      int      `json:"unreported"`
}

type usageAgentDTO struct {
	AgentID         string     `json:"agent_id"`
	Name            string     `json:"name"`
	AdapterID       string     `json:"adapter_id"`
	Executions      int        `json:"executions"`
	InputTokens     int64      `json:"input_tokens"`
	OutputTokens    int64      `json:"output_tokens"`
	CacheReadTokens int64      `json:"cache_read_tokens"`
	TotalTokens     int64      `json:"total_tokens"`
	CostUSD         float64    `json:"cost_usd"`
	ToolCalls       int        `json:"tool_calls"`
	AvgDurationMS   *float64   `json:"avg_duration_ms"`
	LastActivityAt  *time.Time `json:"last_activity_at"`
	Reported        int        `json:"reported"`
	Unreported      int        `json:"unreported"`
}

type usagePurposeDTO struct {
	Purpose     string  `json:"purpose"`
	Executions  int     `json:"executions"`
	TotalTokens int64   `json:"total_tokens"`
	CostUSD     float64 `json:"cost_usd"`
}

type usageResponse struct {
	Days     int               `json:"days"`
	Since    time.Time         `json:"since"`
	Totals   usageTotalsDTO    `json:"totals"`
	Agents   []usageAgentDTO   `json:"agents"`
	Purposes []usagePurposeDTO `json:"purposes"`
}

func (s *Server) handleGetWorkspaceUsage(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	days := 0
	if raw := r.URL.Query().Get("days"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			days = -1
		} else {
			days = parsed
		}
	}
	summary, err := s.usage.Summary(r.Context(), workspace.ID, days)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toUsageResponse(summary))
}

func toUsageResponse(summary service.UsageSummary) usageResponse {
	agents := make([]usageAgentDTO, 0, len(summary.Agents))
	for _, row := range summary.Agents {
		agents = append(agents, usageAgentDTO{
			AgentID: row.AgentID, Name: row.Name, AdapterID: row.AdapterID,
			Executions:  row.Executions,
			InputTokens: row.InputTokens, OutputTokens: row.OutputTokens,
			CacheReadTokens: row.CacheReadTokens, TotalTokens: row.TotalTokens,
			CostUSD: row.CostUSD, ToolCalls: row.ToolCalls,
			AvgDurationMS: row.AvgDurationMS, LastActivityAt: row.LastActivityAt,
			Reported: row.Reported, Unreported: row.Unreported,
		})
	}
	purposes := make([]usagePurposeDTO, 0, len(summary.Purposes))
	for _, row := range summary.Purposes {
		purposes = append(purposes, usagePurposeDTO{
			Purpose: row.Purpose, Executions: row.Executions,
			TotalTokens: row.TotalTokens, CostUSD: row.CostUSD,
		})
	}
	t := summary.Totals
	return usageResponse{
		Days:  summary.Days,
		Since: summary.Since,
		Totals: usageTotalsDTO{
			InputTokens: t.InputTokens, OutputTokens: t.OutputTokens,
			CacheReadTokens: t.CacheReadTokens, TotalTokens: t.TotalTokens,
			CostUSD: t.CostUSD, ToolCalls: t.ToolCalls,
			Executions: t.Executions, Succeeded: t.Succeeded,
			Failed: t.Failed, Cancelled: t.Cancelled, Active: t.Active,
			AvgDurationMS: t.AvgDurationMS, Reported: t.Reported, Unreported: t.Unreported,
		},
		Agents:   agents,
		Purposes: purposes,
	}
}
