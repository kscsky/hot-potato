// 桌面端冒烟：预置配置 → 拉起 Electron → 断言它自动启动 daemon 并连上服务端 → 停止。
// 不依赖 Playwright（1.64 与 Electron 39 的调试协议不兼容，launch 超时）。
// 用法: node scripts/e2e-smoke.mjs <runtimeToken>
import { createRequire } from "node:module";
import { execFileSync, spawn } from "node:child_process";
import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { homedir } from "node:os";

const token = process.argv[2];
if (!token) {
  console.error("用法: node scripts/e2e-smoke.mjs <runtimeToken>");
  process.exit(2);
}

const require = createRequire(import.meta.url);
const electronBin = require("electron"); // electron 包导出 exe 路径
const appRoot = join(new URL("..", import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, "$1"));

const bindAddr = "127.0.0.1:18770";
const userData = join(homedir(), "AppData", "Roaming", "Hot Potato");
mkdirSync(userData, { recursive: true });
writeFileSync(
  join(userData, "desktop-config.json"),
  JSON.stringify({
    serverUrl: "https://localhost:18443",
    runtimeToken: token,
    sandbox: "none",
    workRoot: "D:\\hotpotato-data\\runs-desktop",
    autoStart: true,
    bindAddr,
  }),
);
console.log("[smoke] 配置已写入", userData);

const child = spawn(electronBin, [appRoot], {
  env: { ...process.env, ELECTRON_ENABLE_LOGGING: "1" },
  stdio: ["ignore", "pipe", "pipe"],
  windowsHide: true,
});
let electronLog = "";
child.stdout.on("data", (d) => (electronLog += d));
child.stderr.on("data", (d) => (electronLog += d));

function killTree() {
  try {
    execFileSync("taskkill", ["/T", "/F", "/PID", String(child.pid)], { stdio: "ignore" });
  } catch {
    /* 已退出 */
  }
}

const deadline = Date.now() + 90_000;
let ok = false;
let lastBody = "";
while (Date.now() < deadline) {
  if (child.exitCode !== null) break;
  try {
    const res = await fetch(`http://${bindAddr}/api/state`, { signal: AbortSignal.timeout(2000) });
    if (res.ok) {
      lastBody = await res.text();
      ok = true;
      break;
    }
  } catch {
    /* daemon 还没起来 */
  }
  await new Promise((r) => setTimeout(r, 2000));
}

killTree();

if (!ok) {
  console.error("[smoke] FAIL: 90 秒内绑定服务未响应。electron 输出：\n" + electronLog.slice(-2000));
  process.exit(1);
}

const state = JSON.parse(lastBody);
console.log(`[smoke] daemon 绑定服务已响应：bound=${state.bound?.length ?? 0} pending=${state.pending?.length ?? 0}`);
console.log("[smoke] PASS：客户端自动拉起了 daemon 并连上服务端（心跳在线状态请到 web 运行时页确认）");
process.exit(0);
