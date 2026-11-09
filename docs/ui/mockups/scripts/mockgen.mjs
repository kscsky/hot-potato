// Generator for the batch 1-9 mockup screens. Run from anywhere:
//   node docs/ui/mockups/scripts/mockgen.mjs
// Writes static HTML into docs/ui/mockups/screens/. No runtime JS data needed: bodies are static.
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

const here = dirname(fileURLToPath(import.meta.url));
const screensDir = join(here, "..", "screens");

const NAV = [
  {
    group: "工作台",
    items: [
      ["issues.html", "任务", '<span class="nav-count">12</span>'],
      ["shell.html", "总览", ""],
      ["inbox.html", "我的回合", '<span class="nav-count ember">5</span>'],
      ["chat.html", "Chat", '<span class="nav-count">2</span>'],
    ],
  },
  {
    group: "团队",
    items: [
      ["squads.html", "小队", '<span class="nav-count">3</span>'],
      ["playbooks.html", "路线模板", '<span class="nav-count">4</span>'],
      ["agents.html", "智能体", '<span class="nav-count">4</span>'],
      ["members.html", "成员", '<span class="nav-count">6</span>'],
    ],
  },
  {
    group: "项目",
    items: [["projects.html", "项目", '<span class="nav-count">3</span>']],
  },
  {
    group: "接入",
    items: [
      ["triggers.html", "触发端点", '<span class="nav-count">3</span>'],
      ["channels.html", "渠道", '<span class="nav-status"><span class="status-dot warning"></span>1 待配置</span>'],
      ["integrations.html", "出站通知", ""],
    ],
  },
  {
    group: "能力",
    items: [
      ["knowledge.html", "团队记忆", '<span class="nav-count">18</span>'],
      ["skills.html", "技能", '<span class="nav-count">7</span>'],
      ["autopilots.html", "自动派发", '<span class="nav-count">2</span>'],
      ["adapters.html", "适配器", ""],
    ],
  },
  {
    group: "资源",
    items: [
      ["repositories.html", "仓库", '<span class="nav-status"><span class="status-dot warning"></span>1 占用</span>'],
      ["runtimes.html", "运行时", '<span class="nav-status"><span class="status-dot danger"></span>1 离线</span>'],
      ["storage.html", "存储", ""],
    ],
  },
  {
    group: "账户",
    items: [
      ["github-connect.html", "GitHub", ""],
      ["pats.html", "PAT", ""],
      ["cli-docs.html", "CLI", ""],
      ["orgs.html", "组织", ""],
    ],
  },
  {
    group: "设置",
    items: [["settings.html", "工作区设置", ""]],
  },
];

function navHtml(current) {
  return NAV.map(
    (g) => `          <div class="nav-group">
            <p class="nav-group-title">${g.group}</p>
${g.items
  .map(
    ([href, label, side]) =>
      `            <a class="nav-link" href="${href}"${href === current ? ' aria-current="page"' : ""}><span class="nav-label">${label}</span>${side}</a>`,
  )
  .join("\n")}
          </div>`,
  ).join("\n");
}

function head(title, current) {
  return `<!doctype html>
<html lang="zh-CN">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Hot Potato · ${title}</title>
    <link rel="preconnect" href="https://fonts.googleapis.com" />
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin />
    <link
      href="https://fonts.googleapis.com/css2?family=Noto+Sans+SC:wght@400;500;600;700&family=Work+Sans:wght@300;400;500;600;700&display=swap"
      rel="stylesheet"
    />
    <link rel="stylesheet" href="../styles/tokens.css" />
    <link rel="stylesheet" href="../styles/app.css" />
  </head>
  <body>
    <a class="sr-only" href="#main">跳到正文</a>
    <div class="drawer-backdrop" data-close-drawer></div>
    <div class="app">
      <aside class="sidebar" aria-label="工作区导航">
        <div class="brand-row">
          <a class="brand" href="../index.html" aria-label="Hot Potato 验收台">
            <svg class="brand-mark" viewBox="0 0 40 40" fill="none" aria-hidden="true">
              <rect width="40" height="40" rx="12" fill="#b8e0d9" />
              <path d="M11 14h14m-4-4 4 4-4 4M29 26H15m4-4-4 4 4 4" stroke="#173b42" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
            <span class="brand-name">Hot Potato</span>
          </a>
          <button class="icon-button has-badge" type="button" aria-label="通知，3 条未读" data-notif-toggle>
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M18 8a6 6 0 0 0-12 0c0 7-3 8-3 8h18s-3-1-3-8" />
              <path d="M13.7 21a2 2 0 0 1-3.4 0" />
            </svg>
          </button>
        </div>
        <div class="workspace-card">
          <p class="workspace-name">土豆实验室</p>
          <p class="workspace-slug">/w/spud-lab · 6 位成员</p>
        </div>
        <nav class="nav">
${navHtml(current)}
        </nav>
        <div class="sidebar-foot">
          <div class="sidebar-user"><span class="avatar">陈</span><div><p class="sidebar-user-name">陈默</p><p class="sidebar-user-email">chenmo@example.com</p></div></div>
          <div class="sidebar-links"><a href="#">账号设置</a><a href="#">退出登录</a><a href="../index.html">验收台</a></div>
        </div>
      </aside>
      <div class="main-shell">
        <header class="topbar">
          <div class="topbar-left">
            <button class="icon-button mobile-menu" type="button" aria-label="打开导航" aria-expanded="false" data-drawer-toggle>
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M4 6h16M4 12h16M4 18h16" /></svg>
            </button>
            <div class="breadcrumbs"><a href="shell.html">土豆实验室</a><span class="sep">/</span><span class="current">@@CRUMB@@</span></div>
          </div>
          <div class="topbar-right">
            <button class="search-trigger" type="button" aria-label="搜索任务、成员和记忆">
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
              <span class="search-label">搜索任务、成员和记忆</span><span class="kbd">⌘K</span>
            </button>
            <button class="icon-button has-badge" type="button" aria-label="通知，3 条未读" data-notif-toggle>
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <path d="M18 8a6 6 0 0 0-12 0c0 7-3 8-3 8h18s-3-1-3-8" />
                <path d="M13.7 21a2 2 0 0 1-3.4 0" />
              </svg>
            </button>
            <span class="user-chip badge"><span class="avatar sm">陈</span>陈默 · 所有者</span>
          </div>
        </header>
        <main class="content" id="main">`;
}

const NOTIF_POP = `    <div class="notif-pop" hidden style="position: fixed; top: 66px; right: 24px; z-index: 50; width: 320px; border-radius: var(--radius-lg); background: var(--paper-raised); padding: 12px">
      <div style="display: flex; justify-content: space-between; align-items: baseline"><strong style="font-size: 13px">通知</strong><a class="section-link" href="#" style="font-size: 13px">全部标为已读</a></div>
      <div class="activity-list" style="padding: 8px 0 0">
        <div class="activity"><span class="avatar sm ink">拿</span><div><strong>拿铁</strong> 提交了「冒烟验证」交接包<time>12 分钟前</time></div></div>
        <div class="activity"><span class="avatar sm butter">系</span><div><strong>预览机</strong> 离线，HP-141 暂停<time>10 分钟前</time></div></div>
        <div class="activity"><span class="avatar sm ember">薯</span><div><strong>薯条</strong> 在 HP-139 运行失败<time>1 小时前</time></div></div>
      </div>
    </div>`;

function demoBar(states) {
  const chips = states
    .map(
      ([key, label], i) =>
        `<button class="demo-chip" type="button" data-demo-state="${key}" aria-pressed="${i === 0}">${label}</button>`,
    )
    .join("");
  return `    <div class="demo-bar" role="group" aria-label="验收状态切换">
      <span class="demo-bar-label">验收状态</span>
      ${chips}
      <button class="demo-hide" type="button" data-demo-hide>隐藏</button>
    </div>
    <button class="demo-toggle" type="button" aria-label="打开验收状态" aria-expanded="false" data-demo-toggle>验收状态</button>`;
}

function foot(states) {
  return `        </main>
      </div>
    </div>
${demoBar(states)}
${NOTIF_POP}
    <script src="../fixtures/page.js"></script>
  </body>
</html>
`;
}

// ---- shared state fragments ------------------------------------------------

function loadingView(note = "正在加载，不会闪烁或显示半截内容。") {
  return `<section data-view="loading" hidden aria-busy="true">
  <div class="skeleton skeleton-title" style="width: 34%"></div>
  <div class="skeleton skeleton-line" style="width: 52%; margin-top: 14px"></div>
  <div class="skeleton" style="height: 180px; margin-top: 22px; border-radius: 16px"></div>
  <div class="skeleton" style="height: 220px; margin-top: 16px; border-radius: 16px"></div>
  <p class="text-muted" style="margin-top: 16px; font-size: 13px">${note}</p>
</section>`;
}

function errorView(title, copy) {
  return `<section data-view="error" hidden>
  <div class="error-state">
    <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 8v5" /><path d="M12 17h.01" /><path d="M10.3 3.7 2.6 17a2 2 0 0 0 1.7 3h15.4a2 2 0 0 0 1.7-3L13.7 3.7a2 2 0 0 0-3.4 0Z" /></svg></span>
    <h1 class="error-title">${title}</h1>
    <p class="error-copy">${copy}</p>
    <div class="empty-actions"><button class="btn btn-primary" type="button">重新加载</button></div>
  </div>
</section>`;
}

function emptyView(title, copy, actions) {
  return `<section data-view="empty" hidden>
  <div class="empty-state" style="margin-top: 28px" data-ui>
    <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M9 10a3 3 0 0 1 5.9 1.7l-.8 1.6M17 20h-1M12 14l-2 2m0 0-2-2m2 2v-6"/><path d="M10 11a4 4 0 0 1 4-4h1a4 4 0 0 1 4 4v1a4 4 0 0 1-4 4h-1a4 4 0 0 1-4-4v-1"/></svg></span>
    <h2 class="empty-title">${title}</h2>
    <p class="empty-copy">${copy}</p>
    <div class="empty-actions">${actions}</div>
  </div>
</section>`;
}

function permissionView(copy) {
  return `<section data-view="permission" hidden>
  <div class="state-page">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="10" width="16" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3" /></svg></span>
      <h1 class="error-title">这个区域对你只读。</h1>
      <p class="error-copy">${copy}</p>
      <div class="empty-actions"><a class="btn btn-secondary" href="shell.html">回到总览</a></div>
    </div>
  </div>
</section>`;
}

function viewerBanner(copy) {
  return `<div class="banner" role="note"><span class="banner-icon" aria-hidden="true">!</span><p><strong>你是观察者。</strong>${copy}</p></div>`;
}

function views(page) {
  // page.states: [ [key, label, html] ]; first is default visible
  return page.states
    .map(
      ([key, , html], i) =>
        `<section data-view="${key}"${i === 0 ? "" : " hidden"}>\n${html}\n</section>`,
    )
    .join("\n");
}

function emit(page) {
  if (page.shell === "auth") return emitAuth(page);
  if (page.shell === "site") return emitSite(page);
  const html = `${head(page.title, page.current)}
          ${views(page)}
${foot(page.states)}`.replace("@@CRUMB@@", page.crumb);
  writeFileSync(join(screensDir, page.file), html, "utf8");
  console.log("wrote", page.file);
}

const pages = [];
function def(page) {
  pages.push(page);
}

// ---- 站点壳（无侧边栏：登录/注册/法律/状态等站外页面） ----------------------

const AUTH_ASIDE = `        <aside class="login-aside">
          <a class="brand" href="../index.html" aria-label="Hot Potato 验收台">
            <svg class="brand-mark" viewBox="0 0 40 40" fill="none" aria-hidden="true">
              <rect width="40" height="40" rx="12" fill="#b8e0d9" />
              <path d="M11 14h14m-4-4 4 4-4 4M29 26H15m4-4-4 4 4 4" stroke="#173b42" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
            <span class="brand-name">Hot Potato</span>
          </a>
          <div>
            <p class="login-tagline">接住再走，<br />别让它掉。</p>
            <div class="login-mini" data-ui>
              <strong>HP-142 · 把发布流程迁到自动接力</strong>
              <p>第 3 棒 · 拿铁已交付，12 项检查全部通过，正等陈默批准。</p>
              <span class="pill warn">待审核 · 轮到陈默</span>
            </div>
          </div>
          <div class="login-truths">
            <span><span class="status-dot online"></span>同一时刻只有一棒在推进</span>
            <span style="animation: rise-in 420ms 300ms ease-out both"><span class="status-dot online"></span>每棒必须带着上下文交接</span>
            <span style="animation: rise-in 420ms 380ms ease-out both"><span class="status-dot warning"></span>停住的原因永远可见</span>
          </div>
        </aside>`;

function siteHead(title) {
  return `<!doctype html>
<html lang="zh-CN">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Hot Potato · ${title}</title>
    <link rel="preconnect" href="https://fonts.googleapis.com" />
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin />
    <link
      href="https://fonts.googleapis.com/css2?family=Noto+Sans+SC:wght@400;500;600;700&family=Work+Sans:wght@300;400;500;600;700&display=swap"
      rel="stylesheet"
    />
    <link rel="stylesheet" href="../styles/tokens.css" />
    <link rel="stylesheet" href="../styles/app.css" />
  </head>
  <body>
    <a class="sr-only" href="#main">跳到正文</a>`;
}

function siteFoot(states) {
  return `
${demoBar(states)}
    <script src="../fixtures/page.js"></script>
  </body>
</html>
`;
}

function emitAuth(page) {
  const body = page.states
    .map(
      ([key, , html], i) =>
        `<section class="login-main" data-view="${key}"${i === 0 ? "" : " hidden"}>\n${html}\n</section>`,
    )
    .join("\n");
  const html = `${siteHead(page.title)}
    <main class="login-stage" id="main">
      <div class="login-card">
${AUTH_ASIDE}
${body}
      </div>
    </main>
${siteFoot(page.states)}`;
  writeFileSync(join(screensDir, page.file), html, "utf8");
  console.log("wrote", page.file);
}

function emitSite(page) {
  const html = `${siteHead(page.title)}
    <header class="site-top">
      <a class="brand" href="../index.html" aria-label="Hot Potato 验收台">
        <svg class="brand-mark" viewBox="0 0 40 40" fill="none" aria-hidden="true">
          <rect width="40" height="40" rx="12" fill="#b8e0d9" />
          <path d="M11 14h14m-4-4 4 4-4 4M29 26H15m4-4-4 4 4 4" stroke="#173b42" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
        <span class="brand-name">Hot Potato</span>
      </a>
      <nav class="site-top-links" aria-label="站点">
        <a href="landing.html">首页</a><a href="status.html">状态</a><a href="support.html">支持</a><a href="login.html">登录</a>
      </nav>
    </header>
    <main class="site-main" id="main">
${views(page)}
    </main>
${siteFoot(page.states)}`;
  writeFileSync(join(screensDir, page.file), html, "utf8");
  console.log("wrote", page.file);
}

// ================= 批次 1：补当前管理面 =================

def({
  file: "agent-edit.html",
  title: "编辑智能体",
  crumb: "智能体 / 拿铁",
  current: "agents.html",
  states: [
    ["normal", "正常", `
  <nav aria-label="面包屑" style="font-size:13px;color:var(--ink-muted)"><a class="text-link" href="agents.html">← 智能体名册</a></nav>
  <div class="page-head" style="margin-top:14px">
    <div><h1 class="page-title"><span class="title-reveal">拿铁。</span></h1><p class="page-subtitle">改名称、归属和运行时；适配器只能选运行时本机声明可用的。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><span class="pill ok">运行中</span><button class="btn btn-secondary" type="button">停用</button></div>
  </div>
  <div class="edit-layout" style="margin-top:22px">
    <div>
      <section class="edit-card" data-ui>
        <div class="card-head"><h2 class="card-title">基本</h2><span class="card-meta">PROFILE</span></div>
        <div class="form-grid" style="margin-top:16px">
          <div class="field"><label class="field-label" for="ae-name">名称</label><input id="ae-name" class="input" value="拿铁" /></div>
          <div class="field"><label class="field-label" for="ae-owner">归属成员</label><select id="ae-owner" class="select"><option>陈默</option><option>何欢</option><option>赵一</option></select><p class="field-hint">借出者负责它的运行费用与行为。</p></div>
          <div class="field field-full"><label class="field-label" for="ae-desc">说明</label><textarea id="ae-desc" class="input" rows="2">负责冒烟验证与发布检查，语气克制，先跑测试再下结论。</textarea></div>
          <div class="field field-full"><span class="field-label">颜色</span>
            <div class="chip-row" role="radiogroup" aria-label="智能体颜色">
              <button class="chip" type="button" aria-pressed="true" style="background:#315c61;color:#fff">墨青</button>
              <button class="chip" type="button" aria-pressed="false" style="background:#e8aa45;color:#3d2b12">奶油</button>
              <button class="chip" type="button" aria-pressed="false" style="background:#b64843;color:#fff">砖红</button>
              <button class="chip" type="button" aria-pressed="false" style="background:#28765d;color:#fff">苔绿</button>
            </div>
          </div>
        </div>
      </section>
      <section class="edit-card" style="margin-top:16px" data-ui>
        <div class="card-head"><h2 class="card-title">运行环境</h2><span class="card-meta">RUNTIME</span></div>
        <div class="form-grid" style="margin-top:16px">
          <div class="field"><label class="field-label" for="ae-runtime">运行时</label><select id="ae-runtime" class="select"><option>构建机 A · 在线</option><option>预览机 · 离线</option><option>不绑定</option></select><p class="field-hint">离线运行时不会领取新任务。</p></div>
          <div class="field"><label class="field-label" for="ae-adapter">适配器</label><select id="ae-adapter" class="select"><option>Claude Code · v2.1</option><option>Codex CLI · v0.5</option></select><p class="field-hint">只列出构建机 A 上 doctor 通过的适配器。</p></div>
        </div>
      </section>
      <section class="edit-card" style="margin-top:16px" data-ui>
        <div class="card-head"><h2 class="card-title">技能绑定</h2><span class="card-meta">SKILLS</span></div>
        <div class="section-stack" style="margin-top:14px">
          <label class="check-row"><input type="checkbox" checked /> <span><strong>发布检查清单</strong><span class="field-hint" style="display:block">冒烟、回滚、值班交接三步。</span></span></label>
          <label class="check-row"><input type="checkbox" checked /> <span><strong>依赖漏洞巡检</strong><span class="field-hint" style="display:block">每周一次，异常写团队记忆。</span></span></label>
          <label class="check-row"><input type="checkbox" /> <span><strong>文案润色</strong><span class="field-hint" style="display:block">面向用户的文案二次校对。</span></span></label>
        </div>
        <div class="form-actions"><button class="btn btn-primary" type="button">保存修改</button><a class="btn btn-ghost" href="agents.html">取消</a></div>
      </section>
    </div>
    <aside class="edit-side">
      <section class="side-card" data-ui>
        <h2 class="side-mini">状态</h2>
        <div class="kv"><span>状态</span><strong>已启用 · 在线</strong></div>
        <div class="kv"><span>创建于</span><strong>2026-09-12</strong></div>
        <div class="kv"><span>最近运行</span><strong>12 分钟前</strong></div>
        <div class="kv"><span>累计回合</span><strong>148</strong></div>
      </section>
      <section class="side-card" style="margin-top:14px" data-ui>
        <h2 class="side-mini">危险操作</h2>
        <p class="field-hint">停用后它不再领取新任务，进行中的回合会跑完。删除会一并移除技能绑定。</p>
        <div class="card-actions" style="margin-top:12px"><button class="btn btn-secondary" type="button">停用智能体</button><button class="btn btn-danger" type="button">删除</button></div>
      </section>
    </aside>
  </div>`],
    ["saved", "已保存", `
  <div class="banner ok" role="status" data-ui><span class="banner-icon" aria-hidden="true"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="m4 12.5 5 5L20 6.5" /></svg></span><p><strong>已保存。</strong>拿铁的归属改为陈默，适配器保持 Claude Code。下一次派发立即生效。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">拿铁。</h1><p class="page-subtitle">修改已写入，运行中的回合不受影响。</p></div><div><a class="btn btn-secondary" href="agents.html">返回名册</a></div></div>`],
    ["error", "保存失败", `
  <div class="banner danger" role="alert" data-ui><span class="banner-icon" aria-hidden="true">!</span><p><strong>保存失败。</strong>预览机当前离线，无法把智能体绑定到它；请换一台在线运行时或稍后再试。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">拿铁。</h1><p class="page-subtitle">你的修改没有写入，可以重试。</p></div><div style="display:flex;gap:8px"><button class="btn btn-primary" type="button">重试保存</button><a class="btn btn-ghost" href="agents.html">放弃修改</a></div></div>`],
    ["permission", "只读", permissionView("智能体的编辑、停用和删除需要所有者或管理员。你可以查看它的配置和技能绑定。").replace(/<\/?section[^>]*>/g, "")],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
  ]
});

// ================= 批次 2：接入与触发 =================

def({
  file: "triggers.html",
  title: "触发端点",
  crumb: "触发端点",
  current: "triggers.html",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">外部触发。</span></h1><p class="page-subtitle">给外部系统一个 Webhook 地址，POST 一下就发起一条路线。token 只在创建时展示一次。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-primary" type="button">新建端点</button></div>
  </div>
  <div class="list-card" style="margin-top:22px" data-ui>
    <div class="line-row"><div class="line-main"><strong>CI 发布流水线</strong><span class="issue-row-meta">POST /api/hooks/ci-release · 订阅 issue.created</span></div><span class="pill ok">最近触发 8 分钟前</span></div>
    <div class="line-row"><div class="line-main"><strong>监控告警转任务</strong><span class="issue-row-meta">POST /api/hooks/alerts · 订阅 issue.created, turn.failed</span></div><span class="pill">最近触发 昨天</span></div>
    <div class="line-row"><div class="line-main"><strong>设计稿同步</strong><span class="issue-row-meta">POST /api/hooks/design-sync · 订阅 issue.created</span></div><span class="pill warn">已暂停</span></div>
  </div>
  <section class="card card-pad" style="margin-top:16px" data-ui>
    <div class="card-head"><h2 class="card-title">调用方式</h2><span class="card-meta">CURL</span></div>
    <pre class="log" style="margin-top:12px"><code>curl -X POST https://api.hotpotato.dev/api/hooks/ci-release \\
  -H "Authorization: Bearer hp_hook_…" \\
  -d '{"title":" nightly 构建失败","template":"release-check"}'</code></pre>
  </section>`],
    ["create", "创建", `
  <div class="page-head"><div><h1 class="page-title">新建触发端点。</h1><p class="page-subtitle">名称和订阅事件保存后可以改；token 只生成一次。</p></div></div>
  <section class="card card-pad" style="margin-top:22px;max-width:640px" data-ui>
    <div class="form-grid">
      <div class="field field-full"><label class="field-label" for="tg-name">名称</label><input id="tg-name" class="input" placeholder="例如：CI 发布流水线" /></div>
      <div class="field field-full"><span class="field-label">订阅事件</span>
        <div class="section-stack">
          <label class="check-row"><input type="checkbox" checked /> 创建任务（issue.created）</label>
          <label class="check-row"><input type="checkbox" /> 回合失败（turn.failed）</label>
          <label class="check-row"><input type="checkbox" /> 待审核（turn.review）</label>
        </div>
      </div>
      <div class="field field-full"><label class="field-label" for="tg-template">默认路线模板</label><select id="tg-template" class="select"><option>release-check · 发布检查</option><option>bugfix · 缺陷修复</option><option>不指定</option></select></div>
    </div>
    <div class="form-actions"><button class="btn btn-primary" type="button">创建并生成 token</button><button class="btn btn-ghost" type="button">取消</button></div>
  </section>`],
    ["created", "已创建", `
  <div class="page-head"><div><h1 class="page-title">端点已创建。</h1><p class="page-subtitle">把 token 抄进外部系统；离开本页后只能看到前缀。</p></div></div>
  <section class="card card-pad" style="margin-top:22px;max-width:640px" data-ui>
    <div class="secret-once">
      <p><strong>token 只显示这一次。</strong>现在复制，丢失只能吊销重建。</p>
      <div class="secret-row"><code>hp_hook_9f2c4a1d8b3e7f6a5c0d2e4b6a8c1f3e</code><button class="copy-button" type="button">复制</button></div>
    </div>
    <div class="kv" style="margin-top:16px"><span>端点地址</span><strong class="mono">POST /api/hooks/ci-release</strong></div>
    <div class="kv"><span>订阅事件</span><strong>issue.created</strong></div>
    <div class="form-actions"><a class="btn btn-primary" href="triggers.html">完成</a></div>
  </section>`],
    ["empty", "空态", emptyView("还没有触发端点。", "外部系统可以通过 Webhook 直接发起路线，不必打开界面。", "<button class='btn btn-primary' type='button'>新建端点</button>").replace(/<\/?section[^>]*>/g, "")],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("触发端点加载失败。", "端点仍然可用，只是列表暂时取不回来。").replace(/<\/?section[^>]*>/g, "")],
    ["permission", "只读", permissionView("触发端点的创建和吊销需要所有者或管理员。").replace(/<\/?section[^>]*>/g, "")],
  ]
});

def({
  file: "channels.html",
  title: "渠道连接",
  crumb: "渠道",
  current: "channels.html",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">消息从哪儿进来。</span></h1><p class="page-subtitle">Slack、Telegram、Lark 的消息映射成任务或评论；每个渠道先连接，再映射频道。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-primary" type="button">连接新渠道</button></div>
  </div>
  <div class="squad-grid" style="margin-top:22px">
    <section class="card card-pad" data-ui>
      <div class="card-head"><div><h2 class="card-title">Slack</h2><p class="field-hint">workspace: spud-lab.slack.com</p></div><span class="pill ok">已连接</span></div>
      <div class="kv" style="margin-top:12px"><span>映射频道</span><strong>3 个</strong></div>
      <div class="kv"><span>最近消息</span><strong>4 分钟前</strong></div>
      <div class="card-actions"><button class="text-link">管理映射</button><button class="text-link">发测试消息</button><button class="text-link danger">断开</button></div>
    </section>
    <section class="card card-pad" data-ui>
      <div class="card-head"><div><h2 class="card-title">Telegram</h2><p class="field-hint">@SpudLabBot</p></div><span class="pill warn">待配置映射</span></div>
      <div class="kv" style="margin-top:12px"><span>映射群组</span><strong>0 个</strong></div>
      <div class="kv"><span>最近消息</span><strong>暂无</strong></div>
      <div class="card-actions"><button class="text-link">配置映射</button><button class="text-link">发测试消息</button><button class="text-link danger">断开</button></div>
    </section>
    <section class="card card-pad" data-ui>
      <div class="card-head"><div><h2 class="card-title">Lark</h2><p class="field-hint">未连接</p></div><span class="pill">未连接</span></div>
      <p class="field-hint" style="margin-top:12px">用 Lark 开放平台的企业自建应用接入。</p>
      <div class="card-actions"><button class="text-link">连接 Lark</button></div>
    </section>
  </div>
  <section class="card card-pad" style="margin-top:16px" data-ui>
    <div class="card-head"><h2 class="card-title">频道映射</h2><span class="card-meta">MAPPING</span></div>
    <div class="list-card" style="margin-top:12px">
      <div class="line-row"><div class="line-main"><strong>#releases</strong><span class="issue-row-meta">Slack · 新消息 → 用模板「发布检查」发起任务</span></div><span class="pill ok">生效中</span></div>
      <div class="line-row"><div class="line-main"><strong>#alerts</strong><span class="issue-row-meta">Slack · 新消息 → 追加到 HP-139 的评论</span></div><span class="pill ok">生效中</span></div>
      <div class="line-row"><div class="line-main"><strong>#random</strong><span class="issue-row-meta">Slack · 不处理</span></div><span class="pill">忽略</span></div>
    </div>
  </section>`],
    ["connect", "连接向导", `
  <div class="page-head"><div><h1 class="page-title">连接 Slack。</h1><p class="page-subtitle">三步：授权工作区、选默认动作、发一条测试消息确认。</p></div></div>
  <div class="edit-layout" style="margin-top:22px">
    <section class="edit-card" data-ui>
      <ol class="step-list">
        <li class="step-row"><span class="step-num">1</span><div class="step-fields"><strong>授权</strong><p class="field-hint">跳转到 Slack 授权页，允许读取频道列表和写入消息。</p><button class="btn btn-primary" type="button" style="margin-top:8px">打开 Slack 授权</button></div></li>
        <li class="step-row"><span class="step-num">2</span><div class="step-fields"><strong>默认动作</strong><p class="field-hint">未映射频道的新消息怎么处理。</p><select class="select" style="margin-top:8px"><option>先忽略，仅记录</option><option>进入我的回合待认领</option></select></div></li>
        <li class="step-row"><span class="step-num">3</span><div class="step-fields"><strong>测试</strong><p class="field-hint">向 #general 发一条测试消息，确认 bot 有写入权限。</p><button class="btn btn-secondary" type="button" style="margin-top:8px">发送测试消息</button></div></li>
      </ol>
    </section>
    <aside class="edit-side"><section class="side-card" data-ui><h2 class="side-mini">需要的权限</h2><div class="section-stack" style="margin-top:10px"><span class="pill">channels:read</span><span class="pill">chat:write</span><span class="pill">groups:read</span></div><p class="field-hint" style="margin-top:12px">只读频道列表，不发消息到你的私人会话。</p></section></aside>
  </div>`],
    ["test_sent", "测试已发", `
  <div class="banner ok" role="status" data-ui><span class="banner-icon" aria-hidden="true"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="m4 12.5 5 5L20 6.5" /></svg></span><p><strong>测试消息已送达 #general。</strong>Slack 侧显示来自 SpudLabBot，4 秒前。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">渠道连接。</h1><p class="page-subtitle">Slack 已可写，可以继续配置频道映射。</p></div><div><button class="btn btn-primary" type="button">配置映射</button></div></div>`],
    ["empty", "空态", emptyView("还没有接入任何渠道。", "把 Slack、Telegram 或 Lark 的消息接进来，群里一句话就能发起任务。", "<button class='btn btn-primary' type='button'>连接第一个渠道</button>").replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("渠道状态加载失败。", "已连接的渠道不会断开，只是配置暂时取不回来。").replace(/<\/?section[^>]*>/g, "")],
    ["permission", "只读", permissionView("渠道连接和映射需要所有者或管理员。").replace(/<\/?section[^>]*>/g, "")],
  ]
});

// ================= 批次 3：多适配器 =================

def({
  file: "adapters.html",
  title: "适配器",
  crumb: "适配器",
  current: "adapters.html",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">谁能跑哪种 Agent。</span></h1><p class="page-subtitle">每台运行时本机声明可用的适配器；创建智能体时只能从这里挑。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-secondary" type="button">全部重新诊断</button></div>
  </div>
  <section class="card card-pad" style="margin-top:22px" data-ui>
    <div class="card-head"><h2 class="card-title">运行时 × 适配器</h2><span class="card-meta">AVAILABILITY</span></div>
    <div class="list-card" style="margin-top:12px">
      <div class="line-row"><div class="line-main"><strong>构建机 A</strong><span class="issue-row-meta">在线 · sandbox: container</span></div><span class="pill-row"><span class="pill ok">Claude Code</span><span class="pill ok">Codex CLI</span><span class="pill warn">Gemini · 未登录</span></span></div>
      <div class="line-row"><div class="line-main"><strong>预览机</strong><span class="issue-row-meta">离线 10 分钟 · sandbox: 宿主</span></div><span class="pill-row"><span class="pill ok">Claude Code</span><span class="pill">Codex CLI · 未安装</span></span></div>
      <div class="line-row"><div class="line-main"><strong>构建机 B</strong><span class="issue-row-meta">在线 · sandbox: container</span></div><span class="pill-row"><span class="pill ok">Claude Code</span><span class="pill ok">Codex CLI</span><span class="pill ok">Gemini</span></span></div>
    </div>
  </section>
  <section class="card card-pad" style="margin-top:16px" data-ui>
    <div class="card-head"><h2 class="card-title">诊断结果</h2><span class="card-meta">DOCTOR</span></div>
    <div class="section-stack" style="margin-top:12px">
      <label class="check-row"><input type="checkbox" checked disabled /> <span><strong>构建机 A · Claude Code</strong><span class="field-hint" style="display:block">v2.1.4 · 登录有效 · 容器网络正常。</span></span></label>
      <label class="check-row"><input type="checkbox" checked disabled /> <span><strong>构建机 A · Codex CLI</strong><span class="field-hint" style="display:block">v0.5.2 · 登录有效。</span></span></label>
      <label class="check-row"><input type="checkbox" disabled /> <span><strong>构建机 A · Gemini</strong><span class="field-hint" style="display:block">未登录：在构建机 A 上运行 <code class="mono">gemini auth login</code> 后重新诊断。</span></span></label>
    </div>
  </section>`],
    ["doctor", "诊断中", `
  <div class="page-head"><div><h1 class="page-title">正在重新诊断。</h1><p class="page-subtitle">逐台运行时检查适配器安装与登录状态，通常 10 秒内完成。</p></div></div>
  <section class="card card-pad" style="margin-top:22px" aria-busy="true" data-ui>
    <div class="skeleton skeleton-line" style="width:46%"></div>
    <div class="skeleton skeleton-line" style="width:62%;margin-top:12px"></div>
    <div class="skeleton skeleton-line" style="width:38%;margin-top:12px"></div>
    <p class="text-muted" style="margin-top:14px;font-size:13px">构建机 A · Gemini：正在检查登录态…</p>
  </section>`],
    ["doctor_fail", "诊断失败", `
  <div class="banner danger" role="alert" data-ui><span class="banner-icon" aria-hidden="true">!</span><p><strong>构建机 A · Codex CLI 诊断未通过。</strong>二进制不在 PATH：安装 <code class="mono">npm i -g @openai/codex</code> 或把路径写进 daemon 配置，然后重新诊断。</p></div>
  <section class="card card-pad" style="margin-top:18px" data-ui>
    <div class="card-head"><h2 class="card-title">修复指引</h2><span class="card-meta">FIX</span></div>
    <pre class="log" style="margin-top:12px"><code># 在构建机 A 上
npm i -g @openai/codex
codex --version
hotpotato-daemon doctor --adapter codex</code></pre>
    <div class="form-actions"><button class="btn btn-primary" type="button">重新诊断</button></div>
  </section>`],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("适配器信息加载失败。", "运行时的真实能力以上报为准；诊断可以稍后再跑。").replace(/<\/?section[^>]*>/g, "")],
  ]
});

def({
  file: "runtime-new.html",
  title: "新建运行时",
  crumb: "运行时 / 新建",
  current: "runtimes.html",
  states: [
    ["form", "填写", `
  <nav aria-label="面包屑" style="font-size:13px;color:var(--ink-muted)"><a class="text-link" href="runtimes.html">← 运行时</a></nav>
  <div class="page-head" style="margin-top:14px">
    <div><h1 class="page-title"><span class="title-reveal">接入一台新机器。</span></h1><p class="page-subtitle">创建后得到一次性 token 和启动命令；daemon 启动时会探测本机可用的适配器并随心跳上报。</p></div>
  </div>
  <div class="edit-layout" style="margin-top:22px">
    <div>
      <section class="edit-card" data-ui>
        <div class="card-head"><h2 class="card-title">基本</h2><span class="card-meta">PROFILE</span></div>
        <div class="form-grid" style="margin-top:16px">
          <div class="field"><label class="field-label" for="rn-name">名称</label><input id="rn-name" class="input" value="本机" /><p class="field-hint">给这台机器一个好认的名字，任务日志里会显示。</p></div>
          <div class="field"><label class="field-label" for="rn-sandbox">沙箱模式</label><select id="rn-sandbox" class="select"><option>容器 · 推荐</option><option>宿主直接执行</option></select><p class="field-hint">容器模式需要本机有 Docker；宿主模式直接在你的环境里跑。</p></div>
        </div>
      </section>
      <section class="edit-card" style="margin-top:16px" data-ui>
        <div class="card-head"><h2 class="card-title">适配器声明</h2><span class="card-meta">ADAPTERS</span></div>
        <div class="section-stack" style="margin-top:14px">
          <label class="check-row"><input type="radio" name="rn-mode" id="rn-auto" checked /> <span><strong>自动探测 · 推荐</strong><span class="field-hint" style="display:block">daemon 启动时扫描 PATH 里可用的 CLI，只声明探测通过的适配器。装了多少报多少，不会多报。</span></span></label>
          <label class="check-row"><input type="radio" name="rn-mode" id="rn-manual" /> <span><strong>手动指定</strong><span class="field-hint" style="display:block">按下面勾选生成 --adapters 参数；daemon 仍会逐个探测，没装的不上报。</span></span></label>
        </div>
        <div class="section-stack" id="adapter-picker" style="margin-top:14px">
          <label class="check-row"><input type="checkbox" data-adapter value="claude" checked /> <span><strong>Claude Code</strong><span class="field-hint" style="display:block">cli: claude · 本机已装 v2.1.4</span></span></label>
          <label class="check-row"><input type="checkbox" data-adapter value="codex" checked /> <span><strong>Codex CLI</strong><span class="field-hint" style="display:block">cli: codex · 本机已装 v0.153.4</span></span></label>
          <label class="check-row"><input type="checkbox" data-adapter value="gemini" /> <span><strong>Gemini CLI</strong><span class="field-hint" style="display:block">cli: gemini · 本机未安装 · 装了就能勾，探测不过不会上报</span></span></label>
          <label class="check-row"><input type="checkbox" data-adapter value="fake" /> <span><strong>Fake</strong><span class="field-hint" style="display:block">内置调试适配器，不产生真实输出，用来验收链路。</span></span></label>
        </div>
        <p class="field-hint" style="margin-top:12px">列表来自服务端的适配器目录（id、cli 名、探测命令），新 harness 接入后自动出现在这里；版本号来自这台机器上一次的探测结果。</p>
      </section>
      <div class="form-actions" style="margin-top:18px"><button class="btn btn-primary" type="button">创建并获取启动命令</button></div>
    </div>
    <div>
      <section class="edit-card" data-ui>
        <div class="card-head"><h2 class="card-title">启动命令预览</h2><span class="card-meta">LIVE</span></div>
        <div class="log" style="margin-top:12px" aria-label="启动命令预览">
          <div class="log-line"><span class="log-text" id="cmd-text"></span></div>
        </div>
        <p class="field-hint" style="margin-top:12px">命令随上面的选择实时变化。token 在点「创建」后才生成，只显示一次。</p>
      </section>
    </div>
  </div>
  <script>
  (function(){
    var boxes = Array.prototype.slice.call(document.querySelectorAll("[data-adapter]"));
    var auto = document.getElementById("rn-auto");
    var picker = document.getElementById("adapter-picker");
    var cmd = document.getElementById("cmd-text");
    function render(){
      if (auto.checked) {
        picker.style.opacity = "0.55";
        boxes.forEach(function(b){ b.disabled = true; });
        cmd.textContent = "hotpotato-daemon --server https://hp.example.com --token <创建后生成> --adapters auto";
        return;
      }
      picker.style.opacity = "";
      boxes.forEach(function(b){ b.disabled = false; });
      var sel = boxes.filter(function(b){ return b.checked; }).map(function(b){ return '"' + b.value + '":{"cli":"' + b.value + '"}'; });
      cmd.textContent = "hotpotato-daemon --server https://hp.example.com --token <创建后生成> --adapters '{" + sel.join(",") + "}'";
    }
    document.querySelectorAll('input[name="rn-mode"]').forEach(function(r){ r.addEventListener("change", render); });
    boxes.forEach(function(b){ b.addEventListener("change", render); });
    render();
  })();
  </script>`],
    ["token", "启动命令", `
  <div class="banner success" data-ui style="animation: rise-in 420ms ease-out both"><span class="banner-icon" aria-hidden="true"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12 4 4L19 6" /></svg></span><p><strong>运行时「本机」已创建。</strong>把下面的命令拿到那台机器上执行；token 只显示这一次。</p></div>
  <section class="card card-pad" style="margin-top:18px; animation: rise-in 420ms 90ms ease-out both" data-ui>
    <div class="card-head"><h2 class="card-title">一次性 token</h2><span class="card-meta">SECRET</span></div>
    <div class="secret-row" style="margin-top:12px; animation: rise-in 420ms 140ms ease-out both"><span class="mono">hp_rt_9b0d4ee1c2f74a58b6d3</span><button class="text-link" type="button">复制</button></div>
    <p class="field-hint" style="margin-top:10px; animation: rise-in 420ms 180ms ease-out both">泄露了就回运行时页撤销，机器会立即下线。</p>
  </section>
  <section class="card card-pad" style="margin-top:16px; animation: rise-in 420ms 180ms ease-out both" data-ui>
    <div class="card-head"><h2 class="card-title">启动命令</h2><span class="card-meta">RUN</span></div>
    <div class="log" style="margin-top:12px; animation: rise-in 420ms 230ms ease-out both" aria-label="启动命令">
      <div class="log-line"><span class="log-text">hotpotato-daemon --server https://hp.example.com --token hp_rt_9b0d… --adapters '{"claude":{"cli":"claude"},"codex":{"cli":"codex"}}'</span></div>
    </div>
    <p class="field-hint" style="margin-top:12px; animation: rise-in 420ms 270ms ease-out both">daemon 启动时会逐个探测声明的适配器：装了的报版本号，没装的不上报，结果随第一次心跳到达。</p>
    <div class="card-actions" style="margin-top:12px; animation: rise-in 420ms 310ms ease-out both"><button class="btn btn-primary" type="button">复制命令</button><button class="text-link" type="button">下一步：查看探测结果</button></div>
  </section>`],
    ["detecting", "等待探测", `
  <div class="page-head"><div><h1 class="page-title">正在等待 daemon 首次心跳。</h1><p class="page-subtitle">通常 10 秒内出现；超过 1 分钟请检查命令里的 --server 地址能否从那台机器访问。</p></div></div>
  <section class="card card-pad" style="margin-top:22px" aria-busy="true" data-ui>
    <div class="skeleton skeleton-line" style="width:44%"></div>
    <div class="skeleton skeleton-line" style="width:66%;margin-top:12px"></div>
    <div class="skeleton skeleton-line" style="width:58%;margin-top:12px"></div>
    <div class="skeleton skeleton-line" style="width:71%;margin-top:12px"></div>
    <div class="skeleton skeleton-line" style="width:52%;margin-top:12px"></div>
    <p class="text-muted" style="margin-top:14px;font-size:13px">已等待 8 秒 · 每 5 秒自动刷新</p>
  </section>`],
    ["detected", "探测结果", `
  <div class="banner success" data-ui><span class="banner-icon" aria-hidden="true"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12 4 4L19 6" /></svg></span><p><strong>「本机」已上线，探测完成。</strong>声明 3 个适配器，2 个通过、1 个未安装；没通过探测的不会出现在创建智能体的下拉里。</p></div>
  <section class="card card-pad" style="margin-top:18px" data-ui>
    <div class="card-head"><h2 class="card-title">探测结果</h2><span class="card-meta">DOCTOR</span></div>
    <div class="section-stack" style="margin-top:14px">
      <label class="check-row"><input type="checkbox" checked /> <span><strong>Claude Code</strong><span class="field-hint" style="display:block">v2.1.4 · 登录有效 · 容器网络正常</span></span><span class="pill ok">可用</span></label>
      <label class="check-row"><input type="checkbox" checked /> <span><strong>Codex CLI</strong><span class="field-hint" style="display:block">v0.153.4 · 登录有效</span></span><span class="pill ok">可用</span></label>
      <label class="check-row"><input type="checkbox" disabled /> <span><strong>Fake</strong><span class="field-hint" style="display:block">未声明 · 需要时在运行时设置里补</span></span><span class="pill">未声明</span></label>
    </div>
    <div class="banner warning" style="margin-top:14px"><span class="banner-icon" aria-hidden="true">!</span><p><strong>Gemini CLI 声明了但探测未通过。</strong>二进制不在 PATH：在这台机器上安装 <code class="mono">npm i -g @google/gemini-cli</code>，或在运行时设置里把它从声明中去掉。</p></div>
    <p class="field-hint" style="margin-top:12px">取消勾选只是不在创建智能体时展示，不会改动 daemon 的声明；下次心跳后生效。</p>
    <div class="card-actions" style="margin-top:12px"><a class="btn btn-primary" href="agents.html">去创建智能体</a><a class="text-link" href="runtimes.html">返回运行时</a></div>
  </section>`],
    ["loading", "加载", loadingView("正在创建运行时…").replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("运行时创建失败。", "token 配额或网络问题；已创建的运行时不受影响，可以重试。").replace(/<\/?section[^>]*>/g, "")],
  ]
});

// ================= 批次 4：Projects =================

def({
  file: "projects.html",
  title: "项目",
  crumb: "项目",
  current: "projects.html",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">项目。</span></h1><p class="page-subtitle">把相关的仓库、任务和成员归进一个项目；新建任务时可以先选项目。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-primary" type="button">新建项目</button></div>
  </div>
  <div class="squad-grid" style="margin-top:22px">
    <section class="card card-pad" data-ui>
      <div class="card-head"><div><h2 class="card-title"><a class="text-link" href="project-detail.html">发布系统 2.0</a></h2><p class="field-hint">把发布流程从手工清单迁到自动接力。</p></div><span class="pill ok">进行中</span></div>
      <div class="kv" style="margin-top:12px"><span>进行中任务</span><strong>5</strong></div>
      <div class="kv"><span>关联仓库</span><strong>hot-potato · web-console</strong></div>
      <div class="kv"><span>成员</span><strong>陈默 · 拿铁 · 薯条 等 6 位</strong></div>
      <div class="card-actions"><a class="text-link" href="project-detail.html">打开</a><button class="text-link">编辑</button><button class="text-link danger">归档</button></div>
    </section>
    <section class="card card-pad" data-ui>
      <div class="card-head"><div><h2 class="card-title"><a class="text-link" href="project-detail.html">巡检自动化</a></h2><p class="field-hint">依赖漏洞、证书到期的周期巡检。</p></div><span class="pill ok">进行中</span></div>
      <div class="kv" style="margin-top:12px"><span>进行中任务</span><strong>1</strong></div>
      <div class="kv"><span>关联仓库</span><strong>infra-scripts</strong></div>
      <div class="kv"><span>成员</span><strong>何欢 · 摩卡</strong></div>
      <div class="card-actions"><a class="text-link" href="project-detail.html">打开</a><button class="text-link">编辑</button><button class="text-link danger">归档</button></div>
    </section>
    <section class="card card-pad" data-ui>
      <div class="card-head"><div><h2 class="card-title"><a class="text-link" href="project-detail.html">官网改版</a></h2><p class="field-hint">落地页与文档站视觉更新。</p></div><span class="pill">已归档</span></div>
      <div class="kv" style="margin-top:12px"><span>进行中任务</span><strong>0</strong></div>
      <div class="kv"><span>关联仓库</span><strong>website</strong></div>
      <div class="kv"><span>成员</span><strong>赵一 · 陈默</strong></div>
      <div class="card-actions"><a class="text-link" href="project-detail.html">打开</a><button class="text-link">恢复</button></div>
    </section>
  </div>`],
    ["edit", "新建/编辑", `
  <div class="page-head"><div><h1 class="page-title">新建项目。</h1><p class="page-subtitle">项目只是一层分组；归档不会删除里面的任务。</p></div></div>
  <section class="card card-pad" style="margin-top:22px;max-width:640px" data-ui>
    <div class="form-grid">
      <div class="field field-full"><label class="field-label" for="pj-name">名称</label><input id="pj-name" class="input" placeholder="例如：发布系统 2.0" /></div>
      <div class="field field-full"><label class="field-label" for="pj-desc">描述</label><textarea id="pj-desc" class="input" rows="2" placeholder="这个项目覆盖什么目标？"></textarea></div>
      <div class="field field-full"><span class="field-label">关联仓库</span>
        <div class="section-stack">
          <label class="check-row"><input type="checkbox" checked /> hot-potato</label>
          <label class="check-row"><input type="checkbox" checked /> web-console</label>
          <label class="check-row"><input type="checkbox" /> infra-scripts</label>
          <label class="check-row"><input type="checkbox" /> website</label>
        </div>
      </div>
    </div>
    <div class="form-actions"><button class="btn btn-primary" type="button">创建项目</button><a class="btn btn-ghost" href="projects.html">取消</a></div>
  </section>`],
    ["empty", "空态", emptyView("还没有项目。", "项目把相关的仓库和任务归在一起，方便按目标追踪进度。", "<button class='btn btn-primary' type='button'>新建项目</button>").replace(/<\/?section[^>]*>/g, "")],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("项目列表加载失败。", "项目分组不会影响任务执行，稍后再试。").replace(/<\/?section[^>]*>/g, "")],
    ["permission", "只读", permissionView("项目的新建、编辑和归档需要所有者或管理员；你可以浏览项目内容。").replace(/<\/?section[^>]*>/g, "")],
  ]
});

def({
  file: "project-detail.html",
  title: "项目详情",
  crumb: "项目 / 发布系统 2.0",
  current: "projects.html",
  states: [
    ["normal", "正常", `
  <nav aria-label="面包屑" style="font-size:13px;color:var(--ink-muted)"><a class="text-link" href="projects.html">← 全部项目</a></nav>
  <div class="page-head" style="margin-top:14px">
    <div><h1 class="page-title"><span class="title-reveal">发布系统 2.0。</span></h1><p class="page-subtitle">把发布流程从手工清单迁到自动接力。创建于 2026-09-28 · 陈默负责。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-secondary" type="button">编辑</button><button class="btn btn-primary" type="button">在项目里建任务</button></div>
  </div>
  <div class="stat-grid" style="margin-top:22px" data-ui>
    <div class="stat-card"><p class="stat-label">进行中</p><p class="stat-value">5</p><p class="stat-foot">含 2 条待审核</p></div>
    <div class="stat-card"><p class="stat-label">已完成</p><p class="stat-value">23</p><p class="stat-foot">本月 +9</p></div>
    <div class="stat-card"><p class="stat-label">关联仓库</p><p class="stat-value">2</p><p class="stat-foot">hot-potato · web-console</p></div>
    <div class="stat-card"><p class="stat-label">活跃成员</p><p class="stat-value">6</p><p class="stat-foot">含 3 台智能体</p></div>
  </div>
  <section class="card" style="margin-top:16px" data-ui>
    <div class="card-head" style="padding:18px 20px 0"><h2 class="card-title">项目任务</h2><a class="section-link" href="issues.html">查看全部</a></div>
    <div class="list-card" style="margin-top:8px">
      <a class="issue-row" href="issue-detail.html?state=review"><span class="issue-row-title">把发布流程从手工清单迁到自动接力</span><span class="issue-row-meta">HP-142 · 已完成 2/4 棒</span><span class="issue-row-side"><span class="pill butter">待审核</span></span></a>
      <a class="issue-row" href="issue-detail.html?state=agent_failed"><span class="issue-row-title">修复移动端任务列表 390px 横向滚动</span><span class="issue-row-meta">HP-139 · 已完成 1/3 棒</span><span class="issue-row-side"><span class="pill danger">执行失败</span></span></a>
      <a class="issue-row" href="issue-detail.html?state=done"><span class="issue-row-title">发布 2026.10 版本并完成回滚演练</span><span class="issue-row-meta">HP-131 · 已完成 4/4 棒</span><span class="issue-row-side"><span class="pill ok">已完成</span></span></a>
    </div>
  </section>
  <section class="card card-pad" style="margin-top:16px" data-ui>
    <div class="card-head"><h2 class="card-title">资源</h2><span class="card-meta">RESOURCES</span></div>
    <div class="pill-row" style="margin-top:12px"><span class="pill">仓库 hot-potato</span><span class="pill">仓库 web-console</span><span class="pill">模板 发布检查</span><span class="pill">模板 回滚演练</span></div>
  </section>`],
    ["empty", "空态", emptyView("项目里还没有任务。", "在项目里发起第一条路线，任务会自动带上项目标记。", "<button class='btn btn-primary' type='button'>在项目里建任务</button>").replace(/<\/?section[^>]*>/g, "")],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("项目加载失败。", "项目内容暂时取不回来，任务本身不受影响。").replace(/<\/?section[^>]*>/g, "")],
  ]
});

// ================= 批次 5：VCS =================

def({
  file: "github-connect.html",
  title: "GitHub 连接",
  crumb: "GitHub",
  current: "github-connect.html",
  states: [
    ["disconnected", "未连接", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <h1 class="page-title" style="font-size:clamp(30px,3.4vw,42px)"><span class="title-reveal">把 GitHub 接进来。</span></h1>
      <p class="page-subtitle" style="margin-top:10px">连接后可以导入仓库、同步 PR 状态，并让 Agent 直接在 PR 上继续工作。</p>
      <div class="section-stack" style="margin-top:18px;text-align:left">
        <label class="check-row"><input type="checkbox" checked disabled /> 读取仓库列表（导入用）</label>
        <label class="check-row"><input type="checkbox" checked disabled /> 读写 PR 状态与评论</label>
        <label class="check-row"><input type="checkbox" checked disabled /> 不读取任何私有代码之外的元数据</label>
      </div>
      <div class="empty-actions" style="margin-top:22px"><button class="btn btn-primary" type="button">用 GitHub 继续</button></div>
      <p class="field-hint" style="margin-top:14px">授权在 github.com 完成；我们看不到你的密码。</p>
    </div>
  </div>`],
    ["connected", "已连接", `
  <div class="page-head"><div><h1 class="page-title"><span class="title-reveal">GitHub 已连接。</span></h1><p class="page-subtitle">以 octochen 身份连接，token 由系统托管并定期轮换。</p></div><div style="display:flex;gap:8px"><button class="btn btn-secondary" type="button">重新授权</button><button class="btn btn-danger" type="button">断开连接</button></div></div>
  <div class="stat-grid" style="margin-top:22px" data-ui>
    <div class="stat-card"><p class="stat-label">账号</p><p class="stat-value" style="font-size:22px">octochen</p><p class="stat-foot">连接于 2026-10-02</p></div>
    <div class="stat-card"><p class="stat-label">可见组织</p><p class="stat-value">2</p><p class="stat-foot">spud-lab · personal</p></div>
    <div class="stat-card"><p class="stat-label">已导入仓库</p><p class="stat-value">4</p><p class="stat-foot"><a class="text-link" href="repository-import.html">继续导入</a></p></div>
    <div class="stat-card"><p class="stat-label">PR 同步</p><p class="stat-value" style="font-size:22px">每 5 分钟</p><p class="stat-foot">上次同步 3 分钟前</p></div>
  </div>`],
    ["error", "授权失败", `
  <div class="banner danger" role="alert" data-ui><span class="banner-icon" aria-hidden="true">!</span><p><strong>GitHub 授权没有完成。</strong>授权页被关闭或网络中断；已有连接不受影响。重新发起即可。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">GitHub 连接。</h1><p class="page-subtitle">当前未连接。</p></div><div><button class="btn btn-primary" type="button">重新授权</button></div></div>`],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
  ]
});

def({
  file: "repository-import.html",
  title: "导入仓库",
  crumb: "GitHub / 导入仓库",
  current: "repositories.html",
  states: [
    ["normal", "正常", `
  <nav aria-label="面包屑" style="font-size:13px;color:var(--ink-muted)"><a class="text-link" href="repositories.html">← 仓库</a></nav>
  <div class="page-head" style="margin-top:14px">
    <div><h1 class="page-title"><span class="title-reveal">从 GitHub 导入。</span></h1><p class="page-subtitle">选中的仓库会登记为逻辑仓库并自动 clone 到在线运行时；导入后仍可用 --repo-map 改映射。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-primary" type="button">导入选中的 2 个</button></div>
  </div>
  <div class="toolbar" style="margin-top:22px"><input class="search-input" placeholder="搜索 GitHub 仓库…" /><span class="field-hint">spud-lab 组织 · 12 个仓库</span></div>
  <div class="list-card" style="margin-top:12px" data-ui>
    <label class="line-row"><input type="checkbox" checked /><div class="line-main"><strong>spud-lab/hot-potato</strong><span class="issue-row-meta">TypeScript · 默认分支 main · 3 天前更新</span></div><span class="pill ok">可导入</span></label>
    <label class="line-row"><input type="checkbox" checked /><div class="line-main"><strong>spud-lab/web-console</strong><span class="issue-row-meta">TypeScript · 默认分支 main · 昨天更新</span></div><span class="pill ok">可导入</span></label>
    <label class="line-row"><input type="checkbox" /><div class="line-main"><strong>spud-lab/infra-scripts</strong><span class="issue-row-meta">Shell · 默认分支 main · 上周更新</span></div><span class="pill">未选择</span></label>
    <div class="line-row"><div class="line-main"><strong>spud-lab/website</strong><span class="issue-row-meta">Astro · 已登记为逻辑仓库</span></div><span class="pill">已导入</span></div>
  </div>`],
    ["importing", "导入中", `
  <div class="page-head"><div><h1 class="page-title">正在导入。</h1><p class="page-subtitle">登记逻辑仓库并把 clone 任务下发到在线运行时。</p></div></div>
  <div class="list-card" style="margin-top:22px" aria-busy="true" data-ui>
    <div class="line-row"><div class="line-main"><strong>spud-lab/hot-potato</strong><span class="issue-row-meta">已登记，正在 clone 到构建机 A…</span></div><span class="pill warn">进行中</span></div>
    <div class="line-row"><div class="line-main"><strong>spud-lab/web-console</strong><span class="issue-row-meta">排队中，前一个仓库完成后开始</span></div><span class="pill">排队</span></div>
  </div>`],
    ["empty", "空态", emptyView("没有可导入的仓库。", "GitHub 连接只读到了已导入的仓库；检查组织权限或换一个账号。", "<a class='btn btn-secondary' href='github-connect.html'>检查连接</a>").replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("仓库列表加载失败。", "GitHub API 暂时不可达；已登记的仓库不受影响。").replace(/<\/?section[^>]*>/g, "")],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
  ]
});

def({
  file: "repository-detail.html",
  title: "仓库详情",
  crumb: "仓库 / hot-potato",
  current: "repositories.html",
  states: [
    ["normal", "正常", `
  <nav aria-label="面包屑" style="font-size:13px;color:var(--ink-muted)"><a class="text-link" href="repositories.html">← 仓库</a></nav>
  <div class="page-head" style="margin-top:14px">
    <div><h1 class="page-title"><span class="title-reveal">hot-potato。</span></h1><p class="page-subtitle">GitHub · spud-lab/hot-potato · 默认分支 main · worktree 模式。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><span class="pill ok">clone 完成</span><button class="btn btn-secondary" type="button">重新 clone</button></div>
  </div>
  <div class="edit-layout" style="margin-top:22px">
    <div>
      <section class="edit-card" data-ui>
        <div class="card-head"><h2 class="card-title">最近 PR</h2><span class="card-meta">PULL REQUESTS</span></div>
        <div class="list-card" style="margin-top:12px">
          <div class="line-row"><div class="line-main"><strong>#218 修复移动端横向滚动</strong><span class="issue-row-meta">由 HP-139 创建 · checks 2/3 通过</span></div><span class="pill butter">审核中</span></div>
          <div class="line-row"><div class="line-main"><strong>#214 出站通知重试策略</strong><span class="issue-row-meta">由 HP-140 创建 · checks 全过</span></div><span class="pill ok">可合并</span></div>
          <div class="line-row"><div class="line-main"><strong>#209 回滚演练脚本</strong><span class="issue-row-meta">由 HP-131 创建 · 已合并</span></div><span class="pill">已合并</span></div>
        </div>
      </section>
      <section class="edit-card" style="margin-top:16px" data-ui>
        <div class="card-head"><h2 class="card-title">本地映射</h2><span class="card-meta">REPO MAP</span></div>
        <p class="field-hint" style="margin-top:10px">daemon 上的实际路径；修改后重启 daemon 生效。</p>
        <pre class="log" style="margin-top:12px"><code>hotpotato-daemon \\
  --repo-map='{"repo_hot-potato":"/srv/repos/hot-potato"}'</code></pre>
        <div class="form-actions"><button class="btn btn-secondary" type="button">复制配置</button></div>
      </section>
    </div>
    <aside class="edit-side">
      <section class="side-card" data-ui>
        <h2 class="side-mini">clone 状态</h2>
        <div class="kv"><span>状态</span><strong>完成</strong></div>
        <div class="kv"><span>位置</span><strong>构建机 A</strong></div>
        <div class="kv"><span>大小</span><strong>482 MB</strong></div>
        <div class="kv"><span>上次同步</span><strong>3 分钟前</strong></div>
      </section>
      <section class="side-card" style="margin-top:14px" data-ui>
        <h2 class="side-mini">同步</h2>
        <div class="kv"><span>PR 状态</span><strong>每 5 分钟</strong></div>
        <div class="kv"><span>推送</span><strong>仅 Agent 分支</strong></div>
      </section>
    </aside>
  </div>`],
    ["cloning", "clone 中", `
  <div class="page-head"><div><h1 class="page-title">hot-potato。</h1><p class="page-subtitle">正在 clone 到构建机 A，完成后仓库才能接任务。</p></div><div><span class="pill warn">clone 进行中</span></div></div>
  <section class="card card-pad" style="margin-top:22px" aria-busy="true" data-ui>
    <div class="skeleton skeleton-line" style="width:52%"></div>
    <div class="skeleton skeleton-line" style="width:34%;margin-top:12px"></div>
    <p class="text-muted" style="margin-top:14px;font-size:13px">已传输 310 / 482 MB…</p>
  </section>`],
    ["clone_failed", "clone 失败", `
  <div class="banner danger" role="alert" data-ui><span class="banner-icon" aria-hidden="true">!</span><p><strong>clone 失败：权限不足。</strong>GitHub token 没有这个仓库的读取权限；重新授权或改用 deploy key。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">hot-potato。</h1><p class="page-subtitle">仓库已登记但还没有可用副本。</p></div><div style="display:flex;gap:8px"><button class="btn btn-primary" type="button">重试 clone</button><a class="btn btn-secondary" href="github-connect.html">检查授权</a></div></div>`],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("仓库详情加载失败。", "clone 与 PR 同步仍在后台继续。").replace(/<\/?section[^>]*>/g, "")],
  ]
});

// ================= 批次 6：Chat / PAT / CLI =================

def({
  file: "chat.html",
  title: "Chat",
  crumb: "Chat",
  current: "chat.html",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">直接聊。</span></h1><p class="page-subtitle">不走接力路线的一对一会话：快速问 Agent 一件事，或让它顺手发起正式任务。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-primary" type="button">新会话</button></div>
  </div>
  <div class="list-card" style="margin-top:22px" data-ui>
    <a class="inbox-row" href="chat-thread.html"><span class="avatar ink">拿</span><div class="inbox-main"><div class="inbox-title-row"><strong class="inbox-title">发布检查清单还缺哪几步？</strong><span class="pill ember">2</span></div><p class="inbox-meta">拿铁 · 智能体 · 最后回复 6 分钟前</p></div></a>
    <a class="inbox-row" href="chat-thread.html"><span class="avatar ember">薯</span><div class="inbox-main"><div class="inbox-title-row"><strong class="inbox-title">出站通知重试的上限定多少合理</strong></div><p class="inbox-meta">薯条 · 智能体 · 昨天</p></div></a>
    <a class="inbox-row" href="chat-thread.html?state=streaming"><span class="avatar butter">摩</span><div class="inbox-main"><div class="inbox-title-row"><strong class="inbox-title">预览机又离线了，帮我看下心跳</strong><span class="pill ok">正在回复</span></div><p class="inbox-meta">摩卡 · 智能体 · 昨天</p></div></a>
  </div>`],
    ["empty", "空态", emptyView("还没有会话。", "Chat 适合一次性的提问和商量；要正式交付就走任务接力。", "<button class='btn btn-primary' type='button'>开始新会话</button>").replace(/<\/?section[^>]*>/g, "")],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("会话列表加载失败。", "进行中的会话不会丢失。").replace(/<\/?section[^>]*>/g, "")],
  ]
});

def({
  file: "chat-thread.html",
  title: "会话",
  crumb: "Chat / 发布检查",
  current: "chat.html",
  states: [
    ["normal", "正常", `
  <nav aria-label="面包屑" style="font-size:13px;color:var(--ink-muted)"><a class="text-link" href="chat.html">← 全部会话</a></nav>
  <div class="page-head" style="margin-top:14px">
    <div><h1 class="page-title" style="font-size:clamp(28px,3vw,38px)"><span class="title-reveal">发布检查清单还缺哪几步？</span></h1><p class="page-subtitle">拿铁 · 运行在构建机 A · 会话不占用路线名额</p></div>
  </div>
  <section class="comments-card" style="margin-top:22px" data-ui>
    <div class="comments">
      <article class="comment"><div class="comment-head"><span class="avatar sm">陈</span><strong>陈默</strong><time>6 分钟前</time></div><p class="comment-text">拿铁，按上周的回滚演练，发布检查清单还缺哪几步？</p></article>
      <article class="comment"><div class="comment-head"><span class="avatar sm ink">拿</span><strong>拿铁</strong><span class="pill ok" style="margin-left:4px">智能体</span><time>5 分钟前</time></div><p class="comment-text">对照演练记录，缺两步：一是证书到期检查没有进清单，二是回滚后的值班通知没有自动发。我可以直接补进技能「发布检查清单」，要我现在改吗？</p></article>
      <article class="comment"><div class="comment-head"><span class="avatar sm">陈</span><strong>陈默</strong><time>4 分钟前</time></div><p class="comment-text">改吧，顺手把值班通知也加进模板。</p></article>
      <article class="comment"><div class="comment-head"><span class="avatar sm ink">拿</span><strong>拿铁</strong><span class="pill ok" style="margin-left:4px">智能体</span><time>3 分钟前</time></div><p class="comment-text">已更新技能并挂到模板「发布检查」。要我顺手发起一条 HP 任务验证新清单吗？</p><div class="comment-actions"><button class="text-link">发起验证任务</button><button class="text-link">查看技能改动</button></div></article>
    </div>
    <div class="composer">
      <div class="composer-row"><input class="input" placeholder="继续聊，或让它发起正式任务…" /><button class="btn btn-primary" type="button">发送</button></div>
    </div>
  </section>`],
    ["streaming", "回复中", `
  <nav aria-label="面包屑" style="font-size:13px;color:var(--ink-muted)"><a class="text-link" href="chat.html">← 全部会话</a></nav>
  <div class="page-head" style="margin-top:14px"><div><h1 class="page-title" style="font-size:clamp(28px,3vw,38px)">预览机又离线了，帮我看下心跳。</h1><p class="page-subtitle">摩卡 · 运行在构建机 B</p></div></div>
  <section class="comments-card" style="margin-top:22px" aria-busy="true" data-ui>
    <div class="comments">
      <article class="comment"><div class="comment-head"><span class="avatar sm">陈</span><strong>陈默</strong><time>刚刚</time></div><p class="comment-text">预览机又离线了，帮我看下心跳。</p></article>
      <article class="comment"><div class="comment-head"><span class="avatar sm butter">摩</span><strong>摩卡</strong><span class="pill ok" style="margin-left:4px">智能体</span></div><p class="comment-text">正在读取运行时心跳日志<span class="caret">…</span></p><div class="run-status-line" style="margin-top:8px"><span class="status-dot warning"></span>已取到最近 30 条心跳，正在归纳断线模式</div></article>
    </div>
    <div class="composer"><div class="composer-row"><input class="input" placeholder="等它回复完再发，或追加补充…" disabled /><button class="btn btn-primary" type="button" disabled>发送</button></div></div>
  </section>`],
    ["empty", "空态", emptyView("会话还没有消息。", "说点什么开始；Agent 会在它绑定的运行时上回复。", "").replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("消息发送失败。", "内容已留在输入框里，网络恢复后重发即可。").replace(/<\/?section[^>]*>/g, "")],
  ],
});

def({
  file: "pats.html",
  title: "个人访问令牌",
  crumb: "PAT",
  current: "pats.html",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">个人访问令牌。</span></h1><p class="page-subtitle">给脚本和 CLI 用的长期凭证；权限范围最小化，token 只在创建时显示一次。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-primary" type="button">新建令牌</button></div>
  </div>
  <div class="list-card" style="margin-top:22px" data-ui>
    <div class="line-row"><div class="line-main"><strong>笔记本 CLI</strong><span class="issue-row-meta">hp_pat_9f2c… · scope: issues:read, issues:write</span></div><span class="pill ok">3 分钟前用过</span></div>
    <div class="line-row"><div class="line-main"><strong>CI 机器人</strong><span class="issue-row-meta">hp_pat_b71e… · scope: issues:read</span></div><span class="pill">2 天前用过</span></div>
    <div class="line-row"><div class="line-main"><strong>旧备份脚本</strong><span class="issue-row-meta">hp_pat_44aa… · scope: admin</span></div><span class="pill warn">90 天未使用 · 建议吊销</span></div>
  </div>`],
    ["create", "创建", `
  <div class="page-head"><div><h1 class="page-title">新建令牌。</h1><p class="page-subtitle">名字写用途，scope 只勾需要的。</p></div></div>
  <section class="card card-pad" style="margin-top:22px;max-width:640px" data-ui>
    <div class="form-grid">
      <div class="field field-full"><label class="field-label" for="pat-name">名称</label><input id="pat-name" class="input" placeholder="例如：笔记本 CLI" /></div>
      <div class="field field-full"><span class="field-label">权限范围</span>
        <div class="section-stack">
          <label class="check-row"><input type="checkbox" checked /> issues:read · 读取任务</label>
          <label class="check-row"><input type="checkbox" /> issues:write · 创建与交棒</label>
          <label class="check-row"><input type="checkbox" /> admin · 管理设置（慎用）</label>
        </div>
      </div>
      <div class="field"><label class="field-label" for="pat-expiry">有效期</label><select id="pat-expiry" class="select"><option>30 天</option><option>90 天</option><option>1 年</option></select></div>
    </div>
    <div class="form-actions"><button class="btn btn-primary" type="button">创建令牌</button><a class="btn btn-ghost" href="pats.html">取消</a></div>
  </section>`],
    ["created", "已创建", `
  <div class="page-head"><div><h1 class="page-title">令牌已创建。</h1><p class="page-subtitle">现在复制；离开本页后只能看到前缀。</p></div></div>
  <section class="card card-pad" style="margin-top:22px;max-width:640px" data-ui>
    <div class="secret-once">
      <p><strong>token 只显示这一次。</strong></p>
      <div class="secret-row"><code>hp_pat_3d9f1c7a5e2b8046c1a7f3d5e9b20468</code><button class="copy-button" type="button">复制</button></div>
    </div>
    <div class="form-actions"><a class="btn btn-primary" href="pats.html">完成</a></div>
  </section>`],
    ["empty", "空态", emptyView("还没有令牌。", "命令行和脚本访问 API 都需要一个 PAT。", "<button class='btn btn-primary' type='button'>新建令牌</button>").replace(/<\/?section[^>]*>/g, "")],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("令牌列表加载失败。", "已有令牌仍然有效。").replace(/<\/?section[^>]*>/g, "")],
  ],
});

def({
  file: "cli-device.html",
  title: "CLI 设备授权",
  crumb: "CLI / 设备授权",
  current: "cli-docs.html",
  states: [
    ["normal", "待授权", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <h1 class="page-title" style="font-size:clamp(30px,3.4vw,42px)"><span class="title-reveal">授权这台设备？</span></h1>
      <p class="page-subtitle" style="margin-top:10px">命令行正在请求访问。确认终端里显示的代码与下面一致：</p>
      <p class="mono" style="margin-top:18px;font-size:34px;letter-spacing:0.18em" data-ui>HPXJ-4K2Q</p>
      <div class="kv" style="margin-top:18px;text-align:left"><span>设备</span><strong>chenmo 的 MacBook Pro</strong></div>
      <div class="kv" style="text-align:left"><span>请求权限</span><strong>issues:read · issues:write</strong></div>
      <div class="empty-actions" style="margin-top:22px"><button class="btn btn-primary" type="button">授权</button><button class="btn btn-secondary" type="button">拒绝</button></div>
      <p class="field-hint" style="margin-top:16px">代码 10 分钟内有效；不是你发起的请求请直接拒绝。</p>
    </div>
  </div>`],
    ["approved", "已授权", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m4 12.5 5 5L20 6.5" /></svg></span>
      <h1 class="error-title">已授权。</h1>
      <p class="error-copy">回到终端，CLI 已经登录为 chenmo@example.com。本页可以关了。</p>
    </div>
  </div>`],
    ["denied", "已拒绝", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <h1 class="error-title">已拒绝。</h1>
      <p class="error-copy">这台设备不会获得访问权限；如果这不是你的操作，请检查谁在用你的账号。</p>
    </div>
  </div>`],
    ["expired", "已过期", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <h1 class="error-title">代码已过期。</h1>
      <p class="error-copy">设备授权码 10 分钟内有效。回到终端重新运行 <code class="mono">hp auth login</code>。</p>
    </div>
  </div>`],
  ],
});

def({
  file: "cli-docs.html",
  title: "CLI 文档",
  crumb: "CLI",
  current: "cli-docs.html",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">在终端里用。</span></h1><p class="page-subtitle">CLI 覆盖最常做的三件事：看回合、发起路线、审批交接。其余操作仍在网页完成。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><a class="btn btn-secondary" href="cli-device.html">设备授权页</a></div>
  </div>
  <section class="card card-pad" style="margin-top:22px" data-ui>
    <div class="card-head"><h2 class="card-title">安装与登录</h2><span class="card-meta">SETUP</span></div>
    <pre class="log" style="margin-top:12px"><code>npm i -g @hotpotato/cli
hp auth login        # 打开设备授权页
hp whoami</code></pre>
  </section>
  <section class="card card-pad" style="margin-top:16px" data-ui>
    <div class="card-head"><h2 class="card-title">常用命令</h2><span class="card-meta">REFERENCE</span></div>
    <div class="list-card" style="margin-top:12px">
      <div class="line-row"><div class="line-main"><strong class="mono">hp inbox</strong><span class="issue-row-meta">列出轮到你的回合</span></div><span class="pill">只读</span></div>
      <div class="line-row"><div class="line-main"><strong class="mono">hp issue new --template release-check</strong><span class="issue-row-meta">用模板发起一条路线</span></div><span class="pill">写</span></div>
      <div class="line-row"><div class="line-main"><strong class="mono">hp turn approve HP-142</strong><span class="issue-row-meta">审核通过当前交接包</span></div><span class="pill">写</span></div>
      <div class="line-row"><div class="line-main"><strong class="mono">hp logs HP-142 --follow</strong><span class="issue-row-meta">跟踪某条路线的运行日志</span></div><span class="pill">只读</span></div>
    </div>
  </section>`],
    ["error", "错误", errorView("文档加载失败。", "命令参考也可以运行 hp --help 查看。").replace(/<\/?section[^>]*>/g, "")],
  ],
});

// ================= 批次 7：语义记忆与 S3 =================

def({
  file: "storage.html",
  title: "存储",
  crumb: "存储",
  current: "storage.html",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">产物放在哪儿。</span></h1><p class="page-subtitle">日志、diff 和交接包默认存在本机；切到 S3 后历史产物可以自动迁移。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><span class="pill ok">本机存储 · 健康</span></div>
  </div>
  <div class="edit-layout" style="margin-top:22px">
    <div>
      <section class="edit-card" data-ui>
        <div class="card-head"><h2 class="card-title">当前后端</h2><span class="card-meta">BACKEND</span></div>
        <div class="kv" style="margin-top:12px"><span>类型</span><strong>本机磁盘</strong></div>
        <div class="kv"><span>路径</span><strong class="mono">/srv/hotpotato/artifacts</strong></div>
        <div class="kv"><span>用量</span><strong>3.8 GB / 50 GB</strong></div>
        <div style="margin-top:12px;height:8px;border-radius:99px;background:var(--paper-deep)"><div style="width:8%;height:100%;border-radius:99px;background:var(--leaf)"></div></div>
      </section>
      <section class="edit-card" style="margin-top:16px" data-ui>
        <div class="card-head"><h2 class="card-title">切换到 S3</h2><span class="card-meta">S3</span></div>
        <div class="form-grid" style="margin-top:14px">
          <div class="field"><label class="field-label" for="s3-bucket">Bucket</label><input id="s3-bucket" class="input" placeholder="hotpotato-artifacts" /></div>
          <div class="field"><label class="field-label" for="s3-region">区域</label><input id="s3-region" class="input" placeholder="ap-northeast-1" /></div>
          <div class="field field-full"><label class="field-label" for="s3-endpoint">自定义端点（可选）</label><input id="s3-endpoint" class="input" placeholder="https://minio.internal:9000" /></div>
          <div class="field field-full"><label class="check-row"><input type="checkbox" checked /> 切换后迁移历史产物（3.8 GB，约 12 分钟）</label></div>
        </div>
        <div class="form-actions"><button class="btn btn-primary" type="button">验证并切换</button></div>
      </section>
    </div>
    <aside class="edit-side">
      <section class="side-card" data-ui>
        <h2 class="side-mini">为什么上 S3</h2>
        <p class="field-hint">多实例部署时产物必须共享存储，否则另一台机器读不到交接包。</p>
      </section>
      <section class="side-card" style="margin-top:14px" data-ui>
        <h2 class="side-mini">保留策略</h2>
        <div class="kv"><span>日志</span><strong>30 天</strong></div>
        <div class="kv"><span>交接包</span><strong>永久</strong></div>
      </section>
    </aside>
  </div>`],
    ["migrating", "迁移中", `
  <div class="page-head"><div><h1 class="page-title">正在迁移到 S3。</h1><p class="page-subtitle">新产物直接写 S3；历史产物后台搬运，期间只读。</p></div><div><span class="pill warn">迁移中 42%</span></div></div>
  <section class="card card-pad" style="margin-top:22px" aria-busy="true" data-ui>
    <div style="height:8px;border-radius:99px;background:var(--paper-deep)"><div style="width:42%;height:100%;border-radius:99px;background:var(--ember)"></div></div>
    <p class="text-muted" style="margin-top:12px;font-size:13px">已迁移 1.6 / 3.8 GB · 当前：HP-131 交接包…</p>
  </section>`],
    ["migrated", "迁移完成", `
  <div class="banner ok" role="status" data-ui><span class="banner-icon" aria-hidden="true"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="m4 12.5 5 5L20 6.5" /></svg></span><p><strong>迁移完成。</strong>3.8 GB 历史产物已搬到 hotpotato-artifacts；本机副本保留 7 天后清理。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">存储。</h1><p class="page-subtitle">当前后端：S3 · hotpotato-artifacts（ap-northeast-1）。</p></div></div>`],
    ["error", "验证失败", `
  <div class="banner danger" role="alert" data-ui><span class="banner-icon" aria-hidden="true">!</span><p><strong>S3 验证失败：AccessDenied。</strong>检查 access key 是否有 s3:PutObject；存储后端没有切换，仍是本机磁盘。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">存储。</h1><p class="page-subtitle">切换未生效，修正凭证后重试。</p></div><div><button class="btn btn-primary" type="button">重新验证</button></div></div>`],
    ["permission", "只读", permissionView("存储后端切换与迁移只能由所有者操作。").replace(/<\/?section[^>]*>/g, "")],
  ],
});

// ================= 批次 9：SaaS =================

def({
  file: "orgs.html",
  title: "组织",
  crumb: "组织",
  current: "orgs.html",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">组织。</span></h1><p class="page-subtitle">组织是计费与成员的边界；一个组织下有多个工作区。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-primary" type="button">创建组织</button></div>
  </div>
  <div class="list-card" style="margin-top:22px" data-ui>
    <a class="line-row" href="org-detail.html"><div class="line-main"><strong>土豆实验室</strong><span class="issue-row-meta">3 个工作区 · 12 位成员 · 团队版</span></div><span class="pill ok">当前</span></a>
    <a class="line-row" href="org-detail.html"><div class="line-main"><strong>侧项目</strong><span class="issue-row-meta">1 个工作区 · 2 位成员 · 免费版</span></div></a>
    <div class="line-row"><div class="line-main"><strong>旧客户端试验田</strong><span class="issue-row-meta">0 个工作区 · 已于 2026-08 归档</span></div><span class="pill">已归档</span></div>
  </div>`],
    ["create", "创建", `
  <div class="page-head"><div><h1 class="page-title">创建组织。</h1><p class="page-subtitle">组织名会用在账单和邀请里，之后可以改。</p></div></div>
  <section class="card card-pad" style="margin-top:22px;max-width:560px" data-ui>
    <div class="form-grid">
      <div class="field field-full"><label class="field-label" for="org-name">组织名称</label><input id="org-name" class="input" placeholder="例如：土豆实验室" /></div>
      <div class="field field-full"><label class="field-label" for="org-slug">标识</label><input id="org-slug" class="input" placeholder="spud-lab" /><p class="field-hint">URL 的一部分：/o/spud-lab。</p></div>
    </div>
    <div class="form-actions"><button class="btn btn-primary" type="button">创建</button><a class="btn btn-ghost" href="orgs.html">取消</a></div>
  </section>`],
    ["empty", "空态", emptyView("你还没有组织。", "创建一个组织来集中管理成员、工作区和账单。", "<button class='btn btn-primary' type='button'>创建组织</button>").replace(/<\/?section[^>]*>/g, "")],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("组织列表加载失败。", "已有组织和工作区不受影响。").replace(/<\/?section[^>]*>/g, "")],
  ]
});

def({
  file: "org-detail.html",
  title: "组织详情",
  crumb: "组织 / 土豆实验室",
  current: "orgs.html",
  states: [
    ["normal", "正常", `
  <nav aria-label="面包屑" style="font-size:13px;color:var(--ink-muted)"><a class="text-link" href="orgs.html">← 全部组织</a></nav>
  <div class="page-head" style="margin-top:14px">
    <div><h1 class="page-title"><span class="title-reveal">土豆实验室。</span></h1><p class="page-subtitle">/o/spud-lab · 团队版 · 创建于 2026-08-30。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-secondary" type="button">邀请成员</button><a class="btn btn-secondary" href="billing.html">用量与账单</a></div>
  </div>
  <div class="edit-layout" style="margin-top:22px">
    <section class="edit-card" data-ui>
      <div class="card-head"><h2 class="card-title">组织成员</h2><span class="card-meta">12 人</span></div>
      <div class="list-card" style="margin-top:12px">
        <div class="line-row"><div class="line-main"><strong>陈默</strong><span class="issue-row-meta">chenmo@example.com</span></div><span class="pill">组织所有者</span></div>
        <div class="line-row"><div class="line-main"><strong>何欢</strong><span class="issue-row-meta">hehuan@example.com</span></div><span class="pill">组织管理员</span></div>
        <div class="line-row"><div class="line-main"><strong>赵一</strong><span class="issue-row-meta">zhaoyi@example.com</span></div><span class="pill">成员</span></div>
      </div>
    </section>
    <aside class="edit-side">
      <section class="side-card" data-ui>
        <h2 class="side-mini">工作区</h2>
        <div class="section-stack" style="margin-top:10px">
          <a class="text-link" href="shell.html">spud-lab · 主工作区</a>
          <a class="text-link" href="shell.html">spud-infra · 巡检</a>
          <a class="text-link" href="shell.html">spud-docs · 文档</a>
        </div>
        <div class="card-actions" style="margin-top:12px"><button class="text-link">新建工作区</button></div>
      </section>
    </aside>
  </div>`],
    ["invite", "邀请", `
  <div class="page-head"><div><h1 class="page-title">邀请进组织。</h1><p class="page-subtitle">对方接受后自动加入默认工作区，也可以之后再调。</p></div></div>
  <section class="card card-pad" style="margin-top:22px;max-width:560px" data-ui>
    <div class="form-grid">
      <div class="field field-full"><label class="field-label" for="org-inv-email">邮箱</label><input id="org-inv-email" class="input" type="email" placeholder="teammate@example.com" /></div>
      <div class="field"><label class="field-label" for="org-inv-role">组织角色</label><select id="org-inv-role" class="select"><option>成员</option><option>组织管理员</option></select></div>
      <div class="field"><label class="field-label" for="org-inv-ws">默认工作区</label><select id="org-inv-ws" class="select"><option>spud-lab</option><option>spud-infra</option></select></div>
    </div>
    <div class="form-actions"><button class="btn btn-primary" type="button">发送邀请</button><a class="btn btn-ghost" href="org-detail.html">取消</a></div>
  </section>`],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
    ["error", "错误", errorView("组织详情加载失败。", "成员与工作区数据未受影响。").replace(/<\/?section[^>]*>/g, "")],
    ["permission", "只读", permissionView("组织成员与工作区管理需要组织管理员。").replace(/<\/?section[^>]*>/g, "")],
  ]
});

def({
  file: "sso.html",
  title: "SSO 配置",
  crumb: "组织 / SSO",
  current: "orgs.html",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">单点登录。</span></h1><p class="page-subtitle">配置后，组织成员用公司 IdP 登录；强制开启前请先自己测一遍。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><span class="pill ok">已启用 · OIDC</span><button class="btn btn-secondary" type="button">测试连接</button></div>
  </div>
  <section class="card card-pad" style="margin-top:22px;max-width:720px" data-ui>
    <div class="form-grid">
      <div class="field"><label class="field-label" for="sso-issuer">Issuer</label><input id="sso-issuer" class="input mono" value="https://idp.example.com" /></div>
      <div class="field"><label class="field-label" for="sso-client">Client ID</label><input id="sso-client" class="input mono" value="hotpotato-saas" /></div>
      <div class="field field-full"><label class="field-label" for="sso-secret">Client Secret</label><input id="sso-secret" class="input mono" type="password" value="••••••••••••" readonly /><p class="field-hint">只在保存时写入，永不回显。</p></div>
      <div class="field field-full"><label class="field-label" for="sso-domain">允许的邮箱域</label><input id="sso-domain" class="input" value="example.com" /></div>
      <div class="field field-full"><label class="check-row"><input type="checkbox" /> 强制 SSO：成员不能再用密码登录</label></div>
    </div>
    <div class="form-actions"><button class="btn btn-primary" type="button">保存</button><button class="btn btn-danger" type="button">停用 SSO</button></div>
  </section>`],
    ["editing", "测试中", `
  <div class="banner" role="status" data-ui><span class="banner-icon" aria-hidden="true">…</span><p><strong>正在测试与 IdP 的连接。</strong>会向 issuer 拉取 OIDC discovery 文档并校验签名密钥。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">单点登录。</h1><p class="page-subtitle">测试完成前配置不会生效。</p></div></div>`],
    ["error", "测试失败", `
  <div class="banner danger" role="alert" data-ui><span class="banner-icon" aria-hidden="true">!</span><p><strong>SSO 测试失败。</strong>discovery 文档取到了，但 client_id 不在白名单里。到 IdP 侧确认应用已发布，再重新测试。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">单点登录。</h1><p class="page-subtitle">配置未保存，现有登录方式不受影响。</p></div><div><button class="btn btn-primary" type="button">重新测试</button></div></div>`],
    ["permission", "只读", permissionView("SSO 配置只能由组织所有者修改。").replace(/<\/?section[^>]*>/g, "")],
  ]
});

def({
  file: "sso-login.html",
  title: "SSO 登录",
  crumb: "登录",
  current: "sso-login.html",
  states: [
    ["normal", "正常", `
  <div class="state-page" style="margin-top:48px">
    <div class="state-panel">
      <h1 class="page-title" style="font-size:clamp(40px,5vw,72px)"><span class="title-reveal">登录土豆实验室。</span></h1>
      <p class="page-subtitle" style="margin-top:10px">这个组织启用了单点登录。</p>
      <div class="empty-actions" style="margin-top:22px"><button class="btn btn-primary" type="button">用公司账号继续</button></div>
      <p class="field-hint" style="margin-top:14px">会跳转到 idp.example.com；回来后自动进入你的默认工作区。</p>
      <div class="chip-row" style="margin-top:20px;justify-content:center"><span class="pill">自动加入默认工作区</span><span class="pill">域名 example.com</span><span class="pill">会话 12 小时</span></div>
      <p style="margin-top:18px"><a class="text-link" href="#">用邮箱密码登录（仅限组织所有者）</a></p>
    </div>
  </div>`],
    ["error", "登录失败", `
  <div class="state-page" style="margin-top:48px">
    <div class="state-panel">
      <h1 class="error-title">SSO 登录没有完成。</h1>
      <p class="error-copy">IdP 返回了 access_denied：你的账号不在允许域 example.com 内。确认用公司邮箱，或联系组织管理员。</p>
      <div class="empty-actions"><button class="btn btn-primary" type="button">重试</button><a class="text-link" href="#" style="align-self:center">返回登录</a></div>
    </div>
  </div>`],
  ]
});

def({
  file: "billing.html",
  title: "用量与账单",
  crumb: "组织 / 用量与账单",
  current: "orgs.html",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">用量与账单。</span></h1><p class="page-subtitle">团队版 · 每周期 ¥499 · 下次续费 2026-12-01。</p></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-secondary" type="button">管理订阅</button></div>
  </div>
  <div class="stat-grid" style="margin-top:22px" data-ui>
    <div class="stat-card"><p class="stat-label">Agent 回合</p><p class="stat-value">1,240</p><p class="stat-foot">额度 5,000 / 周期</p></div>
    <div class="stat-card"><p class="stat-label">席位</p><p class="stat-value">12</p><p class="stat-foot">额度 25</p></div>
    <div class="stat-card"><p class="stat-label">产物存储</p><p class="stat-value" style="font-size:22px">3.8 GB</p><p class="stat-foot">额度 100 GB</p></div>
    <div class="stat-card"><p class="stat-label">渠道消息</p><p class="stat-value">862</p><p class="stat-foot">不限量</p></div>
  </div>
  <section class="card" style="margin-top:16px" data-ui>
    <div class="card-head" style="padding:18px 20px 0"><h2 class="card-title">历史账单</h2><span class="card-meta">INVOICES</span></div>
    <div class="list-card" style="margin-top:8px">
      <div class="line-row"><div class="line-main"><strong>2026-11</strong><span class="issue-row-meta">团队版 · 12 席位</span></div><span class="pill ok">已支付 ¥499</span></div>
      <div class="line-row"><div class="line-main"><strong>2026-10</strong><span class="issue-row-meta">团队版 · 11 席位</span></div><span class="pill ok">已支付 ¥499</span></div>
      <div class="line-row"><div class="line-main"><strong>2026-09</strong><span class="issue-row-meta">团队版 · 10 席位</span></div><span class="pill ok">已支付 ¥499</span></div>
    </div>
  </section>`],
    ["past_due", "欠费", `
  <div class="banner danger" role="alert" data-ui><span class="banner-icon" aria-hidden="true">!</span><p><strong>本期扣款失败。</strong>11 月账单 ¥499 未扣成功；7 天内补缴不影响使用，逾期组织进入只读。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">用量与账单。</h1><p class="page-subtitle">团队版 · 存在逾期未付账单。</p></div><div><button class="btn btn-primary" type="button">更新支付方式</button></div></div>`],
    ["permission", "只读", permissionView("账单与订阅只对组织所有者和管理员开放。").replace(/<\/?section[^>]*>/g, "")],
    ["loading", "加载", loadingView().replace(/<\/?section[^>]*>/g, "")],
  ]
});

// ================= 批次 10：站点与账户（无侧边栏页面） =================

def({
  file: "register.html",
  title: "注册",
  shell: "auth",
  states: [
    ["normal", "正常", `
  <div class="page-head" style="display:block">
    <h1 class="page-title" style="font-size:clamp(28px,3vw,38px)"><span class="title-reveal">发起接力。</span></h1>
    <p class="page-subtitle" style="margin-top:10px">一个账号，从自己的第一块工作区开始。</p>
  </div>
  <form class="form-grid" style="margin-top:26px" novalidate>
    <div class="field field-full"><label class="field-label" for="rg-name">显示名称</label><input id="rg-name" class="input" autocomplete="name" placeholder="陈默" /></div>
    <div class="field field-full"><label class="field-label" for="rg-email">邮箱</label><input id="rg-email" class="input" type="email" autocomplete="email" placeholder="chenmo@example.com" /></div>
    <div class="field field-full"><label class="field-label" for="rg-pass">密码</label><input id="rg-pass" class="input" type="password" autocomplete="new-password" placeholder="至少 12 位" /><p class="field-hint">至少 12 位；注册后需要验证邮箱才能创建或加入工作区。</p></div>
  </form>
  <div class="form-actions" style="margin-top:20px"><button class="btn btn-primary" style="width:100%" type="button">创建账号</button></div>
  <div class="login-links">
    <p>已有账号？<a class="text-link" href="login.html">直接登录</a></p>
    <a class="text-link" href="sso-login.html">组织 SSO</a>
  </div>`],
    ["invalid", "校验失败", `
  <div class="page-head" style="display:block">
    <h1 class="page-title" style="font-size:clamp(28px,3vw,38px)">发起接力。</h1>
    <p class="page-subtitle" style="margin-top:10px">一个账号，从自己的第一块工作区开始。</p>
  </div>
  <div class="banner danger" role="alert" style="margin-top:22px" data-ui><span class="banner-icon" aria-hidden="true">!</span><p><strong>这个邮箱已经注册过。</strong>直接去登录，或者用「忘记密码」找回。</p></div>
  <form class="form-grid" style="margin-top:18px" novalidate>
    <div class="field field-full"><label class="field-label" for="rg-name-e">显示名称</label><input id="rg-name-e" class="input" value="陈默" /></div>
    <div class="field field-full"><label class="field-label" for="rg-email-e">邮箱</label><input id="rg-email-e" class="input" type="email" value="chenmo@example.com" /></div>
    <div class="field field-full"><label class="field-label" for="rg-pass-e">密码</label><input id="rg-pass-e" class="input" type="password" value="short" /><p class="field-hint">密码至少 12 位。</p></div>
  </form>
  <div class="form-actions" style="margin-top:20px"><button class="btn btn-primary" style="width:100%" type="button">重试</button></div>`],
    ["sent", "验证邮件已发", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m4 12.5 5 5L20 6.5" /></svg></span>
      <h1 class="error-title">验证邮件已发出。</h1>
      <p class="error-copy">去 chenmo@example.com 收信，点里面的一次性链接完成验证；邮件来自 noreply，一小时有效。</p>
      <div class="empty-actions"><button class="btn btn-secondary" type="button">重发验证邮件</button><a class="text-link" href="login.html" style="align-self:center">返回登录</a></div>
    </div>
  </div>`],
  ]
});

def({
  file: "forgot-password.html",
  title: "找回密码",
  shell: "auth",
  states: [
    ["normal", "正常", `
  <div class="page-head" style="display:block">
    <h1 class="page-title" style="font-size:clamp(28px,3vw,38px)"><span class="title-reveal">找回密码。</span></h1>
    <p class="page-subtitle" style="margin-top:10px">输入注册邮箱，我们会发送一个一小时有效的一次性链接。</p>
  </div>
  <form class="form-grid" style="margin-top:26px" novalidate>
    <div class="field field-full"><label class="field-label" for="fp-email">注册邮箱</label><input id="fp-email" class="input" type="email" autocomplete="email" placeholder="chenmo@example.com" /></div>
  </form>
  <div class="form-actions" style="margin-top:20px"><button class="btn btn-primary" style="width:100%" type="button">发送重置链接</button></div>
  <div class="login-links"><p>想起来了？<a class="text-link" href="login.html">返回登录</a></p></div>`],
    ["sent", "已发送", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m4 12.5 5 5L20 6.5" /></svg></span>
      <h1 class="error-title">链接已发出。</h1>
      <p class="error-copy">如果这个邮箱注册过，重置链接已经在路上，一小时有效。没收到就检查垃圾邮件，或确认邮箱拼写。</p>
      <div class="empty-actions"><a class="btn btn-primary" href="login.html">返回登录</a></div>
    </div>
  </div>`],
  ]
});

def({
  file: "reset-password.html",
  title: "设置新密码",
  shell: "auth",
  states: [
    ["normal", "正常", `
  <div class="page-head" style="display:block">
    <h1 class="page-title" style="font-size:clamp(28px,3vw,38px)"><span class="title-reveal">设置新密码。</span></h1>
    <p class="page-subtitle" style="margin-top:10px">链接只能使用一次。保存后，所有旧登录会立即失效。</p>
  </div>
  <form class="form-grid" style="margin-top:26px" novalidate>
    <div class="field field-full"><label class="field-label" for="rp-pass">新密码</label><input id="rp-pass" class="input" type="password" autocomplete="new-password" placeholder="至少 12 位" /></div>
    <div class="field field-full"><label class="field-label" for="rp-pass2">确认新密码</label><input id="rp-pass2" class="input" type="password" autocomplete="new-password" /></div>
  </form>
  <div class="form-actions" style="margin-top:20px"><button class="btn btn-primary" style="width:100%" type="button">保存新密码</button></div>`],
    ["expired", "链接失效", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 8v5" /><path d="M12 17h.01" /><path d="M10.3 3.7 2.6 17a2 2 0 0 0 1.7 3h15.4a2 2 0 0 0 1.7-3L13.7 3.7a2 2 0 0 0-3.4 0Z" /></svg></span>
      <h1 class="error-title">链接已失效。</h1>
      <p class="error-copy">一次性链接已被使用或超过一小时。重新发起一次找回即可，旧密码在设置成功前一直有效。</p>
      <div class="empty-actions"><a class="btn btn-primary" href="forgot-password.html">重新发起</a></div>
    </div>
  </div>`],
    ["done", "已完成", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m4 12.5 5 5L20 6.5" /></svg></span>
      <h1 class="error-title">密码已更新。</h1>
      <p class="error-copy">所有旧登录已失效，用新密码重新登录。</p>
      <div class="empty-actions"><a class="btn btn-primary" href="login.html">去登录</a></div>
    </div>
  </div>`],
  ]
});

def({
  file: "verify-email.html",
  title: "验证邮箱",
  shell: "auth",
  states: [
    ["pending", "待验证", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="14" rx="2" /><path d="m3 7 9 6 9-6" /></svg></span>
      <h1 class="error-title">验证邮箱。</h1>
      <p class="error-copy">打开邮件里的一次性链接，确认这个邮箱属于你。验证通过后才能创建或加入工作区。</p>
      <div class="empty-actions"><button class="btn btn-primary" type="button">重发验证邮件</button></div>
      <p class="field-hint" style="margin-top:14px">邮件来自 noreply；没收到先查垃圾邮件。</p>
    </div>
  </div>`],
    ["resent", "已重发", `
  <div class="banner ok" role="status" style="margin-bottom:18px" data-ui><span class="banner-icon" aria-hidden="true"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="m4 12.5 5 5L20 6.5" /></svg></span><p><strong>已重发。</strong>新链接一小时有效，旧链接同时作废。</p></div>
  <div class="state-page">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="14" rx="2" /><path d="m3 7 9 6 9-6" /></svg></span>
      <h1 class="error-title">验证邮箱。</h1>
      <p class="error-copy">打开邮件里的一次性链接，确认这个邮箱属于你。</p>
      <div class="empty-actions"><button class="btn btn-secondary" type="button">再次重发</button></div>
    </div>
  </div>`],
    ["done", "已验证", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m4 12.5 5 5L20 6.5" /></svg></span>
      <h1 class="error-title">邮箱已验证。</h1>
      <p class="error-copy">现在可以创建工作区，或接受邀请加入别人的工作区。</p>
      <div class="empty-actions"><a class="btn btn-primary" href="workspace-new.html">创建工作区</a></div>
    </div>
  </div>`],
  ]
});

def({
  file: "invitations.html",
  title: "接受邀请",
  shell: "auth",
  states: [
    ["normal", "待接受", `
  <div class="page-head" style="display:block">
    <h1 class="page-title" style="font-size:clamp(28px,3vw,38px)"><span class="title-reveal">加入工作区。</span></h1>
    <p class="page-subtitle" style="margin-top:10px">接受邀请后，这块工作区就会出现在你的列表里。</p>
  </div>
  <section class="card card-pad" style="margin-top:24px" data-ui>
    <div class="kv"><span>邀请人</span><strong>陈默 · chenmo@example.com</strong></div>
    <div class="kv"><span>工作区</span><strong>土豆实验室 /w/spud-lab</strong></div>
    <div class="kv"><span>角色</span><strong>成员 · 可接棒、可发起任务</strong></div>
    <div class="form-actions" style="margin-top:18px"><button class="btn btn-primary" type="button">接受邀请</button><button class="btn btn-ghost" type="button">拒绝</button></div>
  </section>
  <p class="field-hint" style="margin-top:14px">邀请发给 chenmo.new@example.com，七天有效。</p>`],
    ["accepted", "已接受", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m4 12.5 5 5L20 6.5" /></svg></span>
      <h1 class="error-title">已加入土豆实验室。</h1>
      <p class="error-copy">你现在以成员身份加入；轮到你的回合会出现在「我的回合」。</p>
      <div class="empty-actions"><a class="btn btn-primary" href="shell.html">进入工作区</a></div>
    </div>
  </div>`],
    ["expired", "已失效", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 8v5" /><path d="M12 17h.01" /><path d="M10.3 3.7 2.6 17a2 2 0 0 0 1.7 3h15.4a2 2 0 0 0 1.7-3L13.7 3.7a2 2 0 0 0-3.4 0Z" /></svg></span>
      <h1 class="error-title">邀请已失效。</h1>
      <p class="error-copy">这条邀请超过七天或已被撤销。让工作区的管理员重新发一条。</p>
      <div class="empty-actions"><a class="btn btn-secondary" href="login.html">返回登录</a></div>
    </div>
  </div>`],
    ["login", "先登录", `
  <div class="state-page" style="margin-top:28px">
    <div class="state-panel">
      <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="10" width="16" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3" /></svg></span>
      <h1 class="error-title">先登录再接受。</h1>
      <p class="error-copy">邀请发给 chenmo.new@example.com；用这个邮箱登录或注册后，邀请会继续有效。</p>
      <div class="empty-actions"><a class="btn btn-primary" href="login.html">登录</a><a class="btn btn-secondary" href="register.html">注册</a></div>
    </div>
  </div>`],
  ]
});

def({
  file: "account.html",
  title: "账号设置",
  shell: "site",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">账号设置。</span></h1><p class="page-subtitle">资料、数据与账号生命周期；工作区身份在工作区里单独管理。</p></div>
  </div>
  <section class="card card-pad" style="margin-top:22px" data-ui>
    <div class="card-head"><h2 class="card-title">资料</h2><span class="card-meta">PROFILE</span></div>
    <div class="kv" style="margin-top:14px"><span>显示名称</span><strong>陈默</strong></div>
    <div class="kv"><span>邮箱</span><strong>chenmo@example.com · <span class="pill ok">已验证</span></strong></div>
    <div class="form-actions"><button class="btn btn-secondary" type="button">重发验证邮件</button><a class="text-link" href="pats.html" style="align-self:center">管理 PAT</a></div>
  </section>
  <section class="card card-pad" style="margin-top:16px" data-ui>
    <div class="card-head"><h2 class="card-title">导出数据</h2><span class="card-meta">EXPORT</span></div>
    <p class="field-hint" style="margin-top:10px">导出你的账号资料、发言与交接记录的 JSON 副本；导出任务完成后会邮件通知。</p>
    <div class="form-actions"><button class="btn btn-secondary" type="button">请求导出</button></div>
  </section>
  <section class="card card-pad" style="margin-top:16px" data-ui>
    <div class="card-head"><h2 class="card-title">删除账号</h2><span class="pill warn">不可撤销</span></div>
    <p class="field-hint" style="margin-top:10px">删除后所有登录立即失效。你独占的工作区会被删除；有其他成员的工作区会转交给其中一位成员。此操作不可撤销。</p>
    <div class="form-grid" style="margin-top:14px">
      <div class="field field-full"><label class="field-label" for="ac-pass">当前密码</label><input id="ac-pass" class="input" type="password" autocomplete="current-password" /></div>
      <div class="field field-full"><label class="field-label" for="ac-confirm">输入「删除」确认</label><input id="ac-confirm" class="input" placeholder="删除" /></div>
    </div>
    <div class="form-actions"><button class="btn btn-danger" type="button" disabled>永久删除账号</button></div>
  </section>`],
    ["saved", "已保存", `
  <div class="banner ok" role="status" data-ui><span class="banner-icon" aria-hidden="true"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="m4 12.5 5 5L20 6.5" /></svg></span><p><strong>导出请求已登记。</strong>完成后会发邮件到 chenmo@example.com，链接 24 小时有效。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">账号设置。</h1><p class="page-subtitle">资料、数据与账号生命周期。</p></div></div>`],
  ]
});

def({
  file: "workspace-new.html",
  title: "创建工作区",
  shell: "site",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">给这块地起个名。</span></h1><p class="page-subtitle">工作区把成员、智能体和路线独立分开，互不串场。</p></div>
  </div>
  <section class="card card-pad" style="margin-top:22px;max-width:560px" data-ui>
    <div class="form-grid">
      <div class="field field-full"><label class="field-label" for="wn-name">名称</label><input id="wn-name" class="input" placeholder="例如：土豆实验室" /></div>
      <div class="field field-full"><label class="field-label" for="wn-slug">标识</label><input id="wn-slug" class="input" placeholder="spud-lab" /><p class="field-hint">URL 的一部分：/w/spud-lab。小写字母、数字和短横线。</p></div>
    </div>
    <div class="form-actions"><button class="btn btn-primary" type="button">创建工作区</button><a class="btn btn-ghost" href="shell.html">取消</a></div>
  </section>`],
    ["invalid", "标识被占用", `
  <div class="banner danger" role="alert" data-ui><span class="banner-icon" aria-hidden="true">!</span><p><strong>标识 spud-lab 已被占用。</strong>换一个短横线标识，名称不受影响。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">给这块地起个名。</h1><p class="page-subtitle">工作区把成员、智能体和路线独立分开，互不串场。</p></div></div>
  <section class="card card-pad" style="margin-top:22px;max-width:560px" data-ui>
    <div class="form-grid">
      <div class="field field-full"><label class="field-label" for="wn-name-e">名称</label><input id="wn-name-e" class="input" value="土豆实验室" /></div>
      <div class="field field-full"><label class="field-label" for="wn-slug-e">标识</label><input id="wn-slug-e" class="input" value="spud-lab" /></div>
    </div>
    <div class="form-actions"><button class="btn btn-primary" type="button">重试</button></div>
  </section>`],
  ]
});

def({
  file: "status.html",
  title: "系统状态",
  shell: "site",
  states: [
    ["ok", "全部正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">系统状态。</span></h1><p class="page-subtitle">每 15 秒自动刷新；数据来自 /statusz。</p></div>
  </div>
  <section class="card card-pad" style="margin-top:22px" data-ui>
    <div class="card-head"><h2 class="card-title">当前</h2><span class="pill ok">全部正常</span></div>
    <div class="list-card" style="margin-top:14px">
      <div class="line-row"><div class="line-main"><strong>API</strong><span class="issue-row-meta">响应中位 42ms</span></div><span class="pill ok">正常</span></div>
      <div class="line-row"><div class="line-main"><strong>数据库</strong><span class="issue-row-meta">连接池 6/20</span></div><span class="pill ok">正常</span></div>
      <div class="line-row"><div class="line-main"><strong>实时转发</strong><span class="issue-row-meta">SSE 在线 18 个连接</span></div><span class="pill ok">正常</span></div>
      <div class="line-row"><div class="line-main"><strong>daemon 心跳</strong><span class="issue-row-meta">2 台运行时在线</span></div><span class="pill ok">正常</span></div>
    </div>
  </section>`],
    ["degraded", "部分故障", `
  <div class="banner" role="alert" data-ui><span class="banner-icon" aria-hidden="true">!</span><p><strong>实时转发降级。</strong>SSE 重连变慢，页面刷新不受影响；正在自动恢复。</p></div>
  <div class="page-head" style="margin-top:18px"><div><h1 class="page-title">系统状态。</h1><p class="page-subtitle">每 15 秒自动刷新。</p></div></div>
  <section class="card card-pad" style="margin-top:22px" data-ui>
    <div class="card-head"><h2 class="card-title">当前</h2><span class="pill warn">部分故障</span></div>
    <div class="list-card" style="margin-top:14px">
      <div class="line-row"><div class="line-main"><strong>API</strong><span class="issue-row-meta">响应中位 45ms</span></div><span class="pill ok">正常</span></div>
      <div class="line-row"><div class="line-main"><strong>实时转发</strong><span class="issue-row-meta">重连间隔升至 8s</span></div><span class="pill warn">降级</span></div>
      <div class="line-row"><div class="line-main"><strong>daemon 心跳</strong><span class="issue-row-meta">1 台超时</span></div><span class="pill warn">降级</span></div>
    </div>
  </section>`],
    ["unreachable", "无法连接", `
  <div class="error-state">
    <span class="empty-mark" aria-hidden="true"><svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 8v5" /><path d="M12 17h.01" /><path d="M10.3 3.7 2.6 17a2 2 0 0 0 1.7 3h15.4a2 2 0 0 0 1.7-3L13.7 3.7a2 2 0 0 0-3.4 0Z" /></svg></span>
    <h1 class="error-title">状态取不回来。</h1>
    <p class="error-copy">/statusz 没有响应。如果你在用自托管实例，先确认 API 进程还在；页面会每 15 秒自动重试。</p>
    <div class="empty-actions"><button class="btn btn-primary" type="button">立即重试</button></div>
  </div>`],
  ]
});

def({
  file: "support.html",
  title: "支持",
  shell: "site",
  states: [
    ["normal", "正常", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">支持与反馈。</span></h1><p class="page-subtitle">遇到问题、发现安全问题，或想反馈演示体验，按下面的入口联系管理员。</p></div>
  </div>
  <div class="section-stack" style="margin-top:22px">
    <section class="card card-pad" data-ui>
      <div class="card-head"><h2 class="card-title">安全问题</h2><span class="pill warn">优先处理</span></div>
      <p class="field-hint" style="margin-top:10px">漏洞、越权、token 泄露：发到 security@hotpotato.dev，请不要公开细节；24 小时内回复。</p>
    </section>
    <section class="card card-pad" data-ui>
      <div class="card-head"><h2 class="card-title">功能与缺陷</h2><span class="card-meta">BUG</span></div>
      <p class="field-hint" style="margin-top:10px">发到 support@hotpotato.dev，附上页面地址、发生时间和截图；能复现的步骤最有用。</p>
    </section>
    <section class="card card-pad" data-ui>
      <div class="card-head"><h2 class="card-title">演示反馈</h2><span class="card-meta">DEMO</span></div>
      <p class="field-hint" style="margin-top:10px">演示环境每天重置。体验上的问题或建议发到同一个 support 邮箱，标题加「演示」。</p>
    </section>
  </div>
  <p class="field-hint" style="margin-top:18px">服务可用性看 <a class="text-link" href="status.html">系统状态</a>；隐私与数据删除见 <a class="text-link" href="legal.html">法律文档</a>。</p>`],
  ]
});

def({
  file: "legal.html",
  title: "法律文档",
  shell: "site",
  states: [
    ["privacy", "隐私", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">隐私政策。</span></h1><p class="page-subtitle">更新于 2026-10-20 · 适用于自托管与演示环境</p></div>
  </div>
  <section class="card card-pad legal-doc" style="margin-top:22px" data-ui>
    <h2 class="card-title">我们收集什么</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">账号邮箱、显示名称、工作区内容（任务、交接、评论）和运行时心跳。智能体的产物只存在你的实例里。</p>
    <h2 class="card-title" style="margin-top:20px">数据用在哪</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">只用于提供接力服务本身：派发、通知、检索。不做广告，不出售，不用于训练第三方模型。</p>
    <h2 class="card-title" style="margin-top:20px">自托管</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">自托管实例的数据完全留在你的基础设施上；我们只看得到你主动发来的崩溃报告（默认关闭）。</p>
    <h2 class="card-title" style="margin-top:20px">你的权利</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">账号设置里可以随时导出或删除数据；删除不可撤销，操作前会要求密码与文字确认。</p>
  </section>`],
    ["terms", "条款", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">服务条款。</span></h1><p class="page-subtitle">更新于 2026-10-20</p></div>
  </div>
  <section class="card card-pad legal-doc" style="margin-top:22px" data-ui>
    <h2 class="card-title">服务是什么</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">Hot Potato 是人与 AI 智能体的接力工作台。智能体的产出需要人工审核后才推进，你不应把它当作无人值守的自动化。</p>
    <h2 class="card-title" style="margin-top:20px">你的责任</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">保管好账号、PAT 与触发端点 token；对智能体在你仓库里的操作负责；不要用它处理你没有权利处理的数据。</p>
    <h2 class="card-title" style="margin-top:20px">可用性</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">演示环境按尽力而为提供，每天重置；自托管实例的可用性由你自己负责。</p>
    <h2 class="card-title" style="margin-top:20px">终止</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">滥用（攻击、爬取、违法内容）会导致账号停用；你可以随时删除账号终止使用。</p>
  </section>`],
    ["deletion", "数据删除", `
  <div class="page-head">
    <div><h1 class="page-title"><span class="title-reveal">数据删除说明。</span></h1><p class="page-subtitle">更新于 2026-10-20</p></div>
  </div>
  <section class="card card-pad legal-doc" style="margin-top:22px" data-ui>
    <h2 class="card-title">怎么删</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">账号设置 → 删除账号，输入当前密码并键入「删除」确认。删除立即生效，不需要联系管理员。</p>
    <h2 class="card-title" style="margin-top:20px">会删掉什么</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">账号资料、登录会话、PAT。你独占的工作区连同任务、评论与交接记录一并删除。</p>
    <h2 class="card-title" style="margin-top:20px">会留下什么</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">有其他成员的工作区会转交而不是删除，你的发言保留但显示为「已注销用户」；这是为了不打断进行中的接力。</p>
    <h2 class="card-title" style="margin-top:20px">备份</h2>
    <p class="field-hint" style="margin-top:8px;line-height:1.8">备份在 30 天内滚动过期，之后数据不可恢复。</p>
  </section>`],
  ]
});

// ================= 生成 =================

for (const page of pages) emit(page);

// 批次 A–D 手写页的侧边导航回写为同一份 NAV，保证整套验收台信息架构一致
const RETROFIT = {
  "shell.html": "shell.html",
  "issue-detail.html": "issues.html",
  "inbox.html": "inbox.html",
  "squads.html": "squads.html",
  "squad-edit.html": "squads.html",
  "playbooks.html": "playbooks.html",
  "playbook-edit.html": "playbooks.html",
  "issues.html": "issues.html",
  "issue-new.html": "issues.html",
  "agents.html": "agents.html",
  "members.html": "members.html",
  "repositories.html": "repositories.html",
  "runtimes.html": "runtimes.html",
  "knowledge.html": "knowledge.html",
  "skills.html": "skills.html",
  "autopilots.html": "autopilots.html",
  "integrations.html": "integrations.html",
  "settings.html": "settings.html",
};

for (const [file, current] of Object.entries(RETROFIT)) {
  const path = join(screensDir, file);
  const src = readFileSync(path, "utf8");
  const next = src.replace(
    /<nav class="nav">[\s\S]*?<\/nav>/,
    `<nav class="nav">\n${navHtml(current)}\n        </nav>`,
  );
  if (next !== src) writeFileSync(path, next, "utf8");
}
console.log(`done: ${pages.length} pages, ${Object.keys(RETROFIT).length} retrofitted`);
