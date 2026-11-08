import { expect, test } from "@playwright/test";
import { loginDemo, uniqueTitle } from "./helpers";

test("squad and playbook dispatch stop, reassign, and finish", async ({
  page,
}) => {
  await loginDemo(page);

  const squadName = uniqueTitle("E2E 小队");
  await page.goto("/w/spud-lab/squads");
  await page.getByRole("link", { name: "新建小队" }).first().click();
  await page.getByLabel("小队名称").fill(squadName);
  await page.getByRole("button", { name: "创建小队" }).click();
  await page.waitForURL(/\/w\/spud-lab\/squads$/);

  const squadCard = page.locator("li").filter({ hasText: squadName });
  await expect(squadCard).toBeVisible();
  await squadCard.getByRole("link", { name: "编辑成员" }).click();
  await page.getByRole("checkbox", { name: "演示用户" }).check();
  await page.getByRole("button", { name: "保存成员" }).click();
  await page.waitForURL(/\/w\/spud-lab\/squads$/);
  await expect(squadCard.getByText("未借出智能体")).toBeVisible();

  const playbookName = uniqueTitle("E2E 模板");
  await page.goto("/w/spud-lab/playbooks");
  await page.getByRole("link", { name: "新建模板" }).first().click();
  await page.getByLabel("模板名称").fill(playbookName);
  await page.getByLabel("默认小队").selectOption({ label: squadName });
  await page.getByLabel("第 1 步标题").fill("起草");
  await page.getByLabel("第 1 步负责人").selectOption({
    label: "演示用户 · 未借出",
  });
  await page.getByRole("button", { name: "保存模板" }).click();
  await page.waitForURL(/\/w\/spud-lab\/playbooks$/);

  const playbookCard = page.locator("li").filter({ hasText: playbookName });
  await expect(playbookCard).toBeVisible();
  await expect(playbookCard.getByText("v1")).toBeVisible();
  await playbookCard.getByRole("button", { name: "派发" }).click();

  const issueTitle = uniqueTitle("E2E 派发");
  await page.getByLabel("任务标题").fill(issueTitle);
  await page.getByRole("button", { name: "派发任务" }).click();

  await page.waitForURL(/\/w\/spud-lab\/issues\/[0-9a-f-]+$/);
  await expect(
    page.getByRole("heading", { level: 1, name: issueTitle }),
  ).toBeVisible();
  await expect(page.getByText(/来自路线模板/)).toBeVisible();
  await expect(page.getByText("未绑定智能体").first()).toBeVisible();

  await page.locator("#assign-holder").selectOption({
    label: "薯条 · 智能体",
  });
  await page.getByRole("button", { name: "指派", exact: true }).click();
  await expect(page.getByRole("button", { name: "批准交接" })).toBeVisible({
    timeout: 20_000,
  });
  await page.getByRole("button", { name: "批准交接" }).click();
  await page.getByRole("button", { name: "确认批准" }).click();
  await expect(page.getByText("这颗土豆落地了。")).toBeVisible();
});
