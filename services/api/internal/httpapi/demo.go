package httpapi

import (
	"net/http"

	"hotpotato/api/internal/apperr"
)

type featureFlagsDTO struct {
	Triggers       bool     `json:"triggers"`
	Channels       []string `json:"channels"`
	Adapters       []string `json:"adapters"`
	Projects       bool     `json:"projects"`
	VCS            []string `json:"vcs"`
	Chat           bool     `json:"chat"`
	PAT            bool     `json:"pat"`
	SemanticMemory bool     `json:"semantic_memory"`
	Storage        string   `json:"storage"`
	SaaS           bool     `json:"saas"`
}

type publicConfigResponse struct {
	DemoMode     bool            `json:"demo_mode"`
	SupportEmail string          `json:"support_email"`
	Release      string          `json:"release"`
	Features     featureFlagsDTO `json:"features"`
}

func (s *Server) handlePublicConfig(w http.ResponseWriter, r *http.Request) {
	channels := []string{}
	if s.channels != nil {
		channels = []string{"slack"}
	}
	adapters := make([]string, 0, len(adapterCatalog))
	for _, entry := range adapterCatalog {
		adapters = append(adapters, entry.ID)
	}
	vcs := []string{}
	if s.vcs != nil {
		vcs = []string{"github"}
	}
	writeData(w, http.StatusOK, publicConfigResponse{
		DemoMode: s.cfg.DemoMode, SupportEmail: s.cfg.SupportEmail,
		Release: s.cfg.Release,
		Features: featureFlagsDTO{
			Triggers: s.triggers != nil, Channels: channels,
			Adapters: adapters, Projects: s.projects != nil,
			VCS: vcs, Chat: s.chat != nil, PAT: s.tokens != nil,
			SemanticMemory: s.knowledge != nil && s.knowledge.Memory != nil,
			Storage:        s.cfg.StorageBackend, SaaS: s.saas != nil,
		},
	})
}

func (s *Server) notInDemo(next http.Handler) http.Handler {
	if !s.cfg.DemoMode {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.writeServiceError(w, r, apperr.Forbidden(
			"demo_mode", "演示环境不允许这个操作。请在本机自部署后使用完整功能。",
		))
	})
}
