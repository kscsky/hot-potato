import { readFileSync } from "node:fs";
import { createServer } from "node:http";
import { resolve } from "node:path";
import {
  expect,
  test as base,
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

type FakeEmbedding = {
  port: number;
  setAvailable: (available: boolean) => void;
};

const test = base.extend<{ fakeEmbedding: FakeEmbedding }>({
  fakeEmbedding: async ({}, provide) => {
    let available = true;
    const server = createServer((request, response) => {
      if (request.method !== "POST" || request.url !== "/v1/embeddings") {
        response.writeHead(404).end();
        return;
      }
      let raw = "";
      request.on("data", (chunk: Buffer) => {
        raw += chunk.toString("utf8");
      });
      request.on("end", () => {
        if (!available) {
          response
            .writeHead(503, { "Content-Type": "application/json" })
            .end(JSON.stringify({ error: { message: "controlled outage" } }));
          return;
        }
        const input = JSON.parse(raw) as {
          input: string[] | string;
          model?: string;
        };
        const inputs = Array.isArray(input.input) ? input.input : [input.input];
        const data = inputs.map((text, index) => {
          const vector = Array.from({ length: 16 }, () => 0);
          for (const character of text) {
            const codePoint = character.codePointAt(0) ?? 0;
            const bucket = codePoint % vector.length;
            vector[bucket] = (vector[bucket] ?? 0) + 1;
          }
          const norm = Math.sqrt(
            vector.reduce((sum, value) => sum + value * value, 0),
          );
          return {
            object: "embedding",
            index,
            embedding: vector.map((value) => value / norm),
          };
        });
        response
          .writeHead(200, { "Content-Type": "application/json" })
          .end(JSON.stringify({ object: "list", data, model: input.model }));
      });
    });
    await new Promise<void>((resolveListen, rejectListen) => {
      server.once("error", rejectListen);
      server.listen(0, "127.0.0.1", () => resolveListen());
    });
    const address = server.address();
    if (!address || typeof address === "string") {
      throw new Error("embedding test server has no TCP port");
    }

    await provide({
      port: address.port,
      setAvailable: (value) => {
        available = value;
      },
    });
    await new Promise<void>((resolveClose, rejectClose) => {
      server.close((error) => {
        if (error) rejectClose(error);
        else resolveClose();
      });
    });
  },
});

async function configureFakeEmbedding(
  context: BrowserContext,
  workspaceID: string,
  csrf: string,
  port: number,
): Promise<string> {
  const model = `fake-embedding-${Date.now()}`;
  await call(
    context,
    "POST",
    `/api/workspaces/${workspaceID}/knowledge/model-profiles`,
    {
      csrf,
      data: {
        provider: "custom",
        base_url: `http://127.0.0.1:${port}/v1`,
        model,
        dims: 16,
        api_key: "local-e2e-only",
      },
    },
  );
  await expect
    .poll(async () => {
      const status = await call<{ model: string }>(
        context,
        "GET",
        `/api/workspaces/${workspaceID}/knowledge/index-status`,
      );
      return status.model;
    })
    .toBe(model);
  return model;
}

test("published knowledge is injected, reviewed, cited, and deposited as a draft", async ({
  page,
  context,
  fakeEmbedding,
}) => {
  await loginDemo(page);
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
  await configureFakeEmbedding(context, workspaceID, csrf, fakeEmbedding.port);

  const memoryTitle = uniqueTitle("E2E 知识规范");
  const memoryBody = `${memoryTitle}：发布必须附带回滚步骤。`;
  await page.goto("/w/spud-lab/knowledge");
  await page.getByRole("button", { name: "新建知识" }).first().click();
  await page.getByLabel("标题").fill(memoryTitle);
  await page.getByLabel("正文").fill(memoryBody);
  await page.getByRole("button", { name: "保存并发布", exact: true }).click();
  await expect(page.getByRole("status")).toContainText("已发布");
  await expect(
    page.getByRole("button", { name: memoryTitle, exact: true }),
  ).toBeVisible();

  const runtime = await call<{ runtime: { id: string }; token: string }>(
    context,
    "POST",
    `/api/workspaces/${workspaceID}/runtimes`,
    { csrf, data: { name: uniqueTitle("知识机器") } },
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
        name: uniqueTitle("知识智能体"),
        color: "leaf",
        initials: "知",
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
        description: "验证已发布知识进入运行",
        auto_start: true,
        turns: [
          {
            holder_kind: "agent",
            holder_id: agent.id,
            title: "执行",
            brief: "核对发布与回滚规范",
          },
        ],
      },
    },
  );

  await page.goto(`/w/spud-lab/issues/${issue.issue.id}`);
  await expect(page.getByText(/带入 \d+ 条/)).toBeVisible({
    timeout: 20_000,
  });

  const claim = await call<{
    run_id: string;
    lease_id: string;
    knowledge_note: string;
  }>(context, "GET", "/api/daemon/runs/claim?wait=3s", {
    token: runtime.token,
  });
  expect(claim.knowledge_note).toContain(memoryTitle);
  expect(claim.knowledge_note).toContain("发布必须附带回滚步骤");
  const marker = claim.knowledge_note
    .split("\n")
    .find((line) => line.endsWith(`] ${memoryTitle}`))
    ?.match(/^\[(M\d+)\] /)?.[1];
  if (!marker) throw new Error("injected knowledge has no citation marker");
  await call(context, "POST", `/api/daemon/runs/${claim.run_id}/complete`, {
    token: runtime.token,
    data: {
      lease_id: claim.lease_id,
      result: {
        delivered: "完成",
        summary: `已完成知识任务，并遵循 [${marker}] 的回滚步骤。`,
        next_brief: "",
        open_questions: [],
        citations: [],
      },
    },
  });

  await page.reload();
  await expect(page.getByText("引用登记待核验")).toBeVisible({
    timeout: 20_000,
  });
  await page.getByRole("button", { name: "核验并登记引用" }).click();
  const align = page.getByRole("button", { name: `登记 ${marker} 引用` });
  await expect(align).toBeDisabled();
  await page.getByLabel(`确认摘要中的 [${marker}] 指向上述知识`).check();
  await align.click();
  await expect(page.getByText(`${marker} 引用已由人工核验`)).toBeVisible();
  await expect(page.getByText(/有效引用 1 条/)).toBeVisible();
  await page.getByText("查看带入与引用明细").click();
  await expect(page.getByText("人工核验为正式引用")).toBeVisible();

  await page.getByRole("button", { name: "保存为知识草稿" }).click();
  const depositTitle = uniqueTitle("E2E 任务沉淀");
  const depositBody = `${depositTitle}：回滚步骤已确认。`;
  await page.getByLabel("标题", { exact: true }).fill(depositTitle);
  await page.getByLabel("正文", { exact: true }).fill(depositBody);
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(
    page.getByText("已保存为知识草稿；发布后才会进入后续任务。"),
  ).toBeVisible();

  await page.goto("/w/spud-lab/knowledge");
  await page.getByRole("tab", { name: /待发布/ }).click();
  await expect(
    page.getByRole("button", { name: depositTitle, exact: true }),
  ).toBeVisible();

  await page.getByLabel("搜索知识库").fill(depositTitle);
  await page.getByRole("button", { name: "搜索", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "这次检索，为什么是它？" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: depositTitle, exact: true }),
  ).toHaveCount(0);

  await page.getByRole("button", { name: "返回知识库" }).click();
  await page.getByRole("tab", { name: /待发布/ }).click();
  await page.getByRole("button", { name: depositTitle, exact: true }).click();
  await page.getByRole("button", { name: "发布知识", exact: true }).click();
  await expect(page.getByRole("status")).toContainText("已发布");
  await page.getByRole("button", { name: "关闭", exact: true }).click();

  await page.getByLabel("搜索知识库").fill(depositTitle);
  await page.getByRole("button", { name: "搜索", exact: true }).click();
  await expect(
    page.getByRole("button", { name: depositTitle, exact: true }),
  ).toBeVisible();

  await page.getByLabel("搜索知识库").fill(memoryTitle);
  await page.getByRole("button", { name: "重新检索" }).click();
  await page.getByRole("button", { name: memoryTitle, exact: true }).click();
  await expect(page.getByText(/^已带入 · /)).toBeVisible();
  await expect(
    page.getByRole("link", { name: `[${marker}] ${memoryTitle}`, exact: true }),
  ).toHaveAttribute("href", `/w/spud-lab/issues/${issue.issue.id}`);
});

test("index outage retains the published body and recovers into semantic retrieval", async ({
  page,
  context,
  fakeEmbedding,
}) => {
  await loginDemo(page);
  const me = await call<Me>(context, "GET", "/api/me");
  const membership = me.memberships.find(
    (item) => item.workspace_slug === "spud-lab",
  );
  if (!membership) throw new Error("demo user is not in spud-lab");
  const csrf = (await context.cookies()).find(
    (cookie) => cookie.name === "hp_csrf",
  )?.value;
  if (!csrf) throw new Error("missing csrf cookie");
  const model = await configureFakeEmbedding(
    context,
    membership.workspace_id,
    csrf,
    fakeEmbedding.port,
  );

  const memoryTitle = uniqueTitle("E2E 索引故障恢复");
  const memoryBody = `${memoryTitle}：向量服务恢复后，必须可以只重建索引，不重写正文。`;
  await page.goto("/w/spud-lab/knowledge");
  await page.getByRole("button", { name: "新建知识" }).first().click();
  await page.getByLabel("标题").fill(memoryTitle);
  await page.getByLabel("正文").fill(memoryBody);
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(
    page.getByText("草稿已保存，不会进入索引或任务上下文。"),
  ).toBeVisible();

  await page.getByRole("button", { name: memoryTitle, exact: true }).click();
  fakeEmbedding.setAvailable(false);
  await page.getByRole("button", { name: "发布知识", exact: true }).click();
  await expect(
    page.getByText("正文已发布，但索引失败；可直接重试，无需重新填写。"),
  ).toBeVisible();
  await expect(page.getByText("正文没有丢，检索尚未开放。")).toBeVisible();
  await expect(page.getByText(memoryBody).last()).toBeVisible();

  fakeEmbedding.setAvailable(true);
  await page.getByRole("button", { name: "重试生成向量" }).click();
  await expect(
    page.getByText("索引已恢复，正文分块现在可以参与检索。"),
  ).toBeVisible();
  await expect(
    page.getByText(new RegExp(`${model} · 实测 16 维`)),
  ).toBeVisible();
  await page.getByRole("button", { name: "关闭", exact: true }).click();

  await page.getByLabel("搜索知识库").fill(memoryTitle);
  await page.getByRole("button", { name: "搜索", exact: true }).click();
  const semanticSearch = page.waitForResponse((response) =>
    response.url().includes("mode=semantic"),
  );
  await page.getByRole("button", { name: "语义", exact: true }).click();
  expect((await semanticSearch).ok()).toBe(true);
  await expect(
    page.getByRole("button", { name: memoryTitle, exact: true }),
  ).toBeVisible();
  const resultCard = page.locator(".kb5-result-card").filter({
    has: page.getByRole("button", { name: memoryTitle, exact: true }),
  });
  const semanticScore = resultCard
    .locator(".kb5-score-grid > div")
    .first()
    .locator("strong");
  await expect(semanticScore).toHaveText(/^\d+\.\d{3}$/);
  expect(Number(await semanticScore.textContent())).toBeGreaterThan(0);
  await expect(
    page.getByText(`发送给 ${model} 的查询文本 · 16 维`),
  ).toBeVisible();
});
