import { expect, test, type Page } from "@playwright/test";
import type {
  Artifact,
  Attachment,
  IssueDetail,
  RunEvent,
} from "../src/lib/api/types";
import { loginDemo } from "./helpers";

const issueId = "e2e-intervention";
const turnId = "turn-e2e-intervention";
const runId = "run-e2e-intervention";
const artifactId = "artifact-e2e-intervention";
const attachmentId = "attachment-e2e-intervention";
const createdAt = "2026-11-18T06:00:00Z";

const artifact: Artifact = {
  id: artifactId,
  run_id: runId,
  issue_id: issueId,
  kind: "file",
  name: "job_009.log",
  mime_type: "text/plain",
  size_bytes: 81,
  sha256: "abc123",
  external_url: "",
  created_at: createdAt,
};

const attachment: Attachment = {
  id: attachmentId,
  issue_id: issueId,
  comment_id: null,
  name: "登录处理说明.txt",
  mime_type: "text/plain",
  size_bytes: 29,
  sha256: "def456",
  created_at: createdAt,
};

const detail: IssueDetail = {
  issue: {
    id: issueId,
    workspace_id: "workspace-e2e",
    title: "BOSS 职位数据采集 · 人工介入验收",
    description: "验证失败后的就地接管、真实续跑和文件预览。",
    status: "active",
    created_by: "demo-user",
    created_at: createdAt,
    updated_at: createdAt,
  },
  turns: [
    {
      id: turnId,
      position: 1,
      title: "采集并核对职位信息",
      brief: "保留已经完成的采集结果，处理登录问题后继续。",
      holder_kind: "agent",
      holder_id: "agent-e2e",
      holder_label: "采集智能体",
      holder_color: "#527078",
      state: "waiting",
      waiting_reason: "agent_failed",
      started_at: createdAt,
      completed_at: null,
      handoff: null,
    },
  ],
  current_turn_id: turnId,
  latest_handoff: null,
  latest_run: {
    id: runId,
    issue_id: issueId,
    turn_id: turnId,
    agent_id: "agent-e2e",
    runtime_id: "runtime-e2e",
    runtime_name: "本机运行时",
    status: "failed",
    attempt: 1,
    max_attempts: 2,
    error_code: "external_auth_required",
    error_message:
      "BOSS joblist API 返回 code 38「请登录后使用」，随后出现 code 35「IP异常」。",
    started_at: createdAt,
    finished_at: "2026-11-18T06:04:00Z",
    sandbox_kind: "none",
    sandbox_ref: "",
    created_at: createdAt,
  },
  activities: [],
};

const events: RunEvent[] = [
  {
    id: 1,
    seq: 1,
    kind: "stdout",
    content: "读取职位列表",
    payload: {
      type: "tool",
      title: "调用 BOSS joblist API",
      detail: "GET /joblist · code 38",
      duration_ms: 1840,
    },
    created_at: createdAt,
  },
  {
    id: 2,
    seq: 2,
    kind: "stderr",
    content: "访问受限",
    payload: {
      type: "error",
      title: "登录与访问检查未通过",
      detail: "请通过官方渠道处理，不要绕过平台限制。",
      duration_ms: 320,
    },
    created_at: "2026-11-18T06:01:00Z",
  },
];

async function mockIntervention(page: Page) {
  let retryBody: { resume: boolean; note: string } | null = null;

  await page.route(
    new RegExp(`/api/workspaces/spud-lab/issues/${issueId}(?:/|$)`),
    async (route) => {
      const request = route.request();
      const path = new URL(request.url()).pathname;
      if (path.endsWith("/events")) {
        await route.abort();
        return;
      }
      if (path.endsWith(`/turns/${turnId}/retry`)) {
        retryBody = request.postDataJSON() as { resume: boolean; note: string };
        await route.fulfill({ json: { data: detail, error: null } });
        return;
      }
      if (path.endsWith(`/issues/${issueId}`)) {
        await route.fulfill({ json: { data: detail, error: null } });
        return;
      }
      if (path.endsWith("/clarification")) {
        await route.fulfill({
          json: { data: { clarification: null }, error: null },
        });
        return;
      }
      if (path.endsWith("/comments")) {
        await route.fulfill({ json: { data: { comments: [] }, error: null } });
        return;
      }
      if (path.endsWith("/artifacts")) {
        await route.fulfill({
          json: { data: { artifacts: [artifact] }, error: null },
        });
        return;
      }
      if (path.endsWith("/attachments")) {
        await route.fulfill({
          json: { data: { attachments: [attachment] }, error: null },
        });
        return;
      }
      if (path.endsWith("/links")) {
        await route.fulfill({ json: { data: { links: [] }, error: null } });
        return;
      }
      if (path.endsWith("/invocations")) {
        await route.fulfill({
          json: { data: { invocations: [], next_cursor: null }, error: null },
        });
        return;
      }
      await route.continue();
    },
  );
  await page.route(
    `**/api/workspaces/spud-lab/runs/${runId}/events*`,
    (route) =>
      route.fulfill({
        json: { data: { events, next_after: 2 }, error: null },
      }),
  );
  await page.route(
    `**/api/workspaces/spud-lab/runs/${runId}/citations`,
    (route) =>
      route.fulfill({ json: { data: { citations: [] }, error: null } }),
  );
  await page.route(
    `**/api/workspaces/spud-lab/artifacts/${artifactId}/download`,
    (route) =>
      route.fulfill({
        contentType: "text/plain; charset=utf-8",
        body: "11:37:01 启动 Agent CLI\n11:37:03 调用 BOSS joblist API · 1.8s\n11:37:04 登录与访问检查未通过 · code 38",
      }),
  );
  await page.route(
    `**/api/workspaces/spud-lab/attachments/${attachmentId}/download`,
    (route) =>
      route.fulfill({
        contentType: "text/plain; charset=utf-8",
        body: "已在官方渠道完成登录，请从已有产物继续。",
      }),
  );

  return () => retryBody;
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

test("人工介入支持真实续跑、产物与附件预览及手机布局", async ({ page }) => {
  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  await loginDemo(page);
  const retryBody = await mockIntervention(page);
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`/w/spud-lab/issues/${issueId}`);

  await expect(
    page.getByRole("heading", { name: "登录或访问受限，需要你处理" }),
  ).toBeVisible();
  await expect(page.locator(".ip-shell")).toContainText(runId);
  await expect(page.locator(".ip-shell")).toContainText("code 38");
  await expect(page.locator(".ip-log-list")).toContainText(
    "调用 BOSS joblist API",
  );
  await expect(page.getByRole("heading", { name: "讨论" })).toHaveCount(0);
  await expectNoHorizontalOverflow(page);

  const artifactPreview = page
    .locator(".ip-shell")
    .getByRole("button", { name: "预览 job_009.log" });
  await artifactPreview.click();
  let dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("启动 Agent CLI");
  await expect(dialog).toContainText("调用 BOSS joblist API");
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(artifactPreview).toBeFocused();

  const attachmentPreview = page
    .locator("#issue-artifacts")
    .getByRole("button", { name: "预览 登录处理说明.txt" });
  await attachmentPreview.click();
  dialog = page.getByRole("dialog");
  await expect(dialog).toContainText(
    "已在官方渠道完成登录，请从已有产物继续。",
  );
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);

  await page
    .getByLabel("补充说明（最多 500 字，原样带入续跑提示词）")
    .fill("已完成官方登录，从现有产物继续，不要重复抓取列表。");
  await page.getByRole("button", { name: "处理后继续" }).click();
  await expect
    .poll(() => retryBody())
    .toEqual({
      resume: true,
      note: "已完成官方登录，从现有产物继续，不要重复抓取列表。",
    });

  await page.getByRole("button", { name: "全新重试" }).click();
  dialog = page.getByRole("dialog", { name: "清空本次运行目录并重试？" });
  const freshConfirm = dialog.getByRole("button", {
    name: "清空运行目录并重试",
  });
  await expect(dialog).toBeVisible();
  await expect(freshConfirm).toBeDisabled();
  await dialog.getByRole("checkbox").check();
  await expect(freshConfirm).toBeEnabled();
  await freshConfirm.click();
  await expect.poll(() => retryBody()).toEqual({ resume: false, note: "" });
  await expect(dialog).toHaveCount(0);

  await page.setViewportSize({ width: 390, height: 844 });
  await expect(
    page.getByRole("heading", { name: "登录或访问受限，需要你处理" }),
  ).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await expect
    .poll(() =>
      page.locator(".ip-progress").evaluate((element) => {
        return getComputedStyle(element).gridTemplateColumns.split(" ").length;
      }),
    )
    .toBe(1);
  await artifactPreview.click();
  dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  const drawerBounds = await dialog.boundingBox();
  expect(drawerBounds?.x).toBe(0);
  expect(drawerBounds?.width).toBe(390);
  await expectNoHorizontalOverflow(page);
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);

  await page.getByRole("button", { name: "全新重试" }).click();
  dialog = page.getByRole("dialog", { name: "清空本次运行目录并重试？" });
  await expect(dialog).toBeVisible();
  await expect(
    dialog.getByRole("button", { name: "清空运行目录并重试" }),
  ).toBeDisabled();
  await expectNoHorizontalOverflow(page);
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  expect(pageErrors).toEqual([]);
});
