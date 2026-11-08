import { expect, test } from "@playwright/test";
import { loginDemo, uniqueTitle } from "./helpers";

test("trigger intent and channel provider surfaces are wired", async ({
  page,
}) => {
  await loginDemo(page);
  page.on("dialog", (dialog) => void dialog.accept());

  await page.goto("/w/spud-lab/triggers");
  await page.getByRole("button", { name: "新建端点" }).click();
  const name = uniqueTitle("E2E 触发");
  await page.getByLabel("名称").fill(name);
  await page.getByLabel("绑定任务").selectOption({ index: 1 });
  await page.getByLabel("绑定智能体").selectOption({ index: 1 });
  await page.getByLabel("触发之后").selectOption("answer");
  await page.getByRole("button", { name: "创建并生成 token" }).click();
  await expect(page.getByText("端点已创建")).toBeVisible();
  await expect(page.getByText(/hp_tr_/).first()).toBeVisible();
  await page.getByRole("button", { name: "完成" }).click();

  const endpoint = page.locator("li").filter({ hasText: name });
  await expect(endpoint).toBeVisible();
  await expect(endpoint.getByText("只回答")).toBeVisible();
  await endpoint.getByRole("button", { name: "撤销" }).click();
  await expect(endpoint.getByText("已撤销")).toBeVisible();

  await page.goto("/w/spud-lab/channels");
  await page.getByRole("button", { name: "连接新渠道" }).click();
  await page.getByLabel("渠道类型").selectOption("telegram");
  await expect(page.getByLabel("指定 Chat ID（可选）")).toBeVisible();
  await expect(page.getByLabel("Bot Token")).toBeVisible();
  await page.getByLabel("渠道类型").selectOption("lark");
  await expect(page.getByLabel("Tenant key")).toBeVisible();
  await expect(page.getByLabel("Verification Token")).toBeVisible();
  await page.getByRole("button", { name: "取消" }).click();
});
