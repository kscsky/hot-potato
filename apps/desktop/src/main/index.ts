import { app, BrowserWindow, dialog, ipcMain, Menu, nativeImage, shell, Tray } from "electron";
import { join } from "path";
import type { BindResult, DesktopState, SaveConfigPatch } from "../shared/types";
import { currentConfig, isConfigured, loadConfig, saveConfig } from "./config";
import {
  callBindApi,
  daemonState,
  fetchRepoState,
  onDaemonChange,
  restartDaemon,
  shutdownDaemon,
  startDaemon,
  stopDaemon,
} from "./daemon";

let mainWindow: BrowserWindow | null = null;
let setupWindow: BrowserWindow | null = null;
let tray: Tray | null = null;
let daemonStopped = false;

function rendererEntry(): string {
  return join(__dirname, "../renderer/index.html");
}

function preloadEntry(): string {
  return join(__dirname, "../preload/index.js");
}

/** asar 内的文件原生 API 读不到，打包后图标走 extraResources */
function assetPath(name: string): string {
  if (app.isPackaged) return join(process.resourcesPath, "assets", name);
  return join(app.getAppPath(), "build", name);
}

function trayIcon(): Electron.NativeImage {
  const image = nativeImage.createFromPath(assetPath("tray.png"));
  return image.isEmpty() ? nativeImage.createEmpty() : image;
}

function collectState(): DesktopState {
  const cfg = currentConfig();
  return {
    configured: isConfigured(cfg),
    serverUrl: cfg.serverUrl,
    hasToken: cfg.runtimeToken.trim() !== "",
    sandbox: cfg.sandbox,
    workRoot: cfg.workRoot,
    autoStart: cfg.autoStart,
    bindAddr: cfg.bindAddr,
    tlsSkipVerify: cfg.tlsSkipVerify,
    daemon: daemonState(),
    repos: null,
  };
}

async function collectFullState(): Promise<DesktopState> {
  const state = collectState();
  if (state.daemon.status === "running") {
    state.repos = await fetchRepoState(currentConfig());
  }
  return state;
}

function broadcastState(): void {
  void collectFullState().then((state) => {
    for (const win of [mainWindow, setupWindow]) {
      win?.webContents.send("desktop:state-changed", state);
    }
    updateTray(state);
  });
}

function updateTray(state?: DesktopState): void {
  if (!tray) return;
  const s = state ?? collectState();
  const statusLabel = { stopped: "已停止", starting: "启动中…", running: "运行中", error: "异常" }[s.daemon.status];
  tray.setToolTip(`Hot Potato — daemon ${statusLabel}`);
  tray.setContextMenu(
    Menu.buildFromTemplate([
      { label: `守护进程：${statusLabel}${s.daemon.pid ? ` (PID ${s.daemon.pid})` : ""}`, enabled: false },
      { type: "separator" },
      { label: "打开 Hot Potato", click: () => showMainWindow() },
      { label: "本地运行时与仓库绑定", click: () => showSetupWindow() },
      { type: "separator" },
      {
        label: s.daemon.status === "stopped" ? "启动守护进程" : "停止守护进程",
        click: () => {
          void (s.daemon.status === "stopped" ? startDaemon(currentConfig()) : stopDaemon()).then(broadcastState);
        },
      },
      { type: "separator" },
      {
        label: "退出",
        click: () => {
          app.quit();
        },
      },
    ]),
  );
}

function createBaseWindow(options: Electron.BrowserWindowConstructorOptions): BrowserWindow {
  const win = new BrowserWindow({
    show: false,
    autoHideMenuBar: true,
    icon: trayIcon(),
    webPreferences: {
      preload: preloadEntry(),
      sandbox: true,
      contextIsolation: true,
      nodeIntegration: false,
    },
    ...options,
  });
  win.webContents.setWindowOpenHandler(({ url }) => {
    void shell.openExternal(url);
    return { action: "deny" };
  });
  win.once("ready-to-show", () => win.show());
  return win;
}

function showMainWindow(): void {
  if (mainWindow && !mainWindow.isDestroyed()) {
    mainWindow.focus();
    return;
  }
  mainWindow = createBaseWindow({ width: 1440, height: 900, minWidth: 960, minHeight: 600 });
  mainWindow.on("closed", () => {
    mainWindow = null;
  });
  void mainWindow.loadURL(currentConfig().serverUrl);
}

function showSetupWindow(): void {
  if (setupWindow && !setupWindow.isDestroyed()) {
    setupWindow.focus();
    return;
  }
  setupWindow = createBaseWindow({ width: 860, height: 780, minWidth: 720, minHeight: 560, title: "Hot Potato 本地运行时" });
  setupWindow.on("closed", () => {
    setupWindow = null;
  });
  void setupWindow.loadFile(rendererEntry());
}

function registerIpc(): void {
  ipcMain.handle("desktop:get-state", () => collectFullState());

  ipcMain.handle("desktop:save-config", async (_event, patch: SaveConfigPatch) => {
    await saveConfig({
      serverUrl: patch.serverUrl,
      runtimeToken: patch.runtimeToken !== undefined ? patch.runtimeToken : currentConfig().runtimeToken,
      sandbox: patch.sandbox,
      workRoot: patch.workRoot,
      autoStart: patch.autoStart,
      tlsSkipVerify: patch.tlsSkipVerify,
    });
    broadcastState();
    return collectFullState();
  });

  ipcMain.handle("desktop:start-daemon", async () => {
    await startDaemon(currentConfig());
    broadcastState();
    return collectFullState();
  });

  ipcMain.handle("desktop:stop-daemon", async () => {
    await stopDaemon();
    broadcastState();
    return collectFullState();
  });

  ipcMain.handle("desktop:restart-daemon", async () => {
    await restartDaemon(currentConfig());
    broadcastState();
    return collectFullState();
  });

  ipcMain.handle("desktop:pick-directory", async (event) => {
    const win = BrowserWindow.fromWebContents(event.sender) ?? mainWindow;
    const options: Electron.OpenDialogOptions = { properties: ["openDirectory"], title: "选择目录" };
    const result = win ? await dialog.showOpenDialog(win, options) : await dialog.showOpenDialog(options);
    return result.canceled ? null : result.filePaths[0];
  });

  ipcMain.handle("desktop:bind-repo", async (_event, payload: { id: string; path: string }): Promise<BindResult> => {
    const result = await callBindApi(currentConfig(), "bind", { repository_id: payload.id, path: payload.path });
    broadcastState();
    return result;
  });

  ipcMain.handle("desktop:unbind-repo", async (_event, payload: { id: string }): Promise<BindResult> => {
    const result = await callBindApi(currentConfig(), "unbind", { repository_id: payload.id });
    broadcastState();
    return result;
  });

  ipcMain.handle("desktop:open-main", () => showMainWindow());
  ipcMain.handle("desktop:open-setup", () => showSetupWindow());
}

/** 只信任已配置服务器地址的自签名证书，其余仍按系统规则校验 */
function registerCertificateHandler(): void {
  app.on("certificate-error", (event, _webContents, url, _error, _certificate, callback) => {
    try {
      const configured = new URL(currentConfig().serverUrl);
      const target = new URL(url);
      if (configured.host === target.host) {
        event.preventDefault();
        callback(true);
        return;
      }
    } catch {
      /* 落到默认拒绝 */
    }
    callback(false);
  });
}

const gotLock = app.requestSingleInstanceLock();
if (!gotLock) {
  app.quit();
} else {
  app.on("second-instance", () => {
    showMainWindow();
  });

  void app.whenReady().then(async () => {
    const cfg = await loadConfig();
    registerCertificateHandler();
    registerIpc();
    onDaemonChange(broadcastState);

    tray = new Tray(trayIcon());
    updateTray();

    if (isConfigured(cfg)) {
      if (cfg.autoStart) {
        startDaemon(cfg)
          .catch(() => undefined)
          .finally(broadcastState);
      }
      showMainWindow();
    } else {
      showSetupWindow();
    }
  });

  app.on("window-all-closed", () => {
    // 留在托盘，守护进程继续跑
  });

  app.on("before-quit", (event) => {
    if (!daemonStopped) {
      event.preventDefault();
      void shutdownDaemon().then(() => {
        daemonStopped = true;
        app.quit();
      });
    }
  });
}
