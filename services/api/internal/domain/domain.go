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
	OwnerUserID   string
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
	Capabilities  map[string]bool
	SandboxKind   string
	SandboxRef    string
}

const RuntimeOfflineAfter = 30 * time.Second

func (r Runtime) IsOnline(now time.Time) bool {
	return r.Status == "online" &&
		r.RevokedAt == nil &&
		r.LastSeenAt != nil &&
		now.Sub(*r.LastSeenAt) <= RuntimeOfflineAfter
}

type Run struct {
	ID                 string
	WorkspaceID        string
	IssueID            string
	TurnID             string
	AgentID            string
	RuntimeID          *string
	RuntimeName        string
	RepositoryID       *string
	RepositoryBranch   string
	RepositoryBaseline string
	RepositoryHead     string
	Status             string
	Attempt            int
	MaxAttempts        int
	Output             map[string]any
	ErrorCode          *string
	ErrorMessage       *string
	AvailableAt        *time.Time
	ClaimedAt          *time.Time
	HeartbeatAt        *time.Time
	StartedAt          *time.Time
	FinishedAt         *time.Time
	CancelRequestedAt  *time.Time
	LeaseID            *string
	LeaseExpiresAt     *time.Time
	SandboxKind        string
	SandboxRef         string
	CreatedAt          time.Time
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
	ID                  string
	WorkspaceID         string
	Title               string
	Description         string
	Status              string
	CreatedBy           string
	SquadID             *string
	PlaybookID          *string
	PlaybookVersion     int
	SquadName           string
	PlaybookName        string
	RepositoryID        *string
	RepositoryBranch    string
	RepositoryBaseline  string
	KnowledgeDisabled   bool
	KnowledgeInjectedAt *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type IntegrationEndpoint struct {
	ID                string
	WorkspaceID       string
	Kind              string
	URL               string
	Secret            string
	Events            []string
	Enabled           bool
	CreatedBy         *string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	LastDeliveryAt    *time.Time
	LastDeliveryState string
	LastDeliveryError string
}

type IntegrationDelivery struct {
	ID            string
	EndpointID    string
	WorkspaceID   string
	OutboxEventID int64
	EventKind     string
	Payload       map[string]any
	Status        string
	Attempts      int
	NextAttemptAt time.Time
	LastError     string
	CreatedAt     time.Time
}

type IntegrationOutboxEvent struct {
	ID          int64
	WorkspaceID string
	IssueID     string
	Type        string
	Payload     map[string]any
	IssueTitle  string
	IssueStatus string
	Slug        string
}

type IssueLink struct {
	ID        string
	IssueID   string
	Provider  string
	Label     string
	URL       string
	CreatedAt time.Time
}

type Repository struct {
	ID            string
	WorkspaceID   string
	Name          string
	Provider      string
	RemoteURL     string
	DefaultBranch string
	ExecutionMode string
	CreatedBy     *string
	CreatedAt     time.Time
	ArchivedAt    *time.Time
}

type Artifact struct {
	ID          string
	RunID       string
	IssueID     string
	WorkspaceID string
	Kind        string
	Name        string
	MimeType    string
	SizeBytes   int64
	SHA256      string
	StorageKey  string
	ExternalURL string
	CreatedAt   time.Time
}

type Attachment struct {
	ID          string
	WorkspaceID string
	IssueID     string
	CommentID   *string
	UploadedBy  string
	Name        string
	MimeType    string
	SizeBytes   int64
	SHA256      string
	StorageKey  string
	CreatedAt   time.Time
}

type Autopilot struct {
	ID           string
	WorkspaceID  string
	PlaybookID   string
	PlaybookName string
	Name         string
	Cron         string
	Timezone     string
	Enabled      bool
	NextRunAt    *time.Time
	LastRunAt    *time.Time
	LastResult   string
	CreatedBy    *string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Skill struct {
	ID          string
	WorkspaceID string
	Name        string
	Description string
	Content     string
	CreatedBy   *string
	ArchivedAt  *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	AgentNames  []string
}

type KnowledgeEntry struct {
	ID            string
	WorkspaceID   string
	Title         string
	Body          string
	SourceKind    string
	SourceIssueID *string
	SourceRunID   *string
	CreatedBy     *string
	CreatedByName string
	ArchivedAt    *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
	CitationCount int
}

type KnowledgeHit struct {
	EntryID   string
	ChunkID   string
	Title     string
	Content   string
	Score     float64
	CreatedAt time.Time
}

type RunCitation struct {
	EntryID   string
	ChunkID   string
	Label     string
	Title     string
	Score     float64
	Cited     bool
	CreatedAt time.Time
}

type Squad struct {
	ID          string
	WorkspaceID string
	Name        string
	Description string
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Members     []SquadMember
}

type SquadMember struct {
	ID          string
	SquadID     string
	UserID      string
	DisplayName string
	AgentID     *string
	AgentName   string
	AgentColor  string
	CreatedAt   time.Time
}

type Playbook struct {
	ID                string
	WorkspaceID       string
	SquadID           *string
	RepositoryID      *string
	RepositoryName    string
	SquadName         string
	Name              string
	Description       string
	KnowledgeDisabled bool
	CreatedBy         string
	Version           int
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Steps             []PlaybookStep
}

type PlaybookStep struct {
	ID           string
	PlaybookID   string
	Position     int
	Title        string
	Brief        string
	AssigneeKind string
	AssigneeID   string
	AssigneeName string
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

type Comment struct {
	ID          string
	WorkspaceID string
	IssueID     string
	AuthorKind  string
	AuthorID    string
	AuthorLabel string
	AuthorColor string
	Body        string
	CreatedAt   time.Time
	EditedAt    *time.Time
	DeletedAt   *time.Time
}

type Notification struct {
	ID            string
	WorkspaceID   string
	UserID        string
	Kind          string
	IssueID       string
	CommentID     string
	ActorKind     string
	ActorID       string
	ActorLabel    string
	IssueTitle    string
	WorkspaceSlug string
	ReadAt        *time.Time
	CreatedAt     time.Time
}

type InboxItem struct {
	Kind          string
	IssueID       string
	IssueTitle    string
	TurnID        string
	TurnTitle     string
	Position      int
	State         string
	WaitingReason *string
	HolderKind    string
	HolderLabel   string
	UpdatedAt     time.Time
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
