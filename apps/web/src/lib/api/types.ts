import type { components } from "./schema";

export type User = components["schemas"]["User"];
export type Membership = components["schemas"]["Membership"];
export type MeResponse = components["schemas"]["MeResponse"];
export type Workspace = components["schemas"]["Workspace"];

export type AgentActivity = components["schemas"]["AgentActivity"];
export type AgentActivityRun = components["schemas"]["AgentActivityRun"];
export type WorkspacesResponse = components["schemas"]["WorkspacesResponse"];
export type Member = components["schemas"]["Member"];
export type MembersResponse = components["schemas"]["MembersResponse"];
export type Agent = components["schemas"]["Agent"];
export type AgentsResponse = components["schemas"]["AgentsResponse"];
export type Issue = components["schemas"]["Issue"];
export type Turn = components["schemas"]["Turn"];
export type Handoff = components["schemas"]["Handoff"];
export type Activity = components["schemas"]["Activity"];
export type IssueDetail = components["schemas"]["IssueDetail"];
export type IssueSummary = components["schemas"]["IssueSummary"];
export type IssueListResponse = components["schemas"]["IssueListResponse"];
export type HolderKind = components["schemas"]["HolderKind"];
export type TurnState = components["schemas"]["TurnState"];
export type WaitingReason = components["schemas"]["WaitingReason"];
export type Role = components["schemas"]["Role"];
export type AgentColor = components["schemas"]["AgentColor"];
export type IssueStatus = components["schemas"]["IssueStatus"];
export type Runtime = components["schemas"]["Runtime"];
export type RuntimesResponse = components["schemas"]["RuntimesResponse"];
export type CreateRuntimeResponse =
  components["schemas"]["CreateRuntimeResponse"];
export type Run = components["schemas"]["Run"];
export type RunsResponse = components["schemas"]["RunsResponse"];
export type RunEvent = components["schemas"]["RunEvent"];
export type RunEventsResponse = components["schemas"]["RunEventsResponse"];
export type InvocationEvent = components["schemas"]["InvocationEvent"];
export type InvocationEventsResponse =
  components["schemas"]["InvocationEventsResponse"];
export type Invitation = components["schemas"]["Invitation"];
export type InvitationsResponse = components["schemas"]["InvitationsResponse"];
export type CreateInvitationResponse =
  components["schemas"]["CreateInvitationResponse"];
export type ForgotPasswordResponse =
  components["schemas"]["ForgotPasswordResponse"];
export type AccountExport = components["schemas"]["AccountExport"];
export type PublicConfig = components["schemas"]["PublicConfig"];
export type Statusz = components["schemas"]["Statusz"];
export type Comment = components["schemas"]["Comment"];
export type CommentsResponse = components["schemas"]["CommentsResponse"];
export type InboxItem = components["schemas"]["InboxItem"];
export type InboxResponse = components["schemas"]["InboxResponse"];
export type Notification = components["schemas"]["Notification"];
export type NotificationsResponse =
  components["schemas"]["NotificationsResponse"];
export type Squad = components["schemas"]["Squad"];
export type SquadMember = components["schemas"]["SquadMember"];
export type SquadsResponse = components["schemas"]["SquadsResponse"];
export type Playbook = components["schemas"]["Playbook"];
export type PlaybookStep = components["schemas"]["PlaybookStep"];
export type PlaybooksResponse = components["schemas"]["PlaybooksResponse"];
export type KnowledgeEntry = components["schemas"]["KnowledgeEntry"];
export type KnowledgeResponse = components["schemas"]["KnowledgeResponse"];
export type KnowledgeModelInput = components["schemas"]["KnowledgeModelInput"];
export type KnowledgeModelProfile =
  components["schemas"]["KnowledgeModelProfile"];
export type KnowledgeModelProfilesResponse =
  components["schemas"]["KnowledgeModelProfilesResponse"];
export type KnowledgeModelTestResult =
  components["schemas"]["KnowledgeModelTestResult"];
export type CreateKnowledgeModelResponse =
  components["schemas"]["CreateKnowledgeModelResponse"];
export type ActivateKnowledgeModelResponse =
  components["schemas"]["ActivateKnowledgeModelResponse"];
export type KnowledgeCitation = components["schemas"]["KnowledgeCitation"];
export type KnowledgeCitationsResponse =
  components["schemas"]["KnowledgeCitationsResponse"];
export type Citation = components["schemas"]["Citation"];
export type CitationsResponse = components["schemas"]["CitationsResponse"];
export type Skill = components["schemas"]["Skill"];
export type SkillsResponse = components["schemas"]["SkillsResponse"];
export type UsageTotals = components["schemas"]["UsageTotals"];
export type UsageAgent = components["schemas"]["UsageAgent"];
export type UsagePurpose = components["schemas"]["UsagePurpose"];
export type UsageResponse = components["schemas"]["UsageResponse"];
export type MCPServer = components["schemas"]["MCPServer"];
export type MCPAgentBinding = components["schemas"]["MCPAgentBinding"];
export type MCPServersResponse = components["schemas"]["MCPServersResponse"];
export type MCPServerRequest = components["schemas"]["MCPServerRequest"];
export type MCPProbeJob = components["schemas"]["MCPProbeJob"];
export type Autopilot = components["schemas"]["Autopilot"];
export type AutopilotsResponse = components["schemas"]["AutopilotsResponse"];
export type IntegrationEndpoint = components["schemas"]["IntegrationEndpoint"];
export type IntegrationsResponse =
  components["schemas"]["IntegrationsResponse"];
export type IssueLink = components["schemas"]["IssueLink"];
export type IssueLinksResponse = components["schemas"]["IssueLinksResponse"];
export type Repository = components["schemas"]["Repository"];
export type RepositoriesResponse =
  components["schemas"]["RepositoriesResponse"];
export type RepositoryStatus = components["schemas"]["RepositoryStatus"];
export type Artifact = components["schemas"]["Artifact"];
export type ArtifactsResponse = components["schemas"]["ArtifactsResponse"];
export type ArtifactDiff = components["schemas"]["ArtifactDiff"];
export type ArtifactDiffLine = components["schemas"]["ArtifactDiffLine"];
export type Attachment = components["schemas"]["Attachment"];
export type AttachmentsResponse = components["schemas"]["AttachmentsResponse"];
export type Adapter = components["schemas"]["Adapter"];
export type AdaptersResponse = components["schemas"]["AdaptersResponse"];
export type WorkspaceAdaptersResponse =
  components["schemas"]["WorkspaceAdaptersResponse"];
export type RuntimeDetail = components["schemas"]["RuntimeDetail"];
export type Invocation = components["schemas"]["Invocation"];
export type InvocationsResponse = components["schemas"]["InvocationsResponse"];
export type TriggerEndpoint = components["schemas"]["TriggerEndpoint"];
export type TriggerEndpointsResponse =
  components["schemas"]["TriggerEndpointsResponse"];
export type CreateTriggerEndpointResponse =
  components["schemas"]["CreateTriggerEndpointResponse"];
export type ChannelConnection = components["schemas"]["ChannelConnection"];
export type ChannelsResponse = components["schemas"]["ChannelsResponse"];
export type Project = components["schemas"]["Project"];
export type ProjectListResponse = components["schemas"]["ProjectListResponse"];
export type ProjectRepository =
  components["schemas"]["ProjectRepositoriesResponse"]["repositories"][number];
export type ProjectRepositoriesResponse =
  components["schemas"]["ProjectRepositoriesResponse"];
export type GitHubStatus = components["schemas"]["GitHubStatus"];
export type GitHubStart = components["schemas"]["GitHubStart"];
export type GitHubRepository = components["schemas"]["GitHubRepository"];
export type GitHubRepositoriesResponse =
  components["schemas"]["GitHubRepositoriesResponse"];
export type PullRequest = components["schemas"]["PullRequest"];
export type PullRequestsResponse =
  components["schemas"]["PullRequestsResponse"];
export type ChatSession = components["schemas"]["ChatSession"];
export type ChatSessionsResponse =
  components["schemas"]["ChatSessionsResponse"];
export type ChatMessage = components["schemas"]["ChatMessage"];
export type ChatMessagesResponse =
  components["schemas"]["ChatMessagesResponse"];
export type CreateChatMessageResponse =
  components["schemas"]["CreateChatMessageResponse"];
export type PersonalAccessToken = components["schemas"]["PersonalAccessToken"];
export type PersonalTokensResponse =
  components["schemas"]["PersonalTokensResponse"];
export type CreatePersonalTokenResponse =
  components["schemas"]["CreatePersonalTokenResponse"];
export type DeviceAuthorization = components["schemas"]["DeviceAuthorization"];
export type DeviceSession = components["schemas"]["DeviceSession"];
export type DeviceSessionsResponse =
  components["schemas"]["DeviceSessionsResponse"];
export type PushToken = components["schemas"]["PushToken"];
export type StorageStatus = components["schemas"]["StorageStatus"];
export type EmbeddingStatus = components["schemas"]["EmbeddingStatus"];
export type ReindexJob = components["schemas"]["ReindexJob"];
export type Organization = components["schemas"]["Organization"];
export type OrganizationsResponse =
  components["schemas"]["OrganizationsResponse"];
export type OrganizationMember = components["schemas"]["OrganizationMember"];
export type OrganizationMembersResponse =
  components["schemas"]["OrganizationMembersResponse"];
export type OrgDomain = components["schemas"]["OrgDomain"];
export type OrgDomainsResponse = components["schemas"]["OrgDomainsResponse"];
export type OrgSSOStatus = components["schemas"]["OrgSSOStatus"];
export type OrgSubscription = components["schemas"]["OrgSubscription"];
export type OrgEntitlements = components["schemas"]["OrgEntitlements"];
export type OrgUsage = components["schemas"]["OrgUsage"];
