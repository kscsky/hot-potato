import { expect, test } from "@playwright/test";

test("register, verify, invite and accept a workspace invitation", async ({
  page,
}) => {
  const suffix = `${Date.now()}`;
  const ownerEmail = `owner-${suffix}@example.com`;
  const inviteeEmail = `invitee-${suffix}@example.com`;
  const password = "correct-horse-1";
  const workspaceName = `账号验收 ${suffix}`;
  const slug = `acct-${suffix}`;

  await page.goto("/register");
  await page.getByLabel("显示名称").fill("验收主人");
  await page.getByLabel("邮箱").fill(ownerEmail);
  await page.getByLabel("密码").fill(password);
  await page.getByRole("button", { name: "创建账号" }).click();
  await expect(page.getByText("验证邮件已发出。")).toBeVisible();

  await page.getByRole("link", { name: "开发环境：立即打开验证链接" }).click();
  await page.waitForURL(/\/verify-email\?token=/);
  await expect(page.getByText("邮箱已验证。")).toBeVisible();
  await page.getByRole("link", { name: "创建工作区" }).click();
  await page.waitForURL(/\/w\/new$/);

  await page.getByLabel("工作区名称").fill(workspaceName);
  await page.getByLabel("URL 标识").fill(slug);
  await page.getByRole("button", { name: "创建工作区" }).click();
  await page.waitForURL(new RegExp(`/w/${slug}$`));

  await page.goto(`/w/${slug}/members`);
  await page.getByLabel("邮箱").fill(inviteeEmail);
  await page.getByRole("button", { name: "发送邀请" }).click();
  const inviteLink = page.getByRole("link", { name: "打开邀请链接" });
  await expect(inviteLink).toBeVisible();
  const acceptURL = await inviteLink.getAttribute("href");
  expect(acceptURL).toContain("/invitations/accept?token=");

  await page.getByRole("button", { name: "退出登录" }).click();
  await page.waitForURL(/\/login/);

  await page.goto("/register");
  await page.getByLabel("显示名称").fill("验收成员");
  await page.getByLabel("邮箱").fill(inviteeEmail);
  await page.getByLabel("密码").fill(password);
  await page.getByRole("button", { name: "创建账号" }).click();
  await expect(page.getByText("验证邮件已发出。")).toBeVisible();
  await page.getByRole("link", { name: "开发环境：立即打开验证链接" }).click();
  await page.waitForURL(/\/verify-email\?token=/);
  await expect(page.getByText("邮箱已验证。")).toBeVisible();

  await page.goto(acceptURL!);
  await page.getByRole("button", { name: "接受邀请" }).click();
  await expect(page.getByText(/已加入/)).toBeVisible();
  await page.getByRole("link", { name: "进入工作区" }).click();
  await page.waitForURL(new RegExp(`/w/${slug}$`));

  await page.goto(`/w/${slug}/members`);
  const main = page.locator("#workspace-main");
  await expect(main.getByText(ownerEmail)).toBeVisible();
  await expect(main.getByText(inviteeEmail)).toBeVisible();
});
