import { expect, type Page } from "@playwright/test";

export const demoEmail = "demo@hotpotato.local";
export const demoPassword = process.env.PW_DEMO_PASSWORD ?? "hot-potato-demo";

export async function loginDemo(page: Page) {
  await page.goto("/login");
  await page.getByLabel("邮箱").fill(demoEmail);
  await page.getByLabel("密码").fill(demoPassword);
  await page.getByRole("button", { name: "接住这颗土豆" }).click();
  await page.waitForURL(/\/w\/spud-lab/);
}

export async function createIssue(page: Page, title: string): Promise<string> {
  await page.goto("/w/spud-lab/issues/new");
  await page.getByLabel("任务标题").fill(title);
  await page.getByRole("button", { name: "创建任务" }).click();
  await page.waitForURL(/\/w\/spud-lab\/issues\/[0-9a-f-]+$/);
  await expect(
    page.getByRole("heading", { level: 1, name: title }),
  ).toBeVisible();
  const match = page.url().match(/\/issues\/([0-9a-f-]+)$/);
  if (!match) throw new Error(`unexpected issue URL: ${page.url()}`);
  return match[1];
}

export function uniqueTitle(prefix: string): string {
  return `${prefix} ${Date.now()}`;
}

export async function keepSingleTurn(page: Page) {
  await expect(page.getByText("正在加载成员与智能体…")).toHaveCount(0);
  const remove = page.getByRole("button", { name: "移除" });
  while ((await remove.count()) > 1) {
    const before = await remove.count();
    await remove.last().click();
    await expect(remove).toHaveCount(before - 1);
  }
}

export async function openAcceptanceDecisions(page: Page) {
  const decisions = page.getByRole("button", { name: "验收决定" });
  await expect(decisions).toBeVisible({ timeout: 25_000 });
  await decisions.click();
}

export async function approveCurrentHandoff(page: Page) {
  await openAcceptanceDecisions(page);
  await page.getByRole("button", { name: "批准交接", exact: true }).click();
  await page.getByRole("button", { name: "确认批准", exact: true }).click();
}
