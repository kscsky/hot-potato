export type Membership = {
  workspace_id: string;
  workspace_name: string;
  workspace_slug: string;
  role: string;
};

export type Me = {
  user: { id: string; email: string; display_name: string };
  memberships: Membership[];
  csrf_token: string;
};

export type InboxItem = {
  kind: string;
  issue_id: string;
  issue_title: string;
  turn_id: string;
  turn_title: string;
  position: number;
  state: string;
  waiting_reason: string | null;
  holder_kind: string;
  holder_label: string;
  updated_at: string;
};

export type InboxResponse = {
  items: InboxItem[];
  counts: Record<string, number>;
};

export type Handoff = {
  summary: string;
  next_brief: string;
  open_questions: string[];
  accepted_at: string | null;
};

export type Turn = {
  id: string;
  position: number;
  title: string;
  state: string;
  holder_kind: string;
  holder_label: string;
  handoff: Handoff | null;
};

export type IssueDetail = {
  issue: {
    id: string;
    title: string;
    status: string;
    description: string;
    created_at: string;
  };
  turns: Turn[];
  current_turn_id: string | null;
};

export type Comment = {
  id: string;
  author_kind: string;
  author_label: string;
  body: string;
  created_at: string;
};

export type DeviceSession = {
  id: string;
  device_name: string;
  platform: string;
  app_version: string;
  last_seen_at: string;
  current: boolean;
};
