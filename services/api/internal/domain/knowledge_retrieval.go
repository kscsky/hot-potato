package domain

type KnowledgeQuerySource struct {
	Source   string `json:"source"`
	Text     string `json:"text"`
	Included bool   `json:"included"`
	Reason   string `json:"reason,omitempty"`
}

type KnowledgeCandidate struct {
	EntryID        string   `json:"entry_id"`
	ChunkID        string   `json:"chunk_id"`
	Title          string   `json:"title"`
	Content        string   `json:"content"`
	SemanticScore  *float64 `json:"semantic_score"`
	KeywordScore   float64  `json:"keyword_score"`
	KeywordQuality int      `json:"keyword_quality"`
	MatchedTerms   []string `json:"matched_terms"`
	CollisionTerms []string `json:"collision_terms"`
	ExactMatch     bool     `json:"exact_match"`
	RRFScore       float64  `json:"rrf_score"`
	SemanticRank   int      `json:"semantic_rank,omitempty"`
	KeywordRank    int      `json:"keyword_rank,omitempty"`
	Rank           int      `json:"rank"`
	Decision       string   `json:"decision"`
	Reason         string   `json:"reason"`
}

type KnowledgeRetrieval struct {
	Version         int                    `json:"version"`
	Query           string                 `json:"query"`
	Sources         []KnowledgeQuerySource `json:"sources"`
	Mode            string                 `json:"mode"`
	EffectiveMode   string                 `json:"effective_mode"`
	FallbackReason  string                 `json:"fallback_reason,omitempty"`
	Model           string                 `json:"model"`
	Dims            int                    `json:"dims"`
	Threshold       float64                `json:"threshold"`
	CandidateLimit  int                    `json:"candidate_limit"`
	ResultLimit     int                    `json:"result_limit"`
	CharacterBudget int                    `json:"character_budget"`
	SelectedCount   int                    `json:"selected_count"`
	FilteredCount   int                    `json:"filtered_count"`
	Candidates      []KnowledgeCandidate   `json:"candidates"`
}
