import { expect, test, type Page } from "@playwright/test";
import { loginDemo } from "./helpers";

async function expectNoHorizontalScroll(page: Page) {
  const overflows = await page.evaluate(
    () =>
      document.documentElement.scrollWidth >
      document.documentElement.clientWidth + 1,
  );
  expect(overflows).toBe(false);
}

test("landing page explains the loop and the demo advances", async ({
  page,
}) => {
  await page.goto("/");

  await expect(
    page.getByRole("heading", { level: 1, name: /把活传下去/ }),
  ).toBeVisible();

  const approve = page.getByRole("button", { name: "审核土豆泥的交接" });
  await approve.click();
  await expect(page.getByText("待处理")).toBeVisible();

  await page.getByRole("button", { name: "看一个停住的回合" }).click();
  await expect(page.getByText(/没有绑定智能体/).first()).toBeVisible();

  await page.screenshot({
    path: "../../docs/screenshots/landing.png",
    fullPage: true,
  });
});

test("login page uses the Hot Potato language", async ({ page }) => {
  await page.goto("/login");
  await expect(
    page.getByRole("heading", { level: 1, name: "接住这颗土豆。" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "接住这颗土豆" }),
  ).toBeVisible();
});

test("landing and workspace pages fit a 390px viewport", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await expectNoHorizontalScroll(page);

  await loginDemo(page);
  await page.goto("/w/spud-lab/issues");
  await expectNoHorizontalScroll(page);
  await page.screenshot({
    path: "../../docs/screenshots/mobile-issues.png",
    fullPage: true,
  });
});

test("capture the seeded completed route", async ({ page }) => {
  await loginDemo(page);
  await page.goto("/w/spud-lab/issues");
  await page.getByRole("link", { name: /发布 Q3 报告/i }).click();
  await expect(page.getByText("这颗土豆落地了。")).toBeVisible();
  await page.screenshot({
    path: "../../docs/screenshots/issue-done.png",
    fullPage: true,
  });
});
