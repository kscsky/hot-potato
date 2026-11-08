import { createServer, type Server } from "node:http";
import { expect, test } from "@playwright/test";
import { loginDemo, uniqueTitle } from "./helpers";

type WebhookCall = {
  body: string;
  signature: string;
  event: string;
};

function startWebhook(): Promise<{
  server: Server;
  url: string;
  calls: WebhookCall[];
}> {
  return new Promise((resolve, reject) => {
    const calls: WebhookCall[] = [];
    const server = createServer((request, response) => {
      let body = "";
      request.on("data", (chunk) => {
        body += chunk;
      });
      request.on("end", () => {
        calls.push({
          body,
          signature: String(request.headers["x-hotpotato-signature"] ?? ""),
          event: String(request.headers["x-hotpotato-event"] ?? ""),
        });
        response.writeHead(200).end("ok");
      });
    });
    server.on("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const address = server.address();
      if (!address || typeof address === "string") {
        reject(new Error("no webhook address"));
        return;
      }
      resolve({ server, url: `http://127.0.0.1:${address.port}/hook`, calls });
    });
  });
}

test("skill, autopilot, and webhook notifications work together", async ({
  page,
}) => {
  const { server, url: webhookURL, calls } = await startWebhook();
  try {
    await loginDemo(page);

    const skillName = uniqueTitle("E2E 技能");
    await page.goto("/w/spud-lab/skills");
    await page.getByRole("button", { name: "新建技能" }).click();
    await page.getByLabel("名称").fill(skillName);
    await page
      .getByLabel("内容")
      .fill("发布前必须运行冒烟检查，并确认回滚步骤。");
    await page.getByRole("button", { name: "保存", exact: true }).click();
    await expect(page.getByText(skillName)).toBeVisible();

    await page.goto("/w/spud-lab/agents");
    const agentCard = page.locator("li").filter({ hasText: "薯条" }).first();
    await agentCard.getByRole("button", { name: /管理技能|查看技能/ }).click();
    await agentCard.getByRole("checkbox", { name: skillName }).check();
    await agentCard.getByRole("button", { name: "保存绑定" }).click();
    await expect(
      agentCard.getByRole("checkbox", { name: skillName }),
    ).toBeChecked();

    const playbookName = uniqueTitle("E2E 自动模板");
    await page.goto("/w/spud-lab/playbooks");
    await page.getByRole("link", { name: "新建模板" }).first().click();
    await page.getByLabel("模板名称").fill(playbookName);
    await page.getByLabel("第 1 步标题").fill("执行");
    await page.getByLabel("第 1 步负责人").selectOption({ label: "薯条" });
    await page.getByRole("button", { name: "保存模板" }).click();
    await page.waitForURL(/\/w\/spud-lab\/playbooks$/);
    await expect(
      page.locator("li").filter({ hasText: playbookName }),
    ).toBeVisible();

    await page.goto("/w/spud-lab/integrations");
    await page.getByRole("button", { name: "新建端点" }).click();
    await page.getByLabel("URL").fill(webhookURL);
    await page.getByRole("button", { name: "保存端点" }).click();
    await expect(page.getByText("签名密钥只展示这一次")).toBeVisible();
    await page.getByRole("button", { name: "完成" }).click();

    const autopilotName = uniqueTitle("E2E 自动派发");
    await page.goto("/w/spud-lab/autopilots");
    await page.getByRole("button", { name: "新建自动派发" }).click();
    await page.getByLabel("名称").fill(autopilotName);
    await page.getByLabel("路线模板").selectOption({ label: playbookName });
    await page.getByLabel("Cron（分 时 日 月 周）").fill("0 9 * * 1-5");
    await page.getByLabel("时区").fill("UTC");
    await page.getByRole("button", { name: "保存", exact: true }).click();

    const autopilotCard = page.locator("li").filter({ hasText: autopilotName });
    await expect(autopilotCard).toBeVisible();
    await autopilotCard.getByRole("button", { name: "立即运行" }).click();

    await page.waitForURL(/\/w\/spud-lab\/issues\/[0-9a-f-]+$/);
    await expect(page.getByText("GitHub 链接")).toBeVisible();
    await page.getByRole("button", { name: "添加链接" }).click();
    await page.getByLabel("标签").fill("PR #42");
    await page
      .getByLabel("URL", { exact: true })
      .fill("https://github.com/example/repo/pull/42");
    await page.getByRole("button", { name: "保存链接" }).click();
    await expect(page.getByRole("link", { name: "PR #42" })).toBeVisible();

    await expect(page.getByRole("button", { name: "批准交接" })).toBeVisible({
      timeout: 20_000,
    });
    await page.getByRole("button", { name: "批准交接" }).click();
    await page.getByRole("button", { name: "确认批准" }).click();
    await expect(page.getByText("这颗土豆落地了。")).toBeVisible();

    const deadline = Date.now() + 20_000;
    while (calls.length === 0 && Date.now() < deadline) {
      await page.waitForTimeout(500);
    }
    expect(calls.length).toBeGreaterThan(0);
    const call = calls[0];
    expect(call.event).toBe("issue.completed");
    expect(call.signature).toMatch(/^sha256=[0-9a-f]{64}$/);
    const payload = JSON.parse(call.body) as Record<string, unknown>;
    expect(payload.event).toBe("issue.completed");
    expect(String(payload.issue_title)).toContain(autopilotName);
    expect(call.body).not.toContain("Authorization");
    expect(call.body).not.toContain("hot-potato-demo");
  } finally {
    await new Promise<void>((resolve) => server.close(() => resolve()));
  }
});
