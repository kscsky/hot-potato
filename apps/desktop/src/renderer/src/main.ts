import type { DesktopState } from "../../shared/types";
import "./style.css";

const app = document.getElementById("app")!;
let state: DesktopState | null = null;
let tokenDirty = false;
let busy = false;

const STATUS_LABEL: Record<string, string> = {
  stopped: "已停止",
  starting: "启动中…",
  running: "运行中",
  error: "异常",
};

function el(tag: string, className = "", text = ""): HTMLElement {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text) node.textContent = text;
  return node;
}

function toast(message: string, isError = false): void {
  let node = document.querySelector<HTMLElement>(".toast");
  if (!node) {
    node = el("div", "toast");
    document.body.appendChild(node);
  }
  node.textContent = message;
  node.classList.toggle("error", isError);
  node.classList.add("show");
  setTimeout(() => node?.classList.remove("show"), 2600);
}

function field(labelText: string, input: HTMLElement): HTMLElement {
  const wrap = el("div", "field");
  wrap.appendChild(el("label", "", labelText));
  wrap.appendChild(input);
  return wrap;
}

function render(): void {
  if (!state) return;
  app.innerHTML = "";

  app.appendChild(el("h1", "", "Hot Potato 本地运行时"));
  app.appendChild(el("p", "subtitle", "管理本机守护进程（daemon）与本地仓库绑定。web 页面在浏览器里打开，本地资源在这里接管。"));

  renderDaemonCard();
  renderConfigCard();
  renderRepoCard();

  if (!state.configured) {
        const hint = el("div", "card");
    hint.appendChild(el("h2", "", "首次使用"));
    hint.appendChild(el("p", "desc", "还没有配置 Runtime token。请先在 web 端「运行时」页创建运行时并复制一次性 token，填到上面的配置里，保存后客户端会自动拉起守护进程并打开 Hot Potato。"));
    app.appendChild(hint);
  }
}

function renderDaemonCard(): void {
  if (!state) return;
  const card = el("div", "card");
  const head = el("div", "daemon-head");
  head.appendChild(el("h2", "", "守护进程"));

  const pill = el("span", "status-pill");
  pill.appendChild(el("span", `status-dot ${state.daemon.status}`));
  pill.appendChild(el("span", "", STATUS_LABEL[state.daemon.status] ?? state.daemon.status));
  if (state.daemon.pid) pill.appendChild(el("span", "meta", `PID ${state.daemon.pid}`));
  head.appendChild(pill);
  card.appendChild(head);

  if (!state.daemon.binaryExists) {
    card.appendChild(el("p", "error-text", `找不到 daemon 可执行文件：${state.daemon.binaryPath}`));
  }
  if (state.daemon.lastError) {
    card.appendChild(el("p", "error-text", state.daemon.lastError));
  }

  const actions = el("div", "actions");
  const startBtn = el("button", "", state.daemon.status === "stopped" ? "启动" : state.daemon.status === "running" ? "重启" : "启动") as HTMLButtonElement;
  startBtn.disabled = busy || !state.daemon.binaryExists || !state.hasToken || state.daemon.status === "starting";
  startBtn.onclick = async () => {
    await withBusy(async () => {
      if (state?.daemon.status === "running") await window.hotpotatoDesktop.restartDaemon();
      else await window.hotpotatoDesktop.startDaemon();
    });
  };
  const stopBtn = el("button", "ghost", "停止") as HTMLButtonElement;
  stopBtn.disabled = busy || state.daemon.status === "stopped";
  stopBtn.onclick = () => withBusy(() => window.hotpotatoDesktop.stopDaemon().then(() => undefined));
  actions.appendChild(startBtn);
  actions.appendChild(stopBtn);
  if (!state.hasToken) actions.appendChild(el("span", "meta", "先在下方填入 Runtime token"));
  card.appendChild(actions);
  app.appendChild(card);
}

function renderConfigCard(): void {
  if (!state) return;
  const card = el("div", "card");
  card.appendChild(el("h2", "", "连接配置"));
  card.appendChild(el("p", "desc", "服务器地址同时用于打开 web 和 daemon 上报（/api 由同一入口代理）。"));

  const serverInput = document.createElement("input");
  serverInput.type = "text";
  serverInput.value = state.serverUrl;
  serverInput.placeholder = "https://hotpotato.example.com";
  card.appendChild(field("服务器地址", serverInput));

  const tokenInput = document.createElement("input");
  tokenInput.type = "password";
  tokenInput.placeholder = state.hasToken ? "已保存（输入新 token 覆盖）" : "在 web 端运行时页创建后复制";
  tokenInput.value = "";
  tokenInput.oninput = () => {
    tokenDirty = tokenInput.value.trim() !== "";
  };
  card.appendChild(field("Runtime token", tokenInput));

  const sandboxSelect = document.createElement("select");
  for (const [value, label] of [
    ["none", "本机直跑（无沙箱）"],
    ["container", "容器沙箱（需要 Docker）"],
  ] as const) {
    const opt = document.createElement("option");
    opt.value = value;
    opt.textContent = label;
    sandboxSelect.appendChild(opt);
  }
  sandboxSelect.value = state.sandbox;
  card.appendChild(field("执行沙箱", sandboxSelect));

  const workRootRow = el("div", "field-row");
  const workRootInput = document.createElement("input");
  workRootInput.type = "text";
  workRootInput.value = state.workRoot;
  workRootInput.placeholder = "留空使用默认（~/.hotpotato/runs）";
  workRootRow.appendChild(field("运行目录", workRootInput));
  const browseBtn = el("button", "ghost small", "浏览…") as HTMLButtonElement;
  browseBtn.onclick = async () => {
    const picked = await window.hotpotatoDesktop.pickDirectory();
    if (picked) workRootInput.value = picked;
  };
  workRootRow.appendChild(browseBtn);
  const workRootField = el("div", "field");
  workRootField.appendChild(workRootRow);
  card.appendChild(workRootField);

  const autoStartLabel = el("label", "checkbox");
  const autoStartBox = document.createElement("input");
  autoStartBox.type = "checkbox";
  autoStartBox.checked = state.autoStart;
  autoStartLabel.appendChild(autoStartBox);
  autoStartLabel.appendChild(document.createTextNode("启动客户端时自动拉起守护进程"));
  card.appendChild(autoStartLabel);

  const tlsLabel = el("label", "checkbox");
  const tlsBox = document.createElement("input");
  tlsBox.type = "checkbox";
  tlsBox.checked = state.tlsSkipVerify;
  tlsLabel.appendChild(tlsBox);
  tlsLabel.appendChild(document.createTextNode("自签名证书：跳过 TLS 校验（localhost 自动跳过）"));
  tlsLabel.style.marginTop = "8px";
  card.appendChild(tlsLabel);

  const actions = el("div", "actions");
  const saveBtn = el("button", "", "保存配置") as HTMLButtonElement;
  saveBtn.disabled = busy;
  saveBtn.onclick = async () => {
    await withBusy(async () => {
      const patch: Parameters<typeof window.hotpotatoDesktop.saveConfig>[0] = {
        serverUrl: serverInput.value,
        sandbox: sandboxSelect.value as "none" | "container",
        workRoot: workRootInput.value,
        autoStart: autoStartBox.checked,
        tlsSkipVerify: tlsBox.checked,
      };
      if (tokenDirty) patch.runtimeToken = tokenInput.value.trim();
      await window.hotpotatoDesktop.saveConfig(patch);
      tokenDirty = false;
      toast("已保存。daemon 需要重启才能用新配置。");
    });
  };
  actions.appendChild(saveBtn);
  if (state.configured) {
    const openBtn = el("button", "ghost", "打开 Hot Potato") as HTMLButtonElement;
    openBtn.onclick = () => window.hotpotatoDesktop.openMain();
    actions.appendChild(openBtn);
  }
  card.appendChild(actions);
  app.appendChild(card);
}

function renderRepoCard(): void {
  if (!state) return;
  const card = el("div", "card");
  card.appendChild(el("h2", "", "本地仓库绑定"));
  card.appendChild(el("p", "desc", "浏览器无法访问本机目录。在这里把 web 端登记的仓库映射到本机路径，守护进程心跳会同步给服务端。"));

  if (state.daemon.status !== "running") {
    card.appendChild(el("div", "empty", "守护进程未运行，先启动它再绑定仓库。"));
    app.appendChild(card);
    return;
  }
  if (!state.repos) {
    card.appendChild(el("div", "empty", "读取仓库列表失败。"));
    app.appendChild(card);
    return;
  }
  if (state.repos.serverError) {
    card.appendChild(el("p", "error-text", `服务端仓库列表拉取失败：${state.repos.serverError}`));
  }

  const { bound, pending } = state.repos;
  if (bound.length === 0 && pending.length === 0) {
    card.appendChild(el("div", "empty", "工作区还没有登记仓库，先在 web 端「仓库」页创建。"));
  }

  for (const repo of bound) {
    const row = el("div", "repo");
    const info = el("div");
    info.appendChild(el("div", "name", repo.name || repo.id));
    info.appendChild(el("div", "path", repo.path));
    if (repo.git?.branch) {
      const dirty = (repo.git.changes ?? 0) > 0 ? ` · ${repo.git.changes} 处改动` : " · 干净";
      info.appendChild(el("div", "meta", `分支 ${repo.git.branch}${dirty}`));
    }
    row.appendChild(info);
    const unbindBtn = el("button", "ghost small", "解除绑定") as HTMLButtonElement;
    unbindBtn.disabled = busy;
    unbindBtn.onclick = async () => {
      await withBusy(async () => {
        const result = await window.hotpotatoDesktop.unbindRepo(repo.id);
        if (!result.ok) toast(result.error ?? "解绑失败", true);
      });
    };
    row.appendChild(unbindBtn);
    card.appendChild(row);
  }

  for (const repo of pending) {
    const row = el("div", "repo");
    const info = el("div");
    info.appendChild(el("div", "name", repo.name || repo.id));
    info.appendChild(el("div", "meta", `${repo.mode} · ${repo.default_branch}`));
    row.appendChild(info);
    const bindBtn = el("button", "small", "选择目录绑定") as HTMLButtonElement;
    bindBtn.disabled = busy;
    bindBtn.onclick = async () => {
      const picked = await window.hotpotatoDesktop.pickDirectory();
      if (!picked) return;
      await withBusy(async () => {
        const result = await window.hotpotatoDesktop.bindRepo(repo.id, picked);
        if (result.ok) toast(`已绑定 ${repo.name || repo.id}`);
        else toast(result.error ?? "绑定失败", true);
      });
    };
    row.appendChild(bindBtn);
    card.appendChild(row);
  }

  app.appendChild(card);
}

async function withBusy(fn: () => Promise<void>): Promise<void> {
  busy = true;
  render();
  try {
    await fn();
  } catch (err) {
    toast(err instanceof Error ? err.message : String(err), true);
  } finally {
    busy = false;
    render();
  }
}

async function init(): Promise<void> {
  state = await window.hotpotatoDesktop.getState();
  render();
  window.hotpotatoDesktop.onStateChanged((next) => {
    state = next;
    if (!busy) render();
  });
}

void init();
