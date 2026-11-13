export type DaemonStatus = "stopped" | "starting" | "running" | "error";

export type SandboxMode = "none" | "container";

export interface RepoGitInfo {
  branch?: string;
  clean?: boolean;
  ahead?: number;
  behind?: number;
  changes?: number;
  last_commit?: string;
}

export interface BoundRepo {
  id: string;
  name: string;
  mode: string;
  default_branch: string;
  path: string;
  git: RepoGitInfo;
}

export interface PendingRepo {
  id: string;
  name: string;
  mode: string;
  default_branch: string;
}

export interface RepoState {
  bound: BoundRepo[];
  pending: PendingRepo[];
  serverError: string;
}

export interface DesktopState {
  /** token 已配置，可以直接进 web */
  configured: boolean;
  serverUrl: string;
  hasToken: boolean;
  sandbox: SandboxMode;
  workRoot: string;
  autoStart: boolean;
  bindAddr: string;
  tlsSkipVerify: boolean;
  daemon: {
    status: DaemonStatus;
    pid: number | null;
    lastError: string;
    binaryExists: boolean;
    binaryPath: string;
  };
  repos: RepoState | null;
}

export interface SaveConfigPatch {
  serverUrl?: string;
  runtimeToken?: string;
  sandbox?: SandboxMode;
  workRoot?: string;
  autoStart?: boolean;
  tlsSkipVerify?: boolean;
}

export interface BindResult {
  ok: boolean;
  error?: string;
}
