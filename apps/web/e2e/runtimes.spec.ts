import { expect, test } from "@playwright/test";
import { spawn, spawnSync, type ChildProcess } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import {
  keepSingleTurn,
  loginDemo,
  openAcceptanceDecisions,
  uniqueTitle,
} from "./helpers";

const apiBase = process.env.PW_API_URL ?? "http://localhost:18080";
const repoRoot = resolve(__dirname, "../../..");
const isWindows = process.platform === "win32";

function killTree(child: ChildProcess) {
  if (!child.pid) return;
  if (isWindows) {
    spawnSync("taskkill", ["/pid", String(child.pid), "/T", "/F"], {
      stdio: "ignore",
    });
    return;
  }
  try {
    process.kill(-child.pid, "SIGKILL");
  } catch {
    child.kill("SIGKILL");
  }
}

async function setupRuntimeAgent(page: import("@playwright/test").Page) {
  const meResponse = await page.request.get(`${apiBase}/api/me`);
  const me = await meResponse.json();
  if (!meResponse.ok()) {
    throw new Error(`me failed: ${JSON.stringify(me)}`);
  }
  const csrf = me.data.csrf_token as string;
  const runtimeName = uniqueTitle("E2E 运行时");
  const runtimeResponse = await page.request.post(
    `${apiBase}/api/workspaces/spud-lab/runtimes`,
    { headers: { "X-CSRF-Token": csrf }, data: { name: runtimeName } },
  );
  const runtimeBody = await runtimeResponse.json();
  if (!runtimeResponse.ok()) {
    throw new Error(`runtime failed: ${JSON.stringify(runtimeBody)}`);
  }
  const agentName = uniqueTitle("E2E 真机智能体");
  const agentResponse = await page.request.post(
    `${apiBase}/api/workspaces/spud-lab/agents`,
    {
      headers: { "X-CSRF-Token": csrf },
      data: { name: agentName, runtime_id: runtimeBody.data.runtime.id },
    },
  );
  const agentBody = await agentResponse.json();
  if (!agentResponse.ok()) {
    throw new Error(`agent failed: ${JSON.stringify(agentBody)}`);
  }
  return {
    token: runtimeBody.data.token as string,
    runtimeName,
    agentName,
  };
}

async function waitForRuntimeOnline(page: import("@playwright/test").Page) {
  await expect
    .poll(
      async () => {
        const response = await page.request.get(
          `${apiBase}/api/workspaces/spud-lab/runtimes`,
        );
        const body = await response.json();
        return body.data.runtimes.some(
          (runtime: { online: boolean; name: string }) =>
            runtime.online && runtime.name.startsWith("E2E 运行时"),
        );
      },
      { timeout: 20_000 },
    )
    .toBe(true);
}

async function createBoundIssue(
  page: import("@playwright/test").Page,
  agentName: string,
) {
  await page.goto("/w/spud-lab/issues/new");
  await page.getByLabel("任务标题").fill(uniqueTitle("E2E 运行日志"));
  await keepSingleTurn(page);
  await page
    .getByLabel("承接人")
    .selectOption({ label: `${agentName} · 智能体` });
  await page.getByRole("button", { name: "创建任务" }).click();
  await page.waitForURL(/\/w\/spud-lab\/issues\/[0-9a-f-]+$/);
}

test("runtime page creates a runtime and shows offline waiting", async ({
  page,
}) => {
  await loginDemo(page);
  await page.goto("/w/spud-lab/runtimes");

  await page.getByRole("link", { name: "接入运行时" }).click();
  await page.waitForURL(/\/runtimes\/new$/);
  const runtimeName = uniqueTitle("E2E 离线运行时");
  await page.getByLabel("名称").fill(runtimeName);
  await page.getByRole("button", { name: "创建并获取启动命令" }).click();
  await expect(
    page.getByRole("heading", { name: "一次性 token" }),
  ).toBeVisible();
  await expect(page.getByText(/hotpotato-daemon --server/)).toBeVisible();
  await page.goto("/w/spud-lab/runtimes");
  await expect(page.getByText(runtimeName).first()).toBeVisible();
  await expect(page.getByText("离线").first()).toBeVisible();

  // Bind an agent to the offline runtime through the UI.
  await page.goto("/w/spud-lab/agents");
  const agentName = uniqueTitle("E2E 绑定智能体");
  await page.getByRole("button", { name: "新建智能体" }).click();
  await page.getByLabel("名称").fill(agentName);
  const runtimeSelect = page.getByLabel("执行方式");
  await runtimeSelect.selectOption({ label: `${runtimeName}（离线）` });
  await page.getByRole("button", { name: "确认添加" }).click();
  const card = page.locator("li").filter({ hasText: agentName });
  await expect(card.getByText("离线", { exact: true })).toBeVisible();

  await createBoundIssue(page, agentName);
  await expect(page.getByText("运行时离线").first()).toBeVisible();
  await expect(page.getByRole("button", { name: "指派承接人" })).toBeVisible();
});

test("fake daemon executes, shows logs, and cancellation stops the turn", async ({
  page,
}) => {
  await loginDemo(page);
  const { token, agentName } = await setupRuntimeAgent(page);
  const workRoot = mkdtempSync(join(tmpdir(), "hp-daemon-e2e-"));
  let output = "";
  const daemon = spawn(
    isWindows ? "go.exe" : "go",
    [
      "run",
      "./cmd/hotpotato-daemon",
      "--server",
      apiBase,
      "--token",
      token,
      "--adapters",
      JSON.stringify({ claude: { cli: "fake" } }),
      "--work-root",
      workRoot,
      "--run-timeout",
      "2m",
    ],
    {
      cwd: join(repoRoot, "services/daemon"),
      env: { ...process.env, HP_FAKE_ADAPTER_DELAY_MS: "6000" },
      stdio: ["ignore", "pipe", "pipe"],
      detached: !isWindows,
    },
  );
  daemon.stdout?.on("data", (chunk) => {
    output += String(chunk);
  });
  daemon.stderr?.on("data", (chunk) => {
    output += String(chunk);
  });

  try {
    await waitForRuntimeOnline(page);

    await createBoundIssue(page, agentName);
    await expect(page.getByText(/执行中|执行日志/).first()).toBeVisible({
      timeout: 20_000,
    });
    await expect(page.getByText("模拟执行器已启动").first()).toBeVisible({
      timeout: 20_000,
    });
    await openAcceptanceDecisions(page);
    await expect(page.getByRole("button", { name: "批准交接" })).toBeVisible();
    await expect(page.getByText("已成功").first()).toBeVisible();

    await createBoundIssue(page, agentName);
    await expect(page.getByText("模拟执行器已启动").first()).toBeVisible({
      timeout: 20_000,
    });
    await page.getByRole("button", { name: "取消运行" }).click();
    await page.getByRole("button", { name: "确认取消" }).click();
    await expect(page.getByText("智能体连续失败").first()).toBeVisible({
      timeout: 25_000,
    });
  } finally {
    killTree(daemon);
    rmSync(workRoot, { recursive: true, force: true });
    if (output.includes("panic")) {
      console.log("daemon output:", output.slice(-2000));
    }
  }
});
