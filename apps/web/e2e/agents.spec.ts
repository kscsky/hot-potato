import { expect, test } from "@playwright/test";
import { loginDemo, uniqueTitle } from "./helpers";

test("agent roster creates, disables, and deletes an agent", async ({
  page,
}) => {
  await loginDemo(page);
  await page.goto("/w/spud-lab/agents");

  const name = uniqueTitle("E2E 智能体");
  await page.getByRole("button", { name: "新建智能体" }).click();
  await page.getByLabel("名称").fill(name);
  await page.getByRole("radio", { name: "叶绿" }).check({ force: true });
  await page.getByRole("button", { name: "确认添加" }).click();

  const card = page.locator("li").filter({ hasText: name });
  await expect(card).toBeVisible();

  await card.getByRole("button", { name: "停用" }).click();
  await expect(card.getByText("已停用")).toBeVisible();
  await expect(card.getByRole("button", { name: "启用" })).toBeVisible();

  await card.getByRole("button", { name: "删除" }).click();
  const dialog = page.getByRole("dialog", { name: `删除智能体 ${name}？` });
  const confirm = dialog.getByRole("button", { name: "删除智能体" });
  await expect(confirm).toBeDisabled();
  await dialog.getByRole("checkbox").check();
  await expect(confirm).toBeEnabled();
  await confirm.click();
  await expect(page.getByText(name)).toHaveCount(0);
});
