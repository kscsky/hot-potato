import type {
  Comment, DeviceSession, InboxResponse, IssueDetail, Me,
} from "./types";

type Envelope<T> = {
  data: T | null;
  error: { code: string; message: string } | null;
};

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

export class ApiClient {
  baseUrl: string;
  csrfToken = "";

  constructor(baseUrl: string) {
    this.baseUrl = normalizeBaseUrl(baseUrl);
  }

  private async request<T>(
    path: string,
    options: { method?: string; body?: unknown } = {},
  ): Promise<T> {
    const method = options.method ?? "GET";
    const headers: Record<string, string> = { Accept: "application/json" };
    if (options.body !== undefined) headers["Content-Type"] = "application/json";
    if (method !== "GET" && this.csrfToken) {
      headers["X-CSRF-Token"] = this.csrfToken;
    }
    let response: Response;
    try {
      response = await fetch(this.baseUrl + path, {
        method,
        headers,
        credentials: "include",
        body: options.body === undefined ? undefined : JSON.stringify(options.body),
      });
    } catch {
      throw new ApiError(0, "network_error", "无法连接服务器，请检查地址与网络。");
    }
    let payload: Envelope<T> | null = null;
    try {
      payload = (await response.json()) as Envelope<T>;
    } catch {
      payload = null;
    }
    if (!payload || !("data" in payload) || !("error" in payload)) {
      throw new ApiError(response.status, "invalid_response", "服务器返回了无法识别的响应。");
    }
    if (!response.ok || payload.error || payload.data === null) {
      throw new ApiError(
        response.status,
        payload.error?.code ?? "request_failed",
        payload.error?.message ?? "请求失败，请重试。",
      );
    }
    return payload.data;
  }

  async login(email: string, password: string): Promise<Me> {
    const me = await this.request<Me>("/api/auth/login", {
      method: "POST",
      body: { email, password },
    });
    this.csrfToken = me.csrf_token;
    return me;
  }

  async me(): Promise<Me> {
    const me = await this.request<Me>("/api/me");
    if (me.csrf_token) this.csrfToken = me.csrf_token;
    return me;
  }

  inbox(slug: string): Promise<InboxResponse> {
    return this.request(`/api/workspaces/${encodeURIComponent(slug)}/inbox`);
  }

  issue(slug: string, issueId: string): Promise<IssueDetail> {
    return this.request(
      `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}`,
    );
  }

  comments(slug: string, issueId: string): Promise<{ comments: Comment[] }> {
    return this.request(
      `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/comments?limit=100`,
    );
  }

  approve(slug: string, issueId: string, turnId: string): Promise<unknown> {
    return this.request(
      `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/turns/${encodeURIComponent(turnId)}/approve`,
      { method: "POST" },
    );
  }

  comment(slug: string, issueId: string, body: string): Promise<Comment> {
    return this.request(
      `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/comments`,
      { method: "POST", body: { body } },
    );
  }

  devices(): Promise<{ devices: DeviceSession[] }> {
    return this.request("/api/me/devices");
  }

  revokeDevice(id: string): Promise<unknown> {
    return this.request(`/api/me/devices/${encodeURIComponent(id)}`, {
      method: "DELETE",
    });
  }

  registerPushToken(input: {
    token: string;
    platform: string;
    workspaceId: string;
  }): Promise<unknown> {
    return this.request("/api/me/push-tokens", {
      method: "POST",
      body: {
        provider: "expo",
        token: input.token,
        platform: input.platform,
        workspace_id: input.workspaceId,
      },
    });
  }

  async logout(): Promise<void> {
    try {
      await this.request("/api/auth/logout", { method: "POST" });
    } catch {
      // Local sign-out still clears the session UI.
    }
  }
}

export function normalizeBaseUrl(raw: string): string {
  const trimmed = raw.trim().replace(/\/+$/, "");
  if (!/^https?:\/\/[^\s]+$/.test(trimmed)) {
    throw new Error("服务器地址必须以 http:// 或 https:// 开头。");
  }
  return trimmed;
}
