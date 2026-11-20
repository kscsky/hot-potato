// 视频素材采集 v2：注册一个全新账号，从零走完整条接力流程。
// 注册 → 新工作区 → 接入运行时（daemon 真实执行）+ 智能体 → 建任务（开工前澄清）
// → 预检问答 → 确认开工 → 执行 → 三步验收 → 人工棒 → 完成。
// 每个关键画面存 2880×1620 PNG 到 hot-potato-video/public/frames-v2/。
// 用法：cd apps/web && node scripts/capture-video-frames.mjs
import { chromium } from "@playwright/test";
import { closeSync, mkdirSync, openSync } from "node:fs";
import { spawn } from "node:child_process";
import path from "node:path";

const BASE = "https://localhost:18443";
const API_ORIGIN = "https://localhost:18443";
const EMAIL = "linyi@hotpotato.dev";
const PASSWORD = "hp-demo-2026";
const DISPLAY = "林一";
const AGENT_NAME = "小序";
const RUNTIME_NAME = "视频演示机";
const FRAMES = "D:/IdeaProjects/hot-potato-video/public/frames-v2";
const DAEMON = "D:/IdeaProjects/hot-potato/services/daemon/hotpotato-daemon.exe";
const WORK_ROOT = "D:/hotpotato-data/runs-video2";
const BIND_ADDR = "127.0.0.1:18769";
const ISSUE_TITLE = "写一页《智能体接力》产品速览";
const ISSUE_DESC =
  "调研 MCP、A2A 和 Hot Potato 各自的定位差异，整理成一页速览。把结论写进 brief.md，并在交接单里登记这个交付物。";

mkdirSync(FRAMES, { recursive: true });
mkdirSync(WORK_ROOT, { recursive: true });

const browser = await chromium.launch();
const context = await browser.newContext({
  baseURL: BASE,
  ignoreHTTPSErrors: true,
  viewport: { width: 1440, height: 810 },
  deviceScaleFactor: 2,
});
const page = await context.newPage();
page.setDefaultTimeout(30_000);

let step = 0;
async function shot(name) {
  step += 1;
  const file = path.join(FRAMES, `${name}.png`);
  await page.screenshot({ path: file });
  console.log(`[frame ${step}] ${file}`);
}
const log = (msg) => console.log(`[step] ${msg}`);
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function csrfHeaders() {
  return { "X-CSRF-Token": csrf };
}

let csrf = "";
async function api(pathname, { method = "GET", body } = {}) {
  const response = await context.request.fetch(API_ORIGIN + pathname, {
    method,
    data: body,
    headers: { Accept: "application/json", ...csrfHeaders() },
    failOnStatusCode: false,
  });
  const payload = await response.json().catch(() => null);
  if (!response.ok()) {
    throw new Error(`${method} ${pathname} → ${response.status()} ${JSON.stringify(payload)}`);
  }
  return payload?.data;
}

let daemon = null;
async function stopDaemon() {
  if (daemon && daemon.exitCode === null) {
    daemon.kill();
    await sleep(500);
  }
}
process.on("SIGINT", async () => {
  await stopDaemon();
  process.exit(130);
});

try {
  // 1. 注册新账号（自动验证邮箱），落到账号自带的新工作区。
  log("注册新账号");
  await page.goto("/register");
  await page.waitForLoadState("networkidle");
  await page.getByLabel("显示名称").fill(DISPLAY);
  await page.getByLabel("邮箱").fill(EMAIL);
  await page.getByLabel("密码").fill(PASSWORD);
  await shot("register");

  await page.getByRole("button", { name: "创建账号" }).click();
  const created = await page
    .getByText("账号已创建。")
    .waitFor({ state: "visible", timeout: 20_000 })
    .then(() => true)
    .catch(() => false);

  let workspace = "";
  if (created) {
    const wsLink = page.getByRole("link", { name: "进入工作区" });
    await wsLink.waitFor({ state: "visible", timeout: 10_000 });
    await page.waitForTimeout(500);
    await shot("registered");
    const href = await wsLink.getAttribute("href");
    workspace = (href ?? "").split("/w/")[1]?.split("/")[0] ?? "";
    log(`账号已创建，工作区 ${workspace}`);
    await wsLink.click();
  } else {
    log("邮箱已注册过，改用登录");
    await page.goto("/login");
    await page.getByLabel("邮箱").fill(EMAIL);
    await page.getByLabel("密码").fill(PASSWORD);
    await page.getByRole("button", { name: "登录" }).click();
    await page.waitForURL(`**/w/**`, { timeout: 20_000 });
    workspace = page.url().split("/w/")[1]?.split("/")[0] ?? "";
  }
  await page.waitForURL(`**/w/${workspace}**`, { timeout: 20_000 });
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(600);
  await shot("workspace");

  // 2. 走 API 建运行时拿到一次性 token，本机起 daemon 真实执行。
  const cookies = await context.cookies(BASE);
  csrf = cookies.find((cookie) => cookie.name === "hp_csrf")?.value ?? "";
  if (!csrf) throw new Error("缺少 hp_csrf cookie");

  log("创建运行时并启动本机 daemon");
  const runtime = await api(`/api/workspaces/${workspace}/runtimes`, {
    method: "POST",
    body: { name: RUNTIME_NAME },
  });
  const daemonLogFd = openSync(path.join(WORK_ROOT, "daemon.log"), "w");
  daemon = spawn(
    DAEMON,
    [
      "--server", "http://127.0.0.1:18085",
      "--token", runtime.token,
      "--adapter", "claude",
      "--cli-args", '["-p","--permission-mode","acceptEdits"]',
      "--sandbox", "none",
      "--work-root", WORK_ROOT,
      "--bind-addr", BIND_ADDR,
    ],
    { stdio: ["ignore", daemonLogFd, daemonLogFd], windowsHide: true },
  );
  closeSync(daemonLogFd);
  daemon.on("exit", (code) => log(`daemon 退出，code=${code}`));

  let runtimeOnline = false;
  for (let i = 0; i < 120; i += 1) {
    const list = await api(`/api/workspaces/${workspace}/runtimes`);
    const found = (list?.runtimes ?? []).find((item) => item.id === runtime.runtime.id);
    if (found?.status === "online") {
      runtimeOnline = true;
      break;
    }
    await sleep(500);
  }
  if (!runtimeOnline) throw new Error("daemon 60 秒内未上线");
  log("daemon 已上线");

  log("创建智能体");
  await api(`/api/workspaces/${workspace}/agents`, {
    method: "POST",
    body: {
      name: AGENT_NAME,
      adapter_id: "claude",
      runtime_id: runtime.runtime.id,
      instructions:
        "你是接力工作台的执行智能体。交付时把产出写成文件，并在交接单中登记交付物路径；摘要里说清楚做了什么、哪些结论可验证。",
    },
  });

  await page.goto(`/w/${workspace}/agents`);
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(800);
  await shot("agents");

  // 3. 创建任务：标题、说明、路线（智能体 → 我）、开工前澄清。
  log("创建任务");
  await page.goto(`/w/${workspace}/issues/new`);
  await page.waitForLoadState("networkidle");
  await page.getByLabel("任务标题").fill(ISSUE_TITLE);
  await page.locator("#issue-description").fill(ISSUE_DESC);

  await page
    .getByText("正在加载成员与智能体…")
    .waitFor({ state: "detached" })
    .catch(() => {});
  const removeButtons = page.getByRole("button", { name: "移除" });
  while ((await removeButtons.count()) > 2) {
    const before = await removeButtons.count();
    await removeButtons.last().click();
    await page.waitForTimeout(300);
    if ((await removeButtons.count()) >= before) break;
  }
  const holderSelects = page.getByLabel("承接人");
  async function selectByText(selectLocator, keyword) {
    const labels = [];
    for (const option of await selectLocator.locator("option").all()) {
      const label = ((await option.textContent()) ?? "").trim();
      labels.push(label);
      if (label.includes(keyword)) {
        await selectLocator.selectOption({ label });
        return label;
      }
    }
    throw new Error(`选项里没有「${keyword}」，实际选项：${JSON.stringify(labels)}`);
  }
  await selectByText(holderSelects.nth(0), AGENT_NAME);
  await selectByText(holderSelects.nth(1), DISPLAY);

  await page.getByText("开工前澄清", { exact: false }).first().click();
  await page.waitForTimeout(400);
  await page.evaluate(() => window.scrollTo({ top: 0 }));
  await page.waitForTimeout(200);
  await shot("issue-new");

  await page.getByRole("button", { name: "创建任务" }).click();
  await page.waitForURL(/\/issues\/[0-9a-f-]+$/, { timeout: 20_000 });
  const issueUrl = page.url();
  log(`任务已创建：${issueUrl}`);
  await page.waitForLoadState("networkidle");
  await shot("issue-created");

  // 4. 需求预检：等待模型提问或直接给出确认单。
  log("等待预检提问（Claude 运行中，最长 6 分钟）");
  const confirmButton = page.getByRole("button", { name: /确认理解无误|确认开工|开始执行/ });
  const submitButton = page.getByRole("button", { name: "提交回答" });
  await submitButton.or(confirmButton).first().waitFor({ state: "visible", timeout: 360_000 });
  await page.waitForTimeout(800);
  await shot("clarify-questions");

  // 5. 回答预检问题：有「由你决定」就点它，文本题填通用回答，其余点第一个选项。
  log("回答预检问题");
  const modelReady = await confirmButton
    .waitFor({ state: "visible", timeout: 6_000 })
    .then(() => true)
    .catch(() => false);
  if (!modelReady) {
    const qLabels = page.locator("span.font-mono", { hasText: /^Q\d+$/ });
    const qCount = await qLabels.count();
    log(`共 ${qCount} 个问题`);
    for (let i = 0; i < qCount; i++) {
      const card = qLabels.nth(i).locator("xpath=ancestor::div[contains(@class,'rounded')][1]");
      const decide = card.getByRole("button", { name: "由你决定" });
      const textInput = card.getByPlaceholder("输入你的回答");
      if (await decide.count()) {
        await decide.click();
      } else if (await textInput.count()) {
        await textInput.fill("按你认为最合理的方向推进，结论要可验证。");
      } else {
        await card.locator("button").first().click();
      }
      await page.waitForTimeout(200);
    }
    await page.waitForTimeout(400);
    await shot("clarify-answered");
    await page.getByRole("button", { name: "提交回答" }).click();
  }

  // 6. 理解确认单：模型复述理解，确认后开工。
  log("等待理解确认单");
  await confirmButton.waitFor({ state: "visible", timeout: 360_000 });
  await page.waitForTimeout(800);
  await shot("clarify-confirm");
  await confirmButton.click();

  // 7. 执行中：日志流画面。
  log("执行中，等待日志流出");
  await page.waitForTimeout(20_000);
  await page.locator('[aria-label="运行日志"]').scrollIntoViewIfNeeded().catch(() => {});
  await page.waitForTimeout(300);
  await shot("running");
  await page.waitForTimeout(25_000);
  await shot("running-2");

  // 8. 交付待审核：契约、交付物机器核验。
  log("等待交付（最长 12 分钟）");
  const decisions = page.getByRole("button", { name: "验收决定" });
  await decisions.waitFor({ state: "visible", timeout: 720_000 });
  await page.waitForLoadState("networkidle").catch(() => {});
  await page.waitForTimeout(1000);
  await shot("review");

  // 9. 验收向导：交付物 → 检查 → 验收决定（步骤是标签页）。
  log("验收向导");
  await decisions.click();
  await page.waitForTimeout(800);
  await shot("wizard-artifacts");
  const wizardSteps = page.locator('[aria-label="验收步骤"]');
  await wizardSteps.getByRole("button", { name: "检查" }).click();
  await page.waitForTimeout(600);
  await shot("wizard-checks");
  await wizardSteps.getByRole("button", { name: "验收决定" }).click();
  await page.waitForTimeout(600);
  await shot("wizard-decision");
  await page.getByRole("button", { name: "批准交接", exact: true }).click();
  await page.getByRole("button", { name: "确认批准", exact: true }).click();

  // 10. 轮到我：写摘要交棒。
  log("人工棒");
  await page.getByText("轮到你了。").waitFor({ state: "visible", timeout: 60_000 });
  await page.locator("#pass-summary").fill("速览已验收：结构完整，差异化结论明确，可以对外使用。");
  const nextBriefField = page.locator("#pass-next-brief");
  if (await nextBriefField.count()) {
    await nextBriefField.fill("没有下一棒，直接收尾。");
  }
  await page.waitForTimeout(400);
  await shot("human-turn");
  await page.getByRole("button", { name: "交棒" }).click();

  // 11. 完成。
  await page.getByText("这条路线全部完成。").waitFor({ state: "visible", timeout: 60_000 });
  await page.waitForTimeout(800);
  await shot("done");

  // 12. 运行日志页签：完整执行日志（成片里的“执行可见”画面）。
  await page.getByRole("tab", { name: "运行日志" }).first().click().catch(async () => {
    await page.getByText("运行日志", { exact: true }).first().click();
  });
  await page.waitForTimeout(600);
  await page.locator('[aria-label="运行日志"]').scrollIntoViewIfNeeded().catch(() => {});
  await page.waitForTimeout(400);
  await shot("running-log");

  log(`全部完成，共 ${step} 帧`);
} finally {
  await stopDaemon();
  await browser.close();
}
