export type ErrorBody = {
  code: string;
  message: string;
  fields?: Record<string, string>;
  request_id?: string;
};

type Envelope<T> = {
  data: T | null;
  error: ErrorBody | null;
};

export class ApiError extends Error {
  readonly code: string;
  readonly status: number;
  readonly fields: Record<string, string>;
  readonly requestId?: string;

  constructor(status: number, body: ErrorBody) {
    super(body.message);
    this.name = "ApiError";
    this.status = status;
    this.code = body.code;
    this.fields = body.fields ?? {};
    this.requestId = body.request_id;
  }
}

export const API_BASE_URL =
  process.env.NEXT_PUBLIC_HP_API_BASE_URL ?? "http://localhost:8080";

function isEnvelope(value: unknown): value is Envelope<unknown> {
  return (
    typeof value === "object" &&
    value !== null &&
    "data" in value &&
    "error" in value
  );
}

function getCookie(name: string): string | null {
  if (typeof document === "undefined") return null;
  const match = document.cookie
    .split("; ")
    .find((entry) => entry.startsWith(`${name}=`));
  return match ? decodeURIComponent(match.slice(name.length + 1)) : null;
}

type RequestOptions = {
  method?: "GET" | "POST" | "PATCH" | "PUT" | "DELETE";
  body?: unknown;
  signal?: AbortSignal;
};

export async function apiUpload<T>(
  path: string,
  formData: FormData,
): Promise<T> {
  const headers = new Headers({ Accept: "application/json" });
  const csrf = getCookie("hp_csrf");
  if (csrf) headers.set("X-CSRF-Token", csrf);

  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${path}`, {
      method: "POST",
      headers,
      credentials: "include",
      body: formData,
    });
  } catch {
    throw new ApiError(0, {
      code: "network_error",
      message: "无法连接服务器，请检查网络后重试。",
    });
  }

  let payload: unknown = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }
  if (!isEnvelope(payload)) {
    throw new ApiError(response.status, {
      code: "invalid_response",
      message: "服务器返回了无法识别的响应。",
    });
  }
  if (!response.ok || payload.error) {
    throw new ApiError(
      response.status,
      payload.error ?? { code: "request_failed", message: "上传失败。" },
    );
  }
  if (payload.data === null) {
    throw new ApiError(response.status, {
      code: "invalid_response",
      message: "服务器返回了空响应。",
    });
  }
  return payload.data as T;
}

export async function apiFetch<T>(
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  const method = options.method ?? "GET";
  const headers = new Headers({ Accept: "application/json" });

  if (options.body !== undefined) {
    headers.set("Content-Type", "application/json");
  }
  if (method !== "GET") {
    const csrf = getCookie("hp_csrf");
    if (csrf) headers.set("X-CSRF-Token", csrf);
  }

  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${path}`, {
      method,
      headers,
      credentials: "include",
      body:
        options.body === undefined ? undefined : JSON.stringify(options.body),
      signal: options.signal,
    });
  } catch {
    throw new ApiError(0, {
      code: "network_error",
      message: "无法连接服务器，请检查网络后重试。",
    });
  }

  let payload: unknown = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }

  if (!isEnvelope(payload)) {
    throw new ApiError(response.status, {
      code: "invalid_response",
      message: "服务器返回了无法识别的响应。",
    });
  }

  if (!response.ok || payload.error) {
    throw new ApiError(
      response.status,
      payload.error ?? {
        code: "request_failed",
        message: "请求失败。",
      },
    );
  }

  if (payload.data === null) {
    throw new ApiError(response.status, {
      code: "invalid_response",
      message: "服务器返回了空响应。",
    });
  }

  return payload.data as T;
}
