"use strict";

const {
  app, BrowserWindow, Menu, Notification, ipcMain, net, session, shell,
} = require("electron");
const path = require("node:path");
const { parseDeepLink, isSafeExternal } = require("./links.cjs");
const { DaemonManager } = require("./daemon-manager.cjs");
const { saveToken, hasToken, clearToken } = require("./secrets.cjs");

const WEB_URL = (process.env.HP_WEB_URL || "http://localhost:3000").replace(/\/+$/, "");
const API_URL = (process.env.HP_API_URL || "http://localhost:18080").replace(/\/+$/, "");
const PARTITION = "persist:hotpotato";
const isDev = !app.isPackaged;

let dashboardWindow = null;
let workspaceWindow = null;
let notificationTimer = null;
const seenNotifications = new Set();

const daemon = new DaemonManager({
  apiUrl: API_URL,
  userData: app.getPath("userData"),
  onLog: (line) => {
    if (dashboardWindow && !dashboardWindow.isDestroyed()) {
      dashboardWindow.webContents.send("daemon:log", line);
    }
  },
  onState: (state) => {
    if (dashboardWindow && !dashboardWindow.isDestroyed()) {
      dashboardWindow.webContents.send("daemon:state", state);
    }
  },
});

function createDashboardWindow() {
  dashboardWindow = new BrowserWindow({
    width: 1040,
    height: 760,
    minWidth: 820,
    minHeight: 600,
    title: "Hot Potato",
    backgroundColor: "#101b20",
    webPreferences: {
      preload: path.join(__dirname, "..", "preload", "preload.cjs"),
      contextIsolation: true,
      sandbox: true,
      nodeIntegration: false,
      partition: PARTITION,
    },
  });
  dashboardWindow.loadFile(path.join(__dirname, "..", "renderer", "index.html"));
  dashboardWindow.webContents.setWindowOpenHandler(({ url }) => {
    if (isSafeExternal(url)) shell.openExternal(url);
    return { action: "deny" };
  });
  dashboardWindow.on("closed", () => {
    dashboardWindow = null;
  });
}

function createWorkspaceWindow(targetPath) {
  if (workspaceWindow && !workspaceWindow.isDestroyed()) {
    workspaceWindow.show();
    if (targetPath) workspaceWindow.loadURL(WEB_URL + targetPath);
    return workspaceWindow;
  }
  workspaceWindow = new BrowserWindow({
    width: 1280,
    height: 860,
    title: "Hot Potato 工作区",
    backgroundColor: "#faf7f2",
    webPreferences: {
      contextIsolation: true,
      sandbox: true,
      nodeIntegration: false,
      partition: PARTITION,
    },
  });
  workspaceWindow.webContents.setWindowOpenHandler(({ url }) => {
    if (isSafeExternal(url)) shell.openExternal(url);
    return { action: "deny" };
  });
  workspaceWindow.webContents.on("will-navigate", (event, url) => {
    if (!url.startsWith(WEB_URL)) {
      event.preventDefault();
      if (isSafeExternal(url)) shell.openExternal(url);
    }
  });
  workspaceWindow.on("closed", () => {
    workspaceWindow = null;
  });
  workspaceWindow.loadURL(WEB_URL + (targetPath || ""));
  return workspaceWindow;
}

function openWorkspace(targetPath) {
  if (targetPath && (!targetPath.startsWith("/") || targetPath.startsWith("//"))) {
    throw new Error("无效的工作区路径。");
  }
  createWorkspaceWindow(targetPath);
}

async function apiGet(pathname) {
  const ses = session.fromPartition(PARTITION);
  return new Promise((resolve, reject) => {
    const request = net.request({
      method: "GET",
      url: API_URL + pathname,
      session: ses,
      useSessionCookies: true,
    });
    request.setHeader("Accept", "application/json");
    request.on("response", (response) => {
      let body = "";
      response.on("data", (chunk) => {
        body += chunk.toString();
      });
      response.on("end", () => {
        resolve({ status: response.statusCode, body });
      });
    });
    request.on("error", reject);
    request.end();
  });
}

function showNotification(item) {
  if (!Notification.isSupported()) return;
  const title =
    item.kind === "review_ready"
      ? "待审核交接"
      : item.kind === "run_failed"
        ? "运行失败"
        : item.kind === "turn_assigned"
          ? "轮到你接手"
          : "Hot Potato";
  const notification = new Notification({
    title,
    body: item.issue_title || "工作区有新动态。",
  });
  notification.on("click", () => {
    if (item.workspace_slug && item.issue_id) {
      openWorkspace(`/w/${item.workspace_slug}/issues/${item.issue_id}`);
    }
  });
  notification.show();
}

async function pollNotifications(firstRun) {
  try {
    const response = await apiGet("/api/me/notifications?unread=1&limit=10");
    if (response.status !== 200) return;
    const parsed = JSON.parse(response.body);
    const items = parsed?.data?.notifications || [];
    for (const item of items) {
      if (seenNotifications.has(item.id)) continue;
      seenNotifications.add(item.id);
      if (!firstRun) showNotification(item);
    }
  } catch {
    // Login may not have happened yet; the next poll retries.
  }
}

function startNotificationPolling() {
  if (notificationTimer) return;
  pollNotifications(true);
  notificationTimer = setInterval(() => pollNotifications(false), 30_000);
}

function handleDeepLink(raw) {
  const target = parseDeepLink(raw);
  if (!target) return;
  openWorkspace(target);
  if (dashboardWindow && !dashboardWindow.isDestroyed()) {
    dashboardWindow.webContents.send("deep-link", target);
  }
}

function setupIpc() {
  ipcMain.handle("daemon:status", () => daemon.status());
  ipcMain.handle("daemon:has-token", () => hasToken());
  ipcMain.handle("daemon:set-token", (_event, token) => {
    saveToken(String(token || ""));
    return true;
  });
  ipcMain.handle("daemon:clear-token", () => {
    clearToken();
    return true;
  });
  ipcMain.handle("daemon:start", () => {
    const binary = daemon.binary(app.getAppPath(), process.resourcesPath);
    return daemon.start(binary);
  });
  ipcMain.handle("daemon:stop", () => daemon.stop());
  ipcMain.handle("daemon:restart", () => {
    daemon.stop();
    const binary = daemon.binary(app.getAppPath(), process.resourcesPath);
    return daemon.start(binary);
  });
  ipcMain.handle("daemon:logs", (_event, limit) => daemon.logs(limit));
  ipcMain.handle("workspace:open", (_event, targetPath) => {
    openWorkspace(String(targetPath || ""));
    return true;
  });
  ipcMain.handle("notifications:test", () => {
    showNotification({
      kind: "review_ready", issue_title: "这是一条桌面通知测试。",
    });
    return true;
  });
}

function buildMenu() {
  return Menu.buildFromTemplate([
    {
      label: "Hot Potato",
      submenu: [
        { label: "控制台", click: () => createDashboardWindow() },
        { label: "打开工作区", click: () => openWorkspace("") },
        { type: "separator" },
        { role: "quit" },
      ],
    },
    {
      label: "Daemon",
      submenu: [
        {
          label: "启动",
          click: () => daemon.start(daemon.binary(app.getAppPath(), process.resourcesPath)),
        },
        { label: "停止", click: () => daemon.stop() },
        { label: "重启", click: () => {
          daemon.stop();
          daemon.start(daemon.binary(app.getAppPath(), process.resourcesPath));
        } },
      ],
    },
    {
      label: "视图",
      submenu: [{ role: "reload" }, { role: "toggleDevTools" }, { type: "separator" }, { role: "resetZoom" }, { role: "zoomIn" }, { role: "zoomOut" }],
    },
  ]);
}

function setupAutoUpdate() {
  const feed = process.env.HP_DESKTOP_UPDATE_URL;
  if (!app.isPackaged || !feed) return;
  try {
    const { autoUpdater } = require("electron-updater");
    autoUpdater.setFeedURL({ provider: "generic", url: feed });
    autoUpdater.checkForUpdatesAndNotify().catch(() => {});
  } catch {
    // Update is optional; packaging without electron-updater still runs.
  }
}

const gotLock = app.requestSingleInstanceLock();
if (!gotLock) {
  app.quit();
} else {
  app.on("second-instance", (_event, argv) => {
    const deepLink = argv.find((arg) => arg.startsWith("hotpotato://"));
    if (deepLink) handleDeepLink(deepLink);
    else if (dashboardWindow) dashboardWindow.show();
  });
  app.on("open-url", (event, url) => {
    event.preventDefault();
    handleDeepLink(url);
  });
  app.setAsDefaultProtocolClient("hotpotato");
  app.whenReady().then(() => {
    setupIpc();
    Menu.setApplicationMenu(buildMenu());
    createDashboardWindow();
    startNotificationPolling();
    setupAutoUpdate();
    const initial = process.argv.find((arg) => arg.startsWith("hotpotato://"));
    if (initial) handleDeepLink(initial);
    app.on("activate", () => {
      if (BrowserWindow.getAllWindows().length === 0) createDashboardWindow();
    });
  });
  app.on("window-all-closed", () => {
    if (process.platform !== "darwin") app.quit();
  });
  app.on("before-quit", () => {
    daemon.stop();
    if (notificationTimer) clearInterval(notificationTimer);
  });
}
