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
    // Fall through to the documented default.
  }
  return "http://localhost:8080";
}

const apiBaseURL = resolveApiBaseURL();

type Me = {
  memberships: { workspace_id: string; workspace_slug: string }[];
};

async function call<T>(
  context: BrowserContext,
  method: "GET" | "POST",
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
  const body = await response.json();
  if (!response.ok()) {
    throw new Error(
      `${method} ${path} -> ${response.status()} ${JSON.stringify(body)}`,
    );
  }
  return body.data as T;
}

test("memory is injected, cited, and deposited back", async ({
  page,
  context,
}) => {
  await loginDemo(page);

  const memoryTitle = uniqueTitle("E2E 记忆规范");
  const memoryBody = `${memoryTitle}：发布必须附带回滚步骤。`;
  await page.goto("/w/spud-lab/knowledge");
  await page.getByRole("button", { name: "新建记忆" }).click();
  await page.getByLabel("标题").fill(memoryTitle);
  await page.getByLabel("内容").fill(memoryBody);
  await page.getByRole("button", { name: "保存", exact: true }).click();
  await expect(page.getByRole("heading", { name: memoryTitle })).toBeVisible();

  const me = await call<Me>(context, "GET", "/api/me");
  const membership = me.memberships.find(
    (item) => item.workspace_slug === "spud-lab",
  );
  if (!membership) throw new Error("demo user is not in spud-lab");
  const workspaceID = membership.workspace_id;
  const csrf = (await context.cookies()).find(
    (cookie: { name: string }) => cookie.name === "hp_csrf",
  )?.value;
  if (!csrf) throw new Error("missing csrf cookie");

  const runtime = await call<{ runtime: { id: string }; token: string }>(
    context,
    "POST",
    `/api/workspaces/${workspaceID}/runtimes`,
    { csrf, data: { name: uniqueTitle("记忆机器") } },
  );
  await call(context, "POST", "/api/daemon/heartbeat", {
    token: runtime.token,
    data: { version: "e2e" },
  });
  const agent = await call<{ id: string }>(
    context,
    "POST",
    `/api/workspaces/${workspaceID}/agents`,
    {
      csrf,
      data: {
        name: uniqueTitle("记忆智能体"),
        color: "leaf",
        initials: "忆",
        instructions: "",
        runtime_id: runtime.runtime.id,
      },
    },
  );
  const issue = await call<{ issue: { id: string } }>(
    context,
    "POST",
    `/api/workspaces/${workspaceID}/issues`,
    {
      csrf,
      data: {
        title: memoryTitle,
        description: "验证团队记忆进入运行",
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

  await page.goto(`/w/spud-lab/issues/${issue.issue.id}`);
  await expect(page.getByText(/带入 \d+ 条/)).toBeVisible({
    timeout: 20_000,
  });

  const claim = await call<{ run_id: string; lease_id: string }>(
    context,
    "GET",
    "/api/daemon/runs/claim?wait=3s",
    { token: runtime.token },
  );
  await call(context, "POST", `/api/daemon/runs/${claim.run_id}/complete`, {
    token: runtime.token,
    data: {
      lease_id: claim.lease_id,
      result: {
        delivered: "完成",
        summary: "已完成记忆任务。",
        next_brief: "",
        open_questions: [],
        citations: ["M1"],
      },
    },
  });

  await page.reload();
  await expect(page.getByText(/引用了 1 条/)).toBeVisible({
    timeout: 20_000,
  });
  await page.getByText("查看引用明细").click();
  await expect(page.getByText("已引用")).toBeVisible();
  await expect(page.getByText(memoryTitle).last()).toBeVisible();

  await page.getByRole("button", { name: "沉淀为团队记忆" }).click();
  const depositBody = `${memoryTitle} 的沉淀结论：回滚步骤已确认。`;
  await page.getByLabel("正文", { exact: true }).fill(depositBody);
  await page.getByRole("button", { name: "确认沉淀" }).click();
  await expect(page.getByText("已沉淀到团队记忆。")).toBeVisible();

  await page.goto("/w/spud-lab/knowledge");
  await page.getByLabel("搜索团队记忆").fill(memoryTitle);
  await page.getByRole("button", { name: "搜索", exact: true }).click();
  await expect(
    page.locator("li").filter({ hasText: depositBody }),
  ).toBeVisible();
});
