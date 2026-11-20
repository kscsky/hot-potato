// 视频素材采集：用新注册的演示账号在 dogfood 环境完整走一遍
// 登录 → 建任务（开工前澄清）→ 澄清问答 → 确认开工 → 执行 → 验收向导 → 人工棒 → 完成。
// 每个关键画面存 2880×1620 PNG 到 hot-potato-video/public/frames/。
// 用法：cd apps/web && node scripts/capture-video-frames.mjs
import { chromium } from "@playwright/test";
import { mkdirSync } from "node:fs";
import path from "node:path";

const BASE = "https://localhost:18443";
const EMAIL = "video-demo@hotpotato.dev";
const PASSWORD = "video-demo-2026";
const WS = "video-demo";
const FRAMES = "D:/IdeaProjects/hot-potato-video/public/frames";
const ISSUE_TITLE = "写一页《智能体接力平台》竞品速览";
const ISSUE_DESC =
  "调研一下市面上的智能体协作产品，整理成一页速览，帮我们想清楚差异化在哪。";

mkdirSync(FRAMES, { recursive: true });

const browser = await chromium.launch();
const page = await browser.newPage({
  baseURL: BASE,
  ignoreHTTPSErrors: true,
  viewport: { width: 1440, height: 810 },
  deviceScaleFactor: 2,
});
page.setDefaultTimeout(30_000);

let step = 0;
async function shot(name) {
  step += 1;
  const file = path.join(FRAMES, `${String(step).padStart(2, "0")}-${name}.png`);
  await page.screenshot({ path: file });
  console.log(`[frame] ${file}`);
}
const log = (msg) => console.log(`[step] ${msg}`);

// 1. 落地页
await page.goto("/");
await page.waitForLoadState("networkidle");
await shot("landing");

// 2. 登录
log("登录");
await page.goto("/login");
await page.getByLabel("邮箱").fill(EMAIL);
await page.getByLabel("密码").fill(PASSWORD);
await page.getByRole("button", { name: "登录" }).click();
await page.waitForURL(`**/w/${WS}**`, { timeout: 20_000 });
await page.waitForLoadState("networkidle");
await shot("workspace");

// 3. 创建任务：标题、说明、路线（智能体 → 我）、开工前澄清
log("创建任务");
await page.goto(`/w/${WS}/issues/new`);
await page.waitForLoadState("networkidle");
await page.getByLabel("任务标题").fill(ISSUE_TITLE);
await page.locator("#issue-description").fill(ISSUE_DESC);

// 路线收窄为两棒：第 1 棒小序（智能体），第 2 棒我自己。
await page.getByText("正在加载成员与智能体…").waitFor({ state: "detached" }).catch(() => {});
const removeButtons = page.getByRole("button", { name: "移除" });
while ((await removeButtons.count()) > 2) {
  const before = await removeButtons.count();
  await removeButtons.last().click();
  await page.waitForFunction((n) => document.querySelectorAll("button").length >= 0, before);
  await page.waitForTimeout(300);
  if ((await removeButtons.count()) >= before) break;
}
const holderSelects = page.getByLabel("承接人");
async function selectByText(selectLocator, keyword) {
  const options = await selectLocator.locator("option").all();
  const labels = [];
  for (const option of options) {
    const label = ((await option.textContent()) ?? "").trim();
    labels.push(label);
    if (label.includes(keyword)) {
      await selectLocator.selectOption({ label });
      return label;
    }
  }
  throw new Error(`选项里没有「${keyword}」，实际选项：${JSON.stringify(labels)}`);
}
await selectByText(holderSelects.nth(0), "小序");
await selectByText(holderSelects.nth(1), "演示用户");

// 选择「开工前澄清」。
await page.getByText("开工前澄清", { exact: false }).first().click();
await page.waitForTimeout(400);
await shot("issue-new");

await page.getByRole("button", { name: "创建任务" }).click();
await page.waitForURL(/\/issues\/[0-9a-f-]+$/, { timeout: 20_000 });
const issueUrl = page.url();
log(`任务已创建：${issueUrl}`);
await page.waitForLoadState("networkidle");
await shot("issue-created");

// 4. 需求预检：等待模型提问或给出确认单（真实 Claude，可能需要几分钟）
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
  console.log(`[step] 共 ${qCount} 个问题`);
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

// 7. 执行中：日志流画面
log("执行中，等待日志流出");
await page.waitForTimeout(20_000);
await shot("running");
await page.waitForTimeout(25_000);
await shot("running-2");

// 8. 交付待审核：契约、交付物机器核验
log("等待交付（最长 12 分钟）");
const decisions = page.getByRole("button", { name: "验收决定" });
await decisions.waitFor({ state: "visible", timeout: 720_000 });
await page.waitForLoadState("networkidle").catch(() => {});
await page.waitForTimeout(1000);
await shot("review");

// 9. 验收向导：交付物 → 检查 → 验收决定（步骤是标签页）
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

// 10. 轮到我：写摘要交棒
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

// 11. 完成
await page.getByText("这条路线全部完成。").waitFor({ state: "visible", timeout: 60_000 });
await page.waitForTimeout(800);
await shot("done");

log(`全部完成，共 ${step} 帧`);
await browser.close();
