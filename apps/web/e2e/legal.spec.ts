import { expect, test } from "@playwright/test";

test("legal, status and support pages are reachable", async ({ page }) => {
  await page.goto("/privacy");
  await expect(
    page.getByRole("heading", { level: 1, name: "隐私政策" }),
  ).toBeVisible();
  await expect(page.getByText("保留期限")).toBeVisible();

  await page.goto("/terms");
  await expect(
    page.getByRole("heading", { level: 1, name: "服务条款" }),
  ).toBeVisible();

  await page.goto("/data-deletion");
  await expect(
    page.getByRole("heading", { level: 1, name: "数据删除说明" }),
  ).toBeVisible();

  await page.goto("/support");
  await expect(
    page.getByRole("heading", { level: 1, name: "支持与反馈" }),
  ).toBeVisible();
  await expect(page.getByText("请不要发送")).toBeVisible();

  await page.goto("/status");
  await expect(
    page.getByRole("heading", { level: 1, name: "系统状态" }),
  ).toBeVisible();
  await expect(
    page.getByText(`Release ${process.env.HP_RELEASE ?? "dev"}`),
  ).toBeVisible();

  await page.goto("/");
  await expect(
    page.getByRole("link", { name: "隐私", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "支持", exact: true }),
  ).toBeVisible();
});
