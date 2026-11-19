import { expect, test } from "@playwright/test";
import {
  createIssue,
  loginDemo,
  openAcceptanceDecisions,
  uniqueTitle,
} from "./helpers";

test("repository binding and issue attachments", async ({ page }) => {
  await loginDemo(page);

  const repositoryName = uniqueTitle("E2E 仓库");
  await page.goto("/w/spud-lab/repositories");
  await page.getByRole("button", { name: "登记 Git 仓库" }).first().click();
  await page.getByLabel("名称").fill(repositoryName);
  await page.getByLabel("Provider").selectOption("local");
  await page.getByLabel("执行模式").selectOption("worktree");
  await page.getByRole("button", { name: "保存", exact: true }).click();

  const card = page.locator("article").filter({ hasText: repositoryName });
  await expect(card).toBeVisible();
  await expect(card.getByText(/local · main · worktree/)).toBeVisible();

  const issueTitle = uniqueTitle("E2E 仓库任务");
  await createIssue(page, issueTitle);

  await page
    .getByLabel("选择仓库")
    .selectOption({ label: `${repositoryName} · worktree` });
  await page.getByRole("button", { name: "绑定仓库" }).click();
  await expect(page.getByText(/hotpotato\/[0-9a-f]+/).first()).toBeVisible();
  await expect(
    page.getByRole("button", { name: "复制分支命令" }),
  ).toBeVisible();
  await expect(page.getByText(/baseline 尚未记录/)).toBeVisible();

  const fileName = `notes-${Date.now()}.txt`;
  await page.getByLabel("上传附件").setInputFiles({
    name: fileName,
    mimeType: "text/plain",
    buffer: Buffer.from("attachment body\n"),
  });
  await page.getByRole("button", { name: "上传", exact: true }).click();

  const attachmentRow = page
    .locator("li")
    .filter({ hasText: fileName })
    .first();
  await expect(attachmentRow).toBeVisible();
  await expect(
    attachmentRow.getByRole("link", { name: "下载" }),
  ).toHaveAttribute("href", /\/attachments\/[0-9a-f-]+\/download$/);

  await expect(page.getByText("0 个运行产物 · 1 个附件")).toBeVisible();

  await openAcceptanceDecisions(page);
  await page.getByRole("button", { name: "接受代码", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "代码已接受", exact: true }),
  ).toBeDisabled();
  await expect(page.getByText("交接待审核", { exact: true })).toBeVisible();
  await expect(page.getByText("轮到你了。")).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "批准交接", exact: true }),
  ).toBeEnabled();

  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await expect(
      page.getByRole("heading", {
        name: "1 · 接受交接",
      }),
    ).toBeVisible();
    expect(
      await page.evaluate(
        () =>
          document.documentElement.scrollWidth <=
          document.documentElement.clientWidth,
      ),
    ).toBe(true);
  }

  await page.getByRole("button", { name: "批准交接", exact: true }).click();
  await page.getByRole("button", { name: "确认批准", exact: true }).click();
  await expect(page.getByText("轮到你了。")).toBeVisible();
});
