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
	ID             string
	Name           string
	Slug           string
	CreatedBy      string
	CreatedAt      time.Time
	DefaultAgentID *string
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
	ID                 string
	WorkspaceID        string
	Name               string
	Color              string
	Initials           string
	Instructions       string
	Enabled            bool
	RuntimeID          *string
	RuntimeName        string
	RuntimeOnline      bool
	ExecutionMode      string
	AdapterID          string
	Model              string
	TurnTimeoutMinutes int
	MentionEnabled     bool
	MaxConcurrency     int
	CreatedBy          string
	OwnerUserID        string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	DeletedAt          *time.Time
	UsageCount         int
}

type Runtime struct {
	ID               string
	WorkspaceID      string
	Name             string
	TokenHash        string
	TokenPrefix      string
	Status           string
	Version          string
	LastSeenAt       *time.Time
	LastRotatedAt    *time.Time
	CreatedBy        string
	RevokedAt        *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	AgentCount       int
	Capabilities     map[string]bool
	Adapters         []string
	AdapterVersions  map[string]string
	DisabledAdapters []string
	SandboxKind      string
	SandboxRef       string
	IsDefault        bool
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
	FailureClass       string
	FailureSubtype     string
	FailureExcerpt     string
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
	InputTokens        int64
	OutputTokens       int64
	CacheReadTokens    int64
	CostUSD            float64
	ToolCalls          int
	ResumeFromRunID    *string
	ResumeMode         string
	RetryContext       map[string]any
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

type InvocationEvent struct {
	ID           int64
	InvocationID string
	Seq          int
	Kind         string
	Content      string
	Payload      map[string]any
	CreatedAt    time.Time
}

type Issue struct {
	ID                  string
	WorkspaceID         string
	Title               string
	Description         string
	Status              string
	AutoStart           bool
	CreatedBy           string
	SquadID             *string
	PlaybookID          *string
	PlaybookVersion     int
	SquadName           string
	PlaybookName        string
	ProjectID           *string
	ProjectName         string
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
	Kind          string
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
	ID             string
	WorkspaceID    string
	Title          string
	Body           string
	Kind           string
	SourceKind     string
	SourceIssueID  *string
	SourceRunID    *string
	CreatedBy      *string
	CreatedByName  string
	PublishedAt    *time.Time
	ArchivedAt     *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	CitationCount  int
	IndexStatus    string
	IndexError     string
	IndexModel     string
	IndexDims      int
	IndexChunks    int
	EmbeddedChunks int
	IndexedAt      *time.Time
}

type KnowledgeCounts struct {
	All       int `json:"all"`
	Draft     int `json:"draft"`
	Published int `json:"published"`
	Archived  int `json:"archived"`
}

type KnowledgeModelProfile struct {
	ID            string
	WorkspaceID   string
	Provider      string
	BaseURL       string
	Model         string
	Dims          int
	APIKeyCipher  string
	APIKeyHint    string
	Active        bool
	LastTestedAt  *time.Time
	LastTestError string
	CreatedBy     *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type KnowledgeCitation struct {
	RunID      string
	IssueID    string
	IssueTitle string
	Label      string
	Score      float64
	Cited      bool
	CreatedAt  time.Time
}

type EmbeddingStatus struct {
	Indexed int
	Pending int
	Failed  int
	Model   string
	Dims    int
	Source  string
}

type ReindexJob struct {
	ID                 string
	WorkspaceID        string
	ProfileID          *string
	Status             string
	Total              int
	Processed          int
	Failed             int
	Model              string
	ActivateOnComplete bool
	Error              string
	CreatedAt          time.Time
	FinishedAt         *time.Time
}

type KnowledgeSearchResult struct {
	Entries         []KnowledgeEntry
	RetrievalMode   string
	EmbeddingStatus string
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
	EntryID        string
	ChunkID        string
	Label          string
	Title          string
	Score          float64
	SemanticScore  *float64
	KeywordScore   *float64
	RRFScore       float64
	Cited          bool
	ReviewState    string
	ReviewedBy     *string
	ReviewedByName string
	ReviewedAt     *time.Time
	CreatedAt      time.Time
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

type Organization struct {
	ID        string
	Name      string
	Slug      string
	CreatedBy string
	CreatedAt time.Time
	DeletedAt *time.Time
}

type OrganizationMember struct {
	OrgID       string
	UserID      string
	DisplayName string
	Email       string
	Role        string
	CreatedAt   time.Time
}

type OrgDomain struct {
	ID          string
	OrgID       string
	Domain      string
	VerifyToken string
	VerifiedAt  *time.Time
	CreatedAt   time.Time
}

type OrgSubscription struct {
	OrgID              string
	Plan               string
	Status             string
	ExternalID         string
	ExternalCustomerID string
	Provider           string
	CurrentPeriodEnd   *time.Time
	GraceUntil         *time.Time
	UpdatedAt          time.Time
}

type OrgEntitlements struct {
	Plan         string
	Status       string
	Workspaces   int
	Members      int
	RunsPerMonth int
	ReadOnly     bool
}

type OrgUsage struct {
	Runs       int
	Issues     int
	Members    int
	Workspaces int
}

type VCSConnection struct {
	ID           string
	WorkspaceID  string
	Provider     string
	AccountLogin string
	AccessToken  string
	Scopes       []string
	Status       string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type RepositoryVCS struct {
	RepositoryID string
	ConnectionID string
	ExternalID   string
	Owner        string
	Name         string
	CloneURL     string
}

type PullRequest struct {
	ID           string
	WorkspaceID  string
	IssueID      string
	RepositoryID string
	ExternalID   string
	Number       int
	URL          string
	Title        string
	State        string
	HeadBranch   string
	BaseBranch   string
	ChecksState  string
	MergedAt     *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type DeviceSession struct {
	ID         string
	DeviceName string
	Platform   string
	AppVersion string
	LastIP     string
	LastSeenAt time.Time
	CreatedAt  time.Time
	Current    bool
}

type PushToken struct {
	ID          string
	UserID      string
	WorkspaceID *string
	Provider    string
	Token       string
	Platform    string
	AppVersion  string
	CreatedAt   time.Time
}

type PersonalAccessToken struct {
	ID          string
	UserID      string
	Name        string
	TokenHash   string
	TokenPrefix string
	Scopes      []string
	ExpiresAt   *time.Time
	LastUsedAt  *time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time
}

type ChatSession struct {
	ID          string
	WorkspaceID string
	Title       string
	IssueID     *string
	CreatedBy   string
	ArchivedAt  *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	UnreadCount int
}

type ChatMessage struct {
	ID           string
	SessionID    string
	AuthorKind   string
	AuthorID     string
	AuthorLabel  string
	Body         string
	InvocationID *string
	CreatedAt    time.Time
}

type Invocation struct {
	ID                  string
	WorkspaceID         string
	IssueID             string
	AgentID             string
	AgentName           string
	Source              string
	SourceRef           string
	TriggerEndpointID   *string
	ChannelConnectionID *string
	ReplyRef            string
	Prompt              string
	Intent              string
	PromotionStatus     string
	PromotionError      string
	PromotedBy          *string
	PromotedTurnID      *string
	PromotedIssueID     *string
	PromotionPlaybookID *string
	PromotionProjectID  *string
	Result              []byte
	Status              string
	RuntimeID           *string
	LeaseID             *string
	LeaseExpiresAt      *time.Time
	CancelRequestedAt   *time.Time
	ResultCommentID     *string
	ErrorCode           string
	ErrorMessage        string
	InputTokens         int64
	OutputTokens        int64
	CacheReadTokens     int64
	CostUSD             float64
	ToolCalls           int
	UsageReported       bool
	CreatedBy           *string
	CreatedAt           time.Time
	FinishedAt          *time.Time
}

type TriggerEndpoint struct {
	ID             string
	WorkspaceID    string
	IssueID        string
	AgentID        string
	AgentName      string
	Name           string
	Secret         string
	TokenPrefix    string
	PromptTemplate string
	Intent         string
	PlaybookID     *string
	ProjectID      *string
	Enabled        bool
	CreatedBy      *string
	CreatedAt      time.Time
	RevokedAt      *time.Time
}

type ChannelConnection struct {
	ID                string
	WorkspaceID       string
	Provider          string
	ExternalTeamID    string
	ExternalChannelID string
	DefaultIssueID    *string
	DefaultAgentID    *string
	Credentials       string
	Enabled           bool
	Status            string
	LastError         string
	PollLeaseOwner    string
	PollLeaseUntil    *time.Time
	PollOffset        int64
	LastSuccessAt     *time.Time
	CreatedAt         time.Time
}

type Project struct {
	ID                    string
	WorkspaceID           string
	Name                  string
	Description           string
	Status                string
	DefaultPlaybookID     *string
	DefaultPlaybookName   string
	DefaultRepositoryID   *string
	DefaultRepositoryName string
	IssueCounts           ProjectIssueCounts
	CreatedBy             string
	CreatedAt             time.Time
	UpdatedAt             time.Time
	ArchivedAt            *time.Time
}

type ProjectIssueCounts struct {
	Active int
	Review int
	Done   int
}

type ProjectRepository struct {
	ProjectID    string
	RepositoryID string
	Name         string
	Mode         string
	IsDefault    bool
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
	ID             string
	TurnID         string
	AuthorKind     string
	AuthorID       string
	Summary        string
	NextBrief      string
	OpenQuestions  []string
	Contract       []byte
	AcceptedAt     *time.Time
	AcceptedBy     *string
	CodeAcceptedAt *time.Time
	CodeAcceptedBy *string
	ReturnedReason string
	ReturnedAt     *time.Time
	ReturnedBy     *string
	CreatedAt      time.Time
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

type MCPTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type MCPServer struct {
	ID            string
	WorkspaceID   string
	Name          string
	Transport     string // stdio | sse
	Command       string
	URL           string
	EnvKeys       []string
	HeaderKeys    []string
	Enabled       bool
	Status        string // unverified | ok | error
	StatusDetail  string
	Tools         []MCPTool
	ClarifyTools  []string
	LastProbeAt   *time.Time
	LastOKAt      *time.Time
	CreatedBy     *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	ArchivedAt    *time.Time
	AgentBindings []MCPAgentBinding
}

type MCPAgentBinding struct {
	AgentID     string
	AgentName   string
	AdapterID   string
	RuntimeName string
	RuntimeMCP  bool
}

// MCPResolvedConfig is the decrypted server config handed to the daemon.
type MCPResolvedConfig struct {
	ServerID     string
	Name         string
	Transport    string
	Command      string
	URL          string
	Env          map[string]string
	Headers      map[string]string
	ClarifyTools []string
}

type MCPProbeJob struct {
	ID          string
	WorkspaceID string
	MCPServerID string
	Status      string
	RuntimeID   *string
	LeaseID     string
	Tools       []MCPTool
	Error       string
	CreatedAt   time.Time
	FinishedAt  *time.Time
}
