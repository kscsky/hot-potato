import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import {
  expect,
  test,
  type APIResponse,
  type BrowserContext,
} from "@playwright/test";
import { loginDemo, uniqueTitle } from "./helpers";

function resolveApiBaseURL(): string {
  const fromEnv = process.env.HP_API_BASE_URL?.trim();
  if (fromEnv) return fromEnv.replace(/\/$/, "");
  try {
    const file = readFileSync(resolve(process.cwd(), "../../.env"), "utf8");
    for (const raw of file.split(/\r?\n/)) {
      const line = raw.trim();
      if (!line || line.startsWith("#")) continue;
      const eq = line.indexOf("=");
      if (eq === -1 || line.slice(0, eq).trim() !== "HP_API_BASE_URL") continue;
      let value = line.slice(eq + 1).trim();
      if (
        (value.startsWith('"') && value.endsWith('"')) ||
        (value.startsWith("'") && value.endsWith("'"))
      ) {
        value = value.slice(1, -1);
      }
      if (value) return value.replace(/\/$/, "");
    }
  } catch {
    // No local .env; fall back to the documented API default.
  }
  return "http://localhost:8080";
}

const apiBaseURL = resolveApiBaseURL();

type Me = {
  user: { id: string; display_name: string };
  memberships: {
    workspace_id: string;
    workspace_slug: string;
    role: string;
  }[];
};

type CreatedRuntime = { runtime: { id: string }; token: string };
type CreatedAgent = { id: string; name: string };
type CreatedIssue = { issue: { id: string }; turns: { id: string }[] };
type Claim = { run_id: string; lease_id: string };

async function call<T>(
  context: BrowserContext,
  method: "GET" | "POST" | "PATCH" | "DELETE",
  path: string,
  options: { data?: unknown; token?: string; csrf?: string } = {},
): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (options.data !== undefined) headers["Content-Type"] = "application/json";
  if (options.token) headers.Authorization = `Bearer ${options.token}`;
  if (options.csrf) headers["X-CSRF-Token"] = options.csrf;

  const response: APIResponse = await context.request.fetch(
    `${apiBaseURL}${path}`,
    { method, headers, data: options.data },
  );
  if (response.status() === 204) return null as T;
  const body = await response.json();
  if (!response.ok()) {
    throw new Error(
      `${method} ${path} -> ${response.status()} ${JSON.stringify(body)}`,
    );
  }
  return body.data as T;
}

async function claimRun(
  context: BrowserContext,
  token: string,
): Promise<Claim> {
  for (let attempt = 0; attempt < 5; attempt += 1) {
    const claim = await call<Claim | null>(
      context,
      "GET",
      "/api/daemon/runs/claim?wait=2s",
      { token },
    );
    if (claim) return claim;
  }
  throw new Error("no run was claimable");
}

test("human and agent comments meet in the inbox and notify", async ({
  page,
  context,
}) => {
  await loginDemo(page);

  const me = await call<Me>(context, "GET", "/api/me");
  const membership = me.memberships.find(
    (item) => item.workspace_slug === "spud-lab",
  );
  if (!membership) throw new Error("demo user is not in spud-lab");
  const workspaceID = membership.workspace_id;
  const csrf = (await context.cookies()).find(
    (c: { name: string; value: string }) => c.name === "hp_csrf",
  )?.value;
  if (!csrf) throw new Error("missing csrf cookie");

  await call(
    context,
    "POST",
    `/api/me/notifications/read-all?workspace_id=${workspaceID}`,
    {
      csrf,
    },
  );

  const title = uniqueTitle("E2E 协作");
  const runtime = await call<CreatedRuntime>(
    context,
    "POST",
    `/api/workspaces/${workspaceID}/runtimes`,
    { csrf, data: { name: uniqueTitle("协作机器") } },
  );
  await call(context, "POST", "/api/daemon/heartbeat", {
    token: runtime.token,
    data: { version: "e2e" },
  });
  const agent = await call<CreatedAgent>(
    context,
    "POST",
    `/api/workspaces/${workspaceID}/agents`,
    {
      csrf,
      data: {
        name: uniqueTitle("协作智能体"),
        color: "potato",
        initials: "协",
        instructions: "",
        runtime_id: runtime.runtime.id,
      },
    },
  );
  const issue = await call<CreatedIssue>(
    context,
    "POST",
    `/api/workspaces/${workspaceID}/issues`,
    {
      csrf,
      data: {
        title,
        description: "E2E 协作链路",
        turns: [
          {
            holder_kind: "agent",
            holder_id: agent.id,
            title: "执行",
            brief: "",
          },
        ],
      },
    },
  );
  const claim = await claimRun(context, runtime.token);

  await page.goto(`/w/spud-lab/issues/${issue.issue.id}`);
  await expect(
    page.getByRole("heading", { level: 1, name: title }),
  ).toBeVisible();

  // 人类先留下上下文。
  await page.getByRole("tab", { name: "讨论" }).click();
  const humanComment = "人类评论 E2E：请同步验收标准。";
  await page.getByLabel("评论正文").fill(humanComment);
  await page.getByRole("button", { name: "发表评论" }).click();
  await expect(page.getByText(humanComment)).toBeVisible();

  // 智能体在 run 执行中通过 daemon 通道评论。
  const agentComment = "Agent 进度 E2E：正在复核交付物。";
  await call(context, "POST", `/api/daemon/runs/${claim.run_id}/comments`, {
    token: runtime.token,
    data: { lease_id: claim.lease_id, body: agentComment },
  });
  await expect(page.getByText(agentComment)).toBeVisible({ timeout: 20_000 });

  // 完成后进入待审核，inbox 与通知实时更新。
  await call(context, "POST", `/api/daemon/runs/${claim.run_id}/complete`, {
    token: runtime.token,
    data: {
      lease_id: claim.lease_id,
      result: {
        delivered: "E2E 交付",
        summary: "协作链路已经跑通。",
        next_brief: "",
        open_questions: [],
      },
    },
  });
  await expect(page.getByRole("button", { name: "批准交接" })).toBeVisible({
    timeout: 20_000,
  });

  const bell = page.getByRole("button", { name: /^通知，\d+ 条未读$/ });
  await expect(bell).toBeVisible({ timeout: 20_000 });
  await bell.click();
  await expect(
    page.getByRole("button", { name: new RegExp(`待审核 · ${title}`) }),
  ).toBeVisible();
  await bell.click();

  await page.getByRole("link", { name: "我的回合" }).click();
  await expect(
    page.getByRole("heading", { level: 2, name: "待我审核" }),
  ).toBeVisible();
  const reviewSection = page.locator("section").filter({
    has: page.getByRole("heading", { level: 2, name: "待我审核" }),
  });
  await expect(reviewSection.getByText(title)).toBeVisible();

  await page.getByRole("button", { name: /^通知，\d+ 条未读$/ }).click();
  await page.getByRole("button", { name: "全部已读" }).click();
  await expect(
    page.getByRole("button", { name: "通知", exact: true }),
  ).toBeVisible({
    timeout: 20_000,
  });
});
