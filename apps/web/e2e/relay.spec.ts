import { expect, test } from "@playwright/test";
import { createIssue, keepSingleTurn, loginDemo, uniqueTitle } from "./helpers";

test("agent to human to agent relay completes and survives a refresh", async ({
  page,
}) => {
  await loginDemo(page);
  await expect(page.getByRole("heading", { name: "轮到你" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "进行中" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "停住了" })).toBeVisible();

  const title = uniqueTitle("E2E 接力");
  await createIssue(page, title);

  // 第一棒：智能体执行后进入待审核。
  await expect(page.getByRole("button", { name: "批准交接" })).toBeVisible({
    timeout: 20_000,
  });
  await page.getByRole("button", { name: "批准交接" }).click();
  await page.getByRole("button", { name: "确认批准" }).click();

  // 第二棒：轮到成员。
  await expect(page.getByText("轮到你了。")).toBeVisible();
  await page.locator("#pass-summary").fill("E2E 摘要：数据已经复核。");
  await page.locator("#pass-next-brief").fill("E2E 下一棒：发布最终稿。");
  await page.getByRole("button", { name: "交棒" }).click();

  // 第三棒：最后一个智能体交付后等待审核。
  await expect(page.getByRole("button", { name: "批准交接" })).toBeVisible({
    timeout: 20_000,
  });
  await page.getByRole("button", { name: "批准交接" }).click();
  await page.getByRole("button", { name: "确认批准" }).click();

  await expect(page.getByText("这颗土豆落地了。")).toBeVisible();
  await page.reload();
  await expect(page.getByText("这颗土豆落地了。")).toBeVisible();
});

test("a route with no bound agent waits instead of advancing", async ({
  page,
}) => {
  await loginDemo(page);
  await page.goto("/w/spud-lab/issues/new");
  await page.getByLabel("任务标题").fill(uniqueTitle("E2E 等待"));

  await keepSingleTurn(page);
  await page.getByLabel("承接人").selectOption({ label: "不绑定智能体" });
  await page.getByRole("button", { name: "创建任务" }).click();

  await page.waitForURL(/\/w\/spud-lab\/issues\/[0-9a-f-]+$/);
  await expect(page.getByText("未绑定智能体").first()).toBeVisible();
  await expect(page.getByText("等待中").first()).toBeVisible();
  await expect(page.getByRole("button", { name: "指派承接人" })).toBeVisible();
  await expect(page.getByRole("button", { name: "批准交接" })).toHaveCount(0);
});

test("two stale tabs produce a conflict instead of a second pass", async ({
  page,
  context,
}) => {
  await loginDemo(page);
  const title = uniqueTitle("E2E 冲突");
  await page.goto("/w/spud-lab/issues/new");
  await page.getByLabel("任务标题").fill(title);
  await keepSingleTurn(page);
  await page.getByLabel("承接人").selectOption({ index: 0 });
  await page.getByRole("button", { name: "创建任务" }).click();
  await page.waitForURL(/\/w\/spud-lab\/issues\/[0-9a-f-]+$/);
  const issueUrl = page.url();

  const stale = await context.newPage();
  await stale.route("**/events", (route) => route.abort());
  await stale.goto(issueUrl);
  await expect(stale.getByText("轮到你了。")).toBeVisible();

  await expect(page.getByText("轮到你了。")).toBeVisible();
  await page.locator("#pass-summary").fill("第一个标签页先交棒。");
  await page.getByRole("button", { name: "交棒" }).click();
  await expect(page.getByText("这颗土豆落地了。")).toBeVisible();

  await stale.locator("#pass-summary").fill("第二个标签页已经过期。");
  await stale.getByRole("button", { name: "交棒" }).click();
  await expect(stale.getByText("有人先处理了这一棒。")).toBeVisible();
  await expect(stale.locator("#pass-summary")).toHaveValue(
    "第二个标签页已经过期。",
  );
});
