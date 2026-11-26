import { expect, test, type Page } from "@playwright/test";
import type { Agent, KnowledgeEntry, MCPServer } from "../src/lib/api/types";
import { loginDemo } from "./helpers";

async function prepare(page: Page) {
  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  await loginDemo(page);
  return pageErrors;
}

async function mockResource(
  page: Page,
  path: string,
  data: unknown,
  mutations: string[],
) {
  await page.route(`**${path}*`, async (route) => {
    const request = route.request();
    if (new URL(request.url()).pathname !== path) {
      await route.continue();
      return;
    }
    if (request.method() !== "GET") {
      mutations.push(`${request.method()} ${path}`);
      await route.fulfill({
        status: 500,
        json: { data: null, error: { message: "验收中不应提交变更" } },
      });
      return;
    }
    await route.fulfill({ json: { data, error: null } });
  });
}

async function expectNoHorizontalOverflow(page: Page) {
  await expect
    .poll(() =>
      page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    )
    .toBe(true);
}

const mcpServer = {
  id: "mcp-e2e",
  name: "jira-e2e",
  transport: "stdio",
  command: "npx -y jira-mcp",
  url: "",
  enabled: true,
  status: "ok",
  status_detail: "",
  tools: [{ name: "jira_get_issue", description: "读取 Jira 任务" }],
  clarify_tools: ["jira_get_issue"],
  agents: [],
  env_keys: [],
  header_keys: [],
  last_probe_at: null,
  created_at: "2026-11-24T00:00:00Z",
  updated_at: "2026-11-24T00:00:00Z",
} as unknown as MCPServer;

const knowledgeEntry = {
  id: "knowledge-e2e",
  title: "发布确认约定",
  body: "发布前必须确认回滚路径。",
  kind: "release",
  source_kind: "manual",
  created_by: "demo-user",
  created_by_name: "演示用户",
  citation_count: 3,
  published_at: "2026-11-24T00:00:00Z",
  archived_at: null,
  created_at: "2026-11-24T00:00:00Z",
  updated_at: "2026-11-24T00:00:00Z",
} as unknown as KnowledgeEntry;

const agent = {
  id: "agent-e2e",
  name: "验收智能体",
  color: "leaf",
  initials: "验",
  instructions: "验证高风险确认交互。",
  enabled: true,
  runtime_id: "runtime-e2e",
  runtime_name: "本机运行时",
  runtime_online: true,
  execution_mode: "runtime",
  owner_user_id: "demo-user",
  adapter_id: "deepseek",
  model: "",
  turn_timeout_minutes: 0,
  mention_enabled: false,
  max_concurrency: 1,
  usage_count: 2,
  created_at: "2026-11-24T00:00:00Z",
  updated_at: "2026-11-24T00:00:00Z",
} as unknown as Agent;

test("MCP 删除先说明后果，取消不发送变更", async ({ page }) => {
  const pageErrors = await prepare(page);
  const mutations: string[] = [];
  await mockResource(
    page,
    "/api/workspaces/spud-lab/mcp-servers",
    { servers: [mcpServer] },
    mutations,
  );
  await page.goto("/w/spud-lab/mcp");

  const card = page.locator("li").filter({ hasText: mcpServer.name });
  await card.getByRole("button", { name: "删除", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "删除服务器配置？" });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("会发生什么");
  await expect(dialog).toContainText("什么会保留");
  const cancel = dialog.getByRole("button", { name: "取消", exact: true });
  await expect(cancel).toBeFocused();
  await expect(
    dialog.getByRole("button", { name: "删除服务器配置" }),
  ).toBeEnabled();
  await cancel.click();

  await expect(dialog).toHaveCount(0);
  expect(mutations).toEqual([]);
  expect(pageErrors).toEqual([]);
});

test("知识归档可用 Esc 取消，历史引用说明保留", async ({ page }) => {
  const pageErrors = await prepare(page);
  const mutations: string[] = [];
  await mockResource(
    page,
    "/api/workspaces/spud-lab/knowledge",
    {
      entries: [knowledgeEntry],
      counts: { all: 1, draft: 0, published: 1, archived: 0 },
      retrieval_mode: "keyword",
      embedding_status: "disabled",
    },
    mutations,
  );
  await page.goto("/w/spud-lab/knowledge");

  await page
    .getByRole("button", { name: knowledgeEntry.title, exact: true })
    .click();
  await page.getByRole("button", { name: "归档", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "归档这条知识？" });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("历史正式运行中的引用、来源和交接证据");
  await page.keyboard.press("Escape");

  await expect(dialog).toHaveCount(0);
  expect(mutations).toEqual([]);
  expect(pageErrors).toEqual([]);
});

test("智能体删除必须勾选，手机端重开后重置确认", async ({ page }) => {
  const pageErrors = await prepare(page);
  const mutations: string[] = [];
  await mockResource(
    page,
    "/api/workspaces/spud-lab/agents",
    { agents: [agent] },
    mutations,
  );
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/w/spud-lab/agents");

  const card = page.locator("li").filter({ hasText: agent.name });
  await card.getByRole("button", { name: "删除", exact: true }).click();
  const dialog = page.getByRole("dialog", {
    name: `删除智能体 ${agent.name}？`,
  });
  const confirm = dialog.getByRole("button", { name: "删除智能体" });
  await expect(dialog).toBeVisible();
  await expect(confirm).toBeDisabled();
  await expectNoHorizontalOverflow(page);
  const bounds = await dialog.boundingBox();
  expect(bounds?.width).toBeLessThanOrEqual(390);
  expect(bounds?.height).toBeLessThanOrEqual(844);

  await dialog.getByRole("checkbox").check();
  await expect(confirm).toBeEnabled();
  await dialog.getByRole("button", { name: "取消", exact: true }).click();
  await expect(dialog).toHaveCount(0);

  await card.getByRole("button", { name: "删除", exact: true }).click();
  await expect(confirm).toBeDisabled();
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  expect(mutations).toEqual([]);
  expect(pageErrors).toEqual([]);
});
