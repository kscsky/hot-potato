package main

import "time"

type Me struct {
	User struct {
		ID          string `json:"id"`
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
	} `json:"user"`
	Memberships []Membership `json:"memberships"`
	CSRFToken   string       `json:"csrf_token"`
}

type Membership struct {
	WorkspaceID   string `json:"workspace_id"`
	WorkspaceName string `json:"workspace_name"`
	WorkspaceSlug string `json:"workspace_slug"`
	Role          string `json:"role"`
}

type Handoff struct {
	Summary       string     `json:"summary"`
	NextBrief     string     `json:"next_brief"`
	OpenQuestions []string   `json:"open_questions"`
	AcceptedAt    *time.Time `json:"accepted_at"`
}

type Turn struct {
	ID          string   `json:"id"`
	Position    int      `json:"position"`
	Title       string   `json:"title"`
	State       string   `json:"state"`
	HolderKind  string   `json:"holder_kind"`
	HolderLabel string   `json:"holder_label"`
	Handoff     *Handoff `json:"handoff"`
}

type IssueSummary struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Status      string    `json:"status"`
	UpdatedAt   time.Time `json:"updated_at"`
	TurnCount   int       `json:"turn_count"`
	DoneCount   int       `json:"done_count"`
	CurrentTurn *struct {
		ID            string  `json:"id"`
		Position      int     `json:"position"`
		Title         string  `json:"title"`
		State         string  `json:"state"`
		HolderLabel   string  `json:"holder_label"`
		WaitingReason *string `json:"waiting_reason"`
	} `json:"current_turn"`
}

type IssueList struct {
	Issues     []IssueSummary `json:"issues"`
	NextCursor *string        `json:"next_cursor"`
}

type IssueDetail struct {
	Issue struct {
		ID          string    `json:"id"`
		Title       string    `json:"title"`
		Status      string    `json:"status"`
		Description string    `json:"description"`
		CreatedAt   time.Time `json:"created_at"`
	} `json:"issue"`
	Turns         []Turn  `json:"turns"`
	CurrentTurnID *string `json:"current_turn_id"`
	LatestRun     *struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"latest_run"`
}

type ChatSession struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	IssueID    *string    `json:"issue_id"`
	ArchivedAt *time.Time `json:"archived_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type ChatSessions struct {
	Sessions []ChatSession `json:"sessions"`
}

type ChatMessage struct {
	ID          string    `json:"id"`
	AuthorKind  string    `json:"author_kind"`
	AuthorLabel string    `json:"author_label"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"created_at"`
}

type ChatMessages struct {
	Messages []ChatMessage `json:"messages"`
}

type CreateChatMessageResponse struct {
	Message    ChatMessage `json:"message"`
	Invocation *struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"invocation"`
	Warning *string `json:"warning"`
}

type Comment struct {
	ID          string    `json:"id"`
	AuthorKind  string    `json:"author_kind"`
	AuthorLabel string    `json:"author_label"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"created_at"`
}

type InboxItem struct {
	Kind        string `json:"kind"`
	IssueID     string `json:"issue_id"`
	IssueTitle  string `json:"issue_title"`
	TurnID      string `json:"turn_id"`
	TurnTitle   string `json:"turn_title"`
	Position    int    `json:"position"`
	State       string `json:"state"`
	HolderLabel string `json:"holder_label"`
}

type InboxResponse struct {
	Items  []InboxItem    `json:"items"`
	Counts map[string]int `json:"counts"`
}

type DeviceAuthorization struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

type DeviceToken struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
}

type RunEvent struct {
	ID      int64  `json:"id"`
	Seq     int    `json:"seq"`
	Kind    string `json:"kind"`
	Content string `json:"content"`
}

type RunEvents struct {
	Events    []RunEvent `json:"events"`
	NextAfter int64      `json:"next_after"`
}
