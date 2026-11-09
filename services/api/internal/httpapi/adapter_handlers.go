package httpapi

import (
	"net/http"
	"sort"
	"time"

	"hotpotato/api/internal/apperr"
)

type adapterDTO struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Capabilities []string `json:"capabilities"`
}

type adaptersResponse struct {
	Adapters []adapterDTO `json:"adapters"`
}

type workspaceAdapterDTO struct {
	ID         string   `json:"id"`
	RuntimeIDs []string `json:"runtime_ids"`
}

type workspaceAdaptersResponse struct {
	Adapters []workspaceAdapterDTO `json:"adapters"`
}

type runtimeAdapterDTO struct {
	ID        string `json:"id"`
	Declared  bool   `json:"declared"`
	Available bool   `json:"available"`
}

type runtimeDetailDTO struct {
	runtimeDTO
	Legacy        bool                `json:"legacy"`
	AdapterStatus []runtimeAdapterDTO `json:"adapter_status"`
}

var adapterCatalog = []adapterDTO{
	{ID: "claude", Name: "Claude Code", Capabilities: []string{"prompt", "tools", "repository"}},
	{ID: "codex", Name: "Codex CLI", Capabilities: []string{"prompt", "repository"}},
	{ID: "gemini", Name: "Gemini CLI", Capabilities: []string{"prompt", "repository"}},
	{ID: "deepseek", Name: "DeepSeek Harness", Capabilities: []string{"prompt", "tools", "repository"}},
	{ID: "pi", Name: "Pi", Capabilities: []string{"prompt", "tools", "repository"}},
}

func (s *Server) handleListAdapters(w http.ResponseWriter, r *http.Request) {
	writeData(w, http.StatusOK, adaptersResponse{Adapters: adapterCatalog})
}

func (s *Server) handleListWorkspaceAdapters(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	runtimes, err := s.runtimes.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	byAdapter := map[string][]string{}
	for _, runtime := range runtimes {
		if !runtime.IsOnline(time.Now()) {
			continue
		}
		for _, id := range declaredAdapters(runtime.Adapters) {
			byAdapter[id] = append(byAdapter[id], runtime.ID)
		}
	}
	ids := make([]string, 0, len(byAdapter))
	for id := range byAdapter {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	items := make([]workspaceAdapterDTO, 0, len(ids))
	for _, id := range ids {
		items = append(items, workspaceAdapterDTO{ID: id, RuntimeIDs: byAdapter[id]})
	}
	writeData(w, http.StatusOK, workspaceAdaptersResponse{Adapters: items})
}

func (s *Server) handleGetRuntime(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	runtime, err := s.runtimes.Get(r.Context(), workspace.ID, r.PathValue("runtimeID"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	legacy := len(runtime.Adapters) == 0
	declared := map[string]bool{}
	for _, id := range runtime.Adapters {
		declared[id] = true
	}
	statuses := make([]runtimeAdapterDTO, 0, len(adapterCatalog)+1)
	for _, entry := range adapterCatalog {
		available := runtime.IsOnline(time.Now()) &&
			(declared[entry.ID] || (legacy && entry.ID == "claude"))
		statuses = append(statuses, runtimeAdapterDTO{
			ID: entry.ID, Declared: declared[entry.ID], Available: available,
		})
		delete(declared, entry.ID)
	}
	unknown := make([]string, 0, len(declared))
	for id := range declared {
		unknown = append(unknown, id)
	}
	sort.Strings(unknown)
	online := runtime.IsOnline(time.Now())
	for _, id := range unknown {
		statuses = append(statuses, runtimeAdapterDTO{
			ID: id, Declared: true, Available: online,
		})
	}
	writeData(w, http.StatusOK, runtimeDetailDTO{
		runtimeDTO:    toRuntimeDTO(runtime),
		Legacy:        legacy,
		AdapterStatus: statuses,
	})
}

func declaredAdapters(adapters []string) []string {
	if len(adapters) == 0 {
		return []string{"claude"}
	}
	return adapters
}
