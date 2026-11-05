package domain

import "time"

type User struct {
	ID              string
	Email           string
	PasswordHash    string
	DisplayName     string
	EmailVerifiedAt *time.Time
	CreatedAt       time.Time
}

func (u User) EmailVerified() bool {
	return u.EmailVerifiedAt != nil
}

type Session struct {
	ID         string
	UserID     string
	TokenHash  string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	LastSeenAt time.Time
}

type Workspace struct {
	ID        string
	Name      string
	Slug      string
	CreatedBy string
	CreatedAt time.Time
}

type Membership struct {
	WorkspaceID string
	UserID      string
	Role        string
	CreatedAt   time.Time
}

func (m Membership) CanManage() bool {
	return m.Role == "owner" || m.Role == "admin"
}

type Invitation struct {
	ID          string
	WorkspaceID string
	Email       string
	Role        string
	InvitedBy   *string
	ExpiresAt   time.Time
	AcceptedAt  *time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time
}

type MeMembership struct {
	WorkspaceID        string
	WorkspaceName      string
	WorkspaceSlug      string
	Role               string
	WorkspaceCreatedAt time.Time
}

type MemberView struct {
	UserID      string
	DisplayName string
	Email       string
	Role        string
	CreatedAt   time.Time
}

type Agent struct {
	ID            string
	WorkspaceID   string
	Name          string
	Color         string
	Initials      string
	Instructions  string
	Enabled       bool
	RuntimeID     *string
	RuntimeName   string
	RuntimeOnline bool
	ExecutionMode string
	CreatedBy     string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	DeletedAt     *time.Time
	UsageCount    int
}

type Runtime struct {
	ID            string
	WorkspaceID   string
	Name          string
	TokenHash     string
	TokenPrefix   string
	Status        string
	Version       string
	LastSeenAt    *time.Time
	LastRotatedAt *time.Time
	CreatedBy     string
	RevokedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
	AgentCount    int
}

const RuntimeOfflineAfter = 30 * time.Second

func (r Runtime) IsOnline(now time.Time) bool {
	return r.Status == "online" &&
		r.RevokedAt == nil &&
		r.LastSeenAt != nil &&
		now.Sub(*r.LastSeenAt) <= RuntimeOfflineAfter
}

type Run struct {
	ID                string
	WorkspaceID       string
	IssueID           string
	TurnID            string
	AgentID           string
	RuntimeID         *string
	RuntimeName       string
	Status            string
	Attempt           int
	MaxAttempts       int
	Output            map[string]any
	ErrorCode         *string
	ErrorMessage      *string
	AvailableAt       *time.Time
	ClaimedAt         *time.Time
	HeartbeatAt       *time.Time
	StartedAt         *time.Time
	FinishedAt        *time.Time
	CancelRequestedAt *time.Time
	LeaseID           *string
	LeaseExpiresAt    *time.Time
	CreatedAt         time.Time
}

type RunEvent struct {
	ID        int64
	RunID     string
	Seq       int
	Kind      string
	Content   string
	Payload   map[string]any
	CreatedAt time.Time
}

type Issue struct {
	ID          string
	WorkspaceID string
	Title       string
	Description string
	Status      string
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Turn struct {
	ID                  string
	IssueID             string
	Position            int
	Title               string
	Brief               string
	HolderKind          string
	HolderID            string
	HolderLabelSnapshot string
	HolderColorSnapshot string
	State               string
	WaitingReason       *string
	StartedAt           *time.Time
	CompletedAt         *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type Handoff struct {
	ID            string
	TurnID        string
	AuthorKind    string
	AuthorID      string
	Summary       string
	NextBrief     string
	OpenQuestions []string
	AcceptedAt    *time.Time
	AcceptedBy    *string
	CreatedAt     time.Time
}

type Activity struct {
	ID          string
	WorkspaceID string
	IssueID     string
	ActorKind   string
	ActorID     *string
	Verb        string
	Payload     map[string]any
	CreatedAt   time.Time
}

type TurnSummary struct {
	ID            string
	Position      int
	Title         string
	HolderKind    string
	HolderID      string
	HolderLabel   string
	HolderColor   string
	State         string
	WaitingReason *string
}

type IssueSummary struct {
	Issue
	TurnCount int
	DoneCount int
	Current   *TurnSummary
}
