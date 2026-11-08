"use strict";

const api = window.hotpotato;
const statusPill = document.getElementById("statusPill");
const pid = document.getElementById("pid");
const startedAt = document.getElementById("startedAt");
const token = document.getElementById("token");
const tokenState = document.getElementById("tokenState");
const workspacePath = document.getElementById("workspacePath");
const logView = document.getElementById("log");
const deepLink = document.getElementById("deepLink");

function renderStatus(status) {
  const running = Boolean(status && status.running);
  statusPill.textContent = running ? `daemon 运行中 · pid ${status.pid}` : "daemon 未启动";
  statusPill.className = `pill ${running ? "ok" : "muted"}`;
  pid.textContent = running ? String(status.pid) : "—";
  startedAt.textContent = running && status.startedAt
    ? new Date(status.startedAt).toLocaleString()
    : "—";
}

function appendLog(line) {
  logView.textContent += `${line}\n`;
  if (logView.textContent.length > 120_000) {
    logView.textContent = logView.textContent.slice(-90_000);
  }
  logView.scrollTop = logView.scrollHeight;
}

async function refresh() {
  renderStatus(await api.daemon.status());
  tokenState.textContent = (await api.daemon.hasToken()) ? "已保存" : "未保存";
  const lines = await api.daemon.logs(400);
  logView.textContent = lines.join("\n");
  logView.scrollTop = logView.scrollHeight;
}

document.getElementById("saveToken").addEventListener("click", async () => {
  if (!token.value.trim()) {
    tokenState.textContent = "请输入 token";
    return;
  }
  await api.daemon.setToken(token.value.trim());
  token.value = "";
  tokenState.textContent = "已加密保存";
});

document.getElementById("clearToken").addEventListener("click", async () => {
  await api.daemon.clearToken();
  tokenState.textContent = "已清除";
});

document.getElementById("start").addEventListener("click", async () => {
  try {
    renderStatus(await api.daemon.start());
  } catch (error) {
    tokenState.textContent = error.message;
  }
});

document.getElementById("stop").addEventListener("click", async () => {
  renderStatus(await api.daemon.stop());
});

document.getElementById("restart").addEventListener("click", async () => {
  try {
    renderStatus(await api.daemon.restart());
  } catch (error) {
    tokenState.textContent = error.message;
  }
});

document.getElementById("refreshLogs").addEventListener("click", refresh);

document.getElementById("openWorkspace").addEventListener("click", async () => {
  const target = workspacePath.value.trim() || "/";
  try {
    await api.workspace.open(target);
  } catch (error) {
    deepLink.textContent = error.message;
  }
});

document.getElementById("testNotification").addEventListener("click", async () => {
  await api.notifications.test();
});

api.daemon.onLog(appendLog);
api.daemon.onState(renderStatus);
api.onDeepLink((target) => {
  deepLink.textContent = `收到深链：${target}`;
});

refresh();
